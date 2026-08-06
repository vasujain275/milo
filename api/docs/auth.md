# auth — Google sign-in, JWT access tokens, and revocable device sessions

> The `internal/auth` package is Milo's identity layer: it verifies Google ID tokens, upserts local `users` rows, creates per-device `sessions`, issues short-lived JWT access tokens plus rotated, bcrypt-hashed refresh tokens, and provides the `RequireAuth`/`OptionalAuth` middleware that protects every non-public API route. Handlers are mounted at `/api/v1/auth/*` in `cmd/api.go` and the package is constructed once at startup in `cmd/main.go`.
> Status note: actively used — the middleware protects all authenticated routes (providers, titles, watch, watchlist, onboarding, metadata, profile, chat, discover; `cmd/api.go:133,144,154,165,174,190,196,207,215`).

## 1. Overview

Milo does not manage passwords. Identity comes from Google: the mobile app obtains a Google ID token (OIDC) and sends it to `POST /api/v1/auth/google`; the backend verifies it against Google's JWKS, then *owns* everything after that — it upserts the local `users` row, creates a device `session`, and issues its own token pair. Google proves who you are; Milo decides how long you stay logged in and lets you revoke devices individually. This split is documented at a high level in top-level `docs/AUTH.md`, which this file mirrors at the code level.

The token model is the classic two-token split. The **access token** is a signed HS256 JWT (`jwt.go:40`) with a 15-minute lifetime (`types.go:24`), sent as `Authorization: Bearer …` and validated on every protected request. The **refresh token** is 32 random bytes, stored in the DB only as a bcrypt hash (`jwt.go:84`), with a 30-day lifetime (`types.go:25`), and rotated on every use — each refresh revokes the presented token and issues a new one in the same "family" with an incremented generation (`service.go:211-237`). Reuse of an already-revoked token is detected and escalates to revoking the whole token family plus the session (`service.go:164-178`).

Sessions are the revocation unit. Every login creates a `sessions` row carrying device name/type, IP, user agent, and `last_used_at` (`service.go:99-105`; schema `internal/adapters/postgres/migrations/00001_initial_schema.sql:33-44`). The middleware does **not** trust the JWT alone: after validating it, it re-checks the session row is still active in Postgres on every request (`middleware.go:59-64`). That is what makes logout, logout-all, and remote session revocation real — kill the row, and every outstanding access token for that session dies with it (access tokens themselves are stateless and cannot be individually revoked).

Architecturally the package is a clean four-layer split: HTTP handlers (`handler.go`) translate requests/responses and device metadata; a `Service` interface (`handler.go:16`) with a single `service` implementation (`service.go:18`) holds business logic; a `JWTManager` (`jwt.go:30`) and `GoogleVerifier` (`google.go:10`) encapsulate token primitives; and a `Middleware` (`middleware.go:16`) gates routes. All persistence goes through the sqlc-generated `postgres.Querier` interface, so the whole package is unit-testable against a fake repo. Note that `oauth_states` is **not** used by this package — it belongs to the provider-connection flow in `internal/providers/service.go` (see [README.md](./README.md) for the module index).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/auth/context.go` | 37 | Context key type plus helpers to stash/read `user_id` and `session_id` on the request context. |
| `internal/auth/types.go` | 86 | Domain error sentinels, token durations, request/response DTOs, `GoogleUser` claims struct. |
| `internal/auth/google.go` | 47 | OIDC wrapper (`GoogleVerifier`) that validates Google ID tokens and enforces verified email. |
| `internal/auth/jwt.go` | 110 | `JWTManager` (HS256 create/validate), `AccessClaims`, refresh-token generation + bcrypt hashing. |
| `internal/auth/handler.go` | 226 | `Service` interface, `Handler` with all six HTTP endpoints, device/IP extraction helpers. |
| `internal/auth/service.go` | 442 | Business logic: Google auth, refresh rotation + reuse detection, session CRUD, token generation. |
| `internal/auth/middleware.go` | 178 | `RequireAuth` / `OptionalAuth` middleware, Bearer extraction, background `last_used_at` updater. |

Constructed in `cmd/main.go:132-148` (`NewGoogleVerifier` ← `GOOGLE_CLIENT_ID`; `NewJWTManager` ← `JWT_SECRET`; `NewService`; `NewHandler`; `NewMiddleware`), mounted in `cmd/api.go:117-127`.

## 3. Key flows

### Flow 1 — Google sign-in: `POST /api/v1/auth/google` (public)

```
App                          Handler.GoogleAuth (handler.go:34)        service.GoogleAuth (service.go:34)
 │  POST {id_token}              │  DecodeJSON (utils/json.go:14)         │
 │  X-Device-Name/X-Device-Type  │  normalizeDeviceType (handler.go:206)  │
 │  User-Agent, X-Forwarded-For  │  extractIP (handler.go:216)            │
 │──────────────────────────────▶│───────────────────────────────────────▶│
 │                               │     1. Verify OIDC token + email_verified (google.go:30)
 │                               │     2. UpsertUserFromGoogle (service.go:48)
 │                               │     3. If sessions >= 5: evict oldest  (service.go:61-88)
 │                               │     4. CreateSession (service.go:99)
 │                               │     5. generateTokens (service.go:341)
 │◀──────────────────────────────│───────────────────────────────────────│
 │  200 {access_token, refresh_token, expires_in, token_type, user}
 │  401 Invalid Google token | 400 Email not verified (handler.go:65-76)
```

1. The handler decodes `{"id_token": …}` (`GoogleAuthBody`, `types.go:40`) with `utils.DecodeJSON`; a malformed body yields `400 Invalid request body` (`handler.go:36-39`).
2. Device context is harvested from headers: `X-Device-Name` (default `"Unknown Device"`, `handler.go:42-45`), `X-Device-Type` normalized to `android`/`ios`/`unknown` (`handler.go:206-213`), IP from `X-Forwarded-For` first entry or `RemoteAddr` (`handler.go:216-226`), and `User-Agent`.
3. `service.GoogleAuth` verifies the ID token via the OIDC verifier (`service.go:37`). `Verify` checks the signature/JWKS, the `ClientID` audience, and **requires `email_verified == true`** (`google.go:42-44`), returning `ErrInvalidGoogleToken` or `ErrEmailNotVerified`.
4. The user row is upserted keyed on `google_id` (`UpsertUserFromGoogle`, `service.go:48-53`; SQL `internal/adapters/postgres/queries/users.sql:34-42`): insert on first login, refresh email/name/picture on subsequent ones. A nil/empty picture becomes SQL NULL via `pgText` (`service.go:43-46`, `service.go:415`).
5. Session-limit enforcement: if the user already has `MaxSessionsPerUser` (5, `types.go:27`) active sessions, the oldest (by `created_at`) is revoked along with all its refresh tokens, then a new session is created (`service.go:61-88`). Evicting is silent from the client's perspective.
6. `generateTokens` (`service.go:341`) creates a 15-minute JWT and a brand-new refresh-token family (`familyID = uuid.New()`, generation 0, `service.go:352-353`); the bcrypt hash plus a 30-day `expires_at` is persisted via `CreateRefreshToken` (`service.go:360-366`; SQL `refresh_tokens.sql:2-4`).
7. Response is `AuthResponse` (`types.go:50`) with the raw refresh token — the only moment the raw value exists server-side.

### Flow 2 — Token refresh: `POST /api/v1/auth/refresh` (public)

```
App ── {refresh_token} ──▶ Handler.Refresh (handler.go:82)
                            │ service.RefreshTokens (service.go:123)
                            ▼
  1. findRefreshToken: GetAllActiveRefreshTokens (LIMIT 10000, refresh_tokens.sql:34-37)
     → bcrypt-compare every hash until match (service.go:390-407)   [O(n) scan]
                            │
  2. token.Revoked?  ──yes──▶ RevokeTokenFamily + RevokeSession → 401 ErrTokenReuse
  3. Expired?        ──yes──▶ 401 ErrRefreshExpired
  4. GetActiveSession ──no rows──▶ 401 ErrSessionRevoked
  5. GetUserByID ──no rows──▶ ErrUserNotFound (500)
  6. RevokeRefreshToken(old)          (service.go:212)
  7. CreateRefreshToken(same family, generation+1, new 30d expiry) (service.go:227)
  8. CreateAccessToken(userID, email, sessionID) (service.go:240)
  9. 200 AuthResponse with NEW access + NEW raw refresh token (service.go:251)
```

Because refresh tokens are stored as salted bcrypt hashes, they cannot be looked up by value — the service fetches **all** non-expired tokens (revoked ones included, deliberately, so reuse can be detected) and bcrypt-compares each (`findRefreshToken`, `service.go:390-407`; the comment block at `service.go:381-389` documents this as an accepted MVP trade-off). A match on an already-revoked token means the token was presented twice (theft or a race), so the whole family and the session are revoked and `ErrTokenReuse` is returned — the handler answers `401 Security violation: token reuse detected…` (`handler.go:94`). On success the old token is revoked and a new one minted in the same family with `generation+1` (`service.go:211-237`), so any single refresh token is valid exactly once.

### Flow 3 — Middleware: `RequireAuth` on protected routes

```
Request ─▶ m.RequireAuth (middleware.go:30)
  1. extractBearerToken: Authorization: Bearer <t> (middleware.go:136)
       missing/malformed ─▶ 401 "Authorization header required"
  2. jwtManager.ValidateAccessToken (middleware.go:39; jwt.go:59)
       invalid/expired ─▶ 401 "Invalid or expired token"
  3. uuid.Parse(claims.Subject), uuid.Parse(claims.SessionID) (middleware.go:46-57)
  4. repo.GetActiveSession(sessionID) (middleware.go:60)
       no row (revoked) ─▶ 401 "Session revoked"
  5. go updateSessionLastUsed(sessionID, r)   — fire-and-forget (middleware.go:67)
  6. ctx = WithUserID/WithSessionID; next.ServeHTTP (middleware.go:70-74)
```

Handlers then read identity with `GetUserID(r.Context())` / `GetSessionID(r.Context())` (`context.go:18,24`); protected auth handlers return `401 Unauthorized` if either is missing (`handler.go:113-123`). Routes gated by `RequireAuth`: all of `/api/v1/auth/*` except google/refresh (`cmd/api.go:122-127`), `/providers` (`cmd/api.go:133`), `/titles` (`cmd/api.go:144`), `/watch` (`cmd/api.go:154`), `/watchlist` (`cmd/api.go:165`), onboarding (except the public poster feed, `cmd/api.go:173-183`), `/metadata` (`cmd/api.go:190`), `/profile` (`cmd/api.go:196`), chat and discover (`cmd/api.go:207,215`).

### Flow 4 — Session management (all protected)

- **Logout** `POST /auth/logout`: reads user+session from context, verifies the session actually belongs to the caller (`GetSession` then `UserID` comparison, `service.go:263-272`; mismatch → `ErrSessionNotFound`), revokes the session row and all its refresh tokens (`service.go:275-285`).
- **Logout all** `POST /auth/logout-all`: `RevokeAllUserSessions` (`service.go:292-300`; SQL `sessions.sql:19-20`).
- **List sessions** `GET /auth/sessions`: returns up to 10 active sessions (`GetActiveSessions`, `sessions.sql:21-25`) with `is_current` computed by comparing against the caller's session ID (`service.go:303-331`).
- **Revoke one** `POST /auth/sessions/{id}/revoke`: parses the `id` URL param (`handler.go:183-188`), then delegates to `Logout` — same ownership check, so you can only revoke your own sessions (`service.go:334-336`).

### Flow 5 — Error paths

All domain errors are sentinels (`types.go:9-19`) matched with `errors.Is` in handlers. Google auth: `ErrInvalidGoogleToken → 401`, `ErrEmailNotVerified → 400`, anything else → logged + generic `500 Authentication failed` (`handler.go:65-76`). Refresh: `ErrTokenReuse` / `ErrInvalidRefresh` / `ErrRefreshExpired` / `ErrSessionRevoked` all map to `401` with distinct messages (`handler.go:92-100`). Session endpoints map service failures to `500` except `ErrSessionNotFound → 404` (`handler.go:192-198`). Unexpected errors are logged with `slog.Error` and a generic message is returned — internal details never leak.

## 4. Key types

| Type | File:line | Meaning / lifecycle |
|------|-----------|---------------------|
| `Service` (interface) | `handler.go:16-22` | The contract the handlers depend on: `GoogleAuth`, `RefreshTokens`, `Logout`, `LogoutAllDevices`, `GetSessions`, `RevokeSession`. Implemented by the unexported `service` (`service.go:18`); injected into `Handler` via `NewHandler` (`handler.go:29`). |
| `Handler` | `handler.go:25` | Stateless HTTP adapter holding only the `Service`. Mounted at `/api/v1/auth/*` (`cmd/api.go:117-127`). |
| `Middleware` | `middleware.go:16` | Holds `*JWTManager` + `postgres.Querier`; produced by `NewMiddleware` (`middleware.go:22`), mounted globally as `RequireAuth` in `cmd/api.go` on every protected route group. |
| `JWTManager` | `jwt.go:30` | Holds the raw `JWT_SECRET` bytes; used by the service (mint) and middleware (validate). |
| `GoogleVerifier` | `google.go:10` | Wraps the go-oidc verifier; created once at startup (`cmd/main.go:132`) so the JWKS cache is reused. |
| `AccessClaims` | `jwt.go:15-19` | JWT payload: `Email`, `SessionID` (`sid`), plus registered claims — `iss=milo`, `aud=milo-api`, `sub=userID`, 15-min `exp` (`jwt.go:42-52`). |
| `RefreshTokenData` | `jwt.go:22-27` | One-time carrier for a fresh refresh token: `RawToken` (returned to client once), `TokenHash` (bcrypt, persisted), `FamilyID`, `Generation`. |
| `GoogleAuthRequest` / `GoogleAuthBody` | `types.go:31-42` | Internal request struct (id token + device metadata, assembled by the handler) vs. the wire body (just `id_token`). |
| `AuthResponse` | `types.go:50-56` | Login/refresh response: `access_token`, `refresh_token`, `expires_in`, `token_type`, `user`. |
| `SessionInfo` | `types.go:67-74` | Per-session view returned by `GET /auth/sessions`, with `is_current`. |
| `GoogleUser` | `types.go:78-85` | Decoded Google claims (`sub`, `email`, `email_verified`, `name`, `picture`, `given_name`, `family_name`) — note `GivenName`/`FamilyName` are parsed but never used. |
| `contextKey` | `context.go:10` | String-based key type; `UserKey="user_id"`, `SessionKey="session_id"` (`context.go:12-14`). |

## 5. Function reference

### `internal/auth/context.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `GetUserID` | `func GetUserID(ctx context.Context) (uuid.UUID, bool)` | Reads the `UserKey` context value (set by middleware). | The `uuid.UUID` if present, else zero value + `false`. | none | `handler.go:113,136,153,177` (Logout, LogoutAll, GetSessions, RevokeSession) |
| `GetSessionID` | `func GetSessionID(ctx context.Context) (uuid.UUID, bool)` | Reads the `SessionKey` context value. | Same shape as `GetUserID`. | none | `handler.go:119,159` |
| `WithUserID` | `func WithUserID(ctx context.Context, userID uuid.UUID) context.Context` | Stashes the user ID on the context. | New context. | none | `middleware.go:70,125` |
| `WithSessionID` | `func WithSessionID(ctx context.Context, sessionID uuid.UUID) context.Context` | Stashes the session ID on the context. | New context. | none | `middleware.go:71,126` |

### `internal/auth/google.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewGoogleVerifier` | `func NewGoogleVerifier(ctx context.Context, clientID string) (*GoogleVerifier, error)` | Performs OIDC discovery against `https://accounts.google.com` and builds a verifier pinned to `clientID`. Create once and reuse — the underlying provider caches Google's JWKS. | Verifier; `error` from discovery. | Network/discovery errors propagate. | `cmd/main.go:132` |
| `(*GoogleVerifier) Verify` | `func (v *GoogleVerifier) Verify(ctx context.Context, rawIDToken string) (*GoogleUser, error)` | Verifies signature, expiry, issuer and audience, decodes claims, then **rejects unverified emails**. | Populated `GoogleUser`. | `ErrInvalidGoogleToken` on verification or claim-parse failure (`google.go:33,38`); `ErrEmailNotVerified` if `email_verified` is false (`google.go:43`). | `service.go:37` |

### `internal/auth/jwt.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewJWTManager` | `func NewJWTManager(secret string) *JWTManager` | Wraps the HS256 secret. | Manager. | none | `cmd/main.go:143` |
| `(*JWTManager) CreateAccessToken` | `func (m *JWTManager) CreateAccessToken(userID uuid.UUID, email string, sessionID uuid.UUID) (string, error)` | Mints a JWT: `sub=userID`, `email`, `sid=sessionID`, `iss=milo`, `aud=milo-api`, `iat`/`exp` = now / now+15min (`jwt.go:42-52`). | Signed token string. | Signing error (wrapped). | `service.go:240,345` |
| `(*JWTManager) ValidateAccessToken` | `func (m *JWTManager) ValidateAccessToken(tokenString string) (*AccessClaims, error)` | Parses and validates with strict options: HS256 only, issuer `milo`, audience `milo-api`, expiration required (`jwt.go:61-64`). | `*AccessClaims`. | Wrapped parse error, or `ErrInvalidToken` if `!token.Valid` (`jwt.go:76-77`). | `middleware.go:39,90` |
| `GenerateRefreshToken` | `func GenerateRefreshToken(familyID uuid.UUID, generation int) (*RefreshTokenData, error)` | Draws 32 random bytes, base64url-encodes them, bcrypt-hashes the result (`bcrypt.DefaultCost`). | `*RefreshTokenData` carrying the raw token (client-bound) and hash (DB-bound). | Wrapped `rand`/`bcrypt` errors. | `service.go:221,353` |
| `VerifyRefreshToken` | `func VerifyRefreshToken(hash, rawToken string) error` | `bcrypt.CompareHashAndPassword` between the stored hash and a presented token. | nil on match. | bcrypt mismatch error (checked with `err == nil` in `findRefreshToken`, `service.go:400`). | `service.go:400` |

### `internal/auth/handler.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewHandler` | `func NewHandler(service Service) *Handler` | Constructor. | Handler. | none | `cmd/main.go:147` |
| `(*Handler) GoogleAuth` | `func (h *Handler) GoogleAuth(w http.ResponseWriter, r *http.Request)` | `POST /auth/google`. Decodes body, harvests device headers + IP, calls `service.GoogleAuth`, maps errors to statuses. | 200 with `AuthResponse`; 400/401/500. | See Flow 5. | route `cmd/api.go:118` |
| `(*Handler) Refresh` | `func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request)` | `POST /auth/refresh`. Decodes `refresh_token`, calls `service.RefreshTokens`, maps the four refresh error sentinels to distinct 401 messages. | 200 with `AuthResponse`. | See Flow 5. | route `cmd/api.go:119` |
| `(*Handler) Logout` | `func (h *Handler) Logout(w http.ResponseWriter, r *http.Request)` | `POST /auth/logout`. Requires context IDs; revokes current session. | 200 `{"logged_out": true}`. | 401 if context missing; 500 on service failure. | route `cmd/api.go:124` |
| `(*Handler) LogoutAll` | `func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request)` | `POST /auth/logout-all`. Revokes every session of the context user. | 200 `{"logged_out": true}`. | 401/500. | route `cmd/api.go:125` |
| `(*Handler) GetSessions` | `func (h *Handler) GetSessions(w http.ResponseWriter, r *http.Request)` | `GET /auth/sessions`. Lists the caller's active sessions. | 200 `[]SessionInfo`. | 401/500. | route `cmd/api.go:126` |
| `(*Handler) RevokeSession` | `func (h *Handler) RevokeSession(w http.ResponseWriter, r *http.Request)` | `POST /auth/sessions/{id}/revoke`. Parses the URL param as UUID, delegates to `service.RevokeSession`. | 200 `{"revoked": true}`. | 400 unparseable ID (`handler.go:186`); 404 `ErrSessionNotFound`; 401/500. | route `cmd/api.go:127` |
| `normalizeDeviceType` | `func normalizeDeviceType(dt string) string` | Lowercases; whitelists `android`/`ios`, everything else → `"unknown"` (`handler.go:206-213`). | Normalized string. | none | `handler.go:48` |
| `extractIP` | `func extractIP(r *http.Request) string` | First entry of `X-Forwarded-For` if present, else `RemoteAddr` stripped of the `:port` suffix (`handler.go:216-226`). | IP string. | none | `handler.go:51` |

### `internal/auth/middleware.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewMiddleware` | `func NewMiddleware(jwtManager *JWTManager, repo postgres.Querier) *Middleware` | Constructor; takes the sqlc `Querier` directly (not the service). | Middleware. | none | `cmd/main.go:148` |
| `(*Middleware) RequireAuth` | `func (m *Middleware) RequireAuth(next http.Handler) http.Handler` | The gate: Bearer extraction → JWT validation → UUID parsing → active-session check → background `last_used_at` bump → context injection → `next`. Fails closed at every step with 401 (see Flow 3). | Wrapped handler. | — | mounted `cmd/api.go:123,133,144,154,165,174,190,196,207,215` |
| `(*Middleware) OptionalAuth` | `func (m *Middleware) OptionalAuth(next http.Handler) http.Handler` | Same logic but fails **open**: missing/invalid token or inactive session → call `next` with no context values (`middleware.go:80-131`). | Wrapped handler. | — | **never mounted** (no route uses it; see Gotchas) |
| `extractBearerToken` | `func extractBearerToken(r *http.Request) string` | Splits `Authorization` on the first space, case-insensitive `Bearer` prefix check (`middleware.go:136-146`). | Token string or `""`. | none | `middleware.go:32,82` |
| `updateSessionLastUsed` | `func (m *Middleware) updateSessionLastUsed(sessionID uuid.UUID, r *http.Request)` | Runs in a detached goroutine with a 2s timeout: parses the client IP and calls `repo.UpdateSessionLastUsed` (`middleware.go:149-165`). Errors are swallowed (`_ =`). | — | ignored. | spawned from `middleware.go:67,122` |
| `extractIPFromRequest` | `func extractIPFromRequest(r *http.Request) string` | Duplicate of `handler.extractIP` (X-Forwarded-For first entry, else port-stripped `RemoteAddr`). | IP string. | none | `middleware.go:155` |

### `internal/auth/service.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewService` | `func NewService(repo postgres.Querier, jwtManager *JWTManager, googleVerifier *GoogleVerifier) Service` | Constructor wiring repo + token primitives. | `Service` interface. | none | `cmd/main.go:146` |
| `(*service) GoogleAuth` | `func (s *service) GoogleAuth(ctx context.Context, req GoogleAuthRequest) (*AuthResponse, error)` | Full sign-in (Flow 1): verify → upsert → evict oldest if ≥5 sessions → create session → mint tokens. | `*AuthResponse`. | Verifier errors pass through; DB errors wrapped (`upsert user: …` etc., `service.go:56,65,72,77,108`). | `handler.go:64` |
| `(*service) RefreshTokens` | `func (s *service) RefreshTokens(ctx context.Context, refreshToken string) (*AuthResponse, error)` | Rotation flow (Flow 2): scan-and-match, reuse/expiry/revocation checks, revoke old, mint new generation + access token. | `*AuthResponse`. | `ErrInvalidRefresh` (`service.go:406`), `ErrTokenReuse`, `ErrRefreshExpired`, `ErrSessionRevoked`, `ErrUserNotFound`; DB errors wrapped. | `handler.go:89` |
| `(*service) Logout` | `func (s *service) Logout(ctx context.Context, userID, sessionID uuid.UUID) error` | Ownership-checked revoke: `GetSession` → compare `UserID` → `RevokeSession` + `RevokeSessionTokens` (`service.go:261-289`). | nil. | `ErrSessionNotFound` (no row or foreign session, `service.go:266,272`); DB errors wrapped. | `handler.go:125`; also `RevokeSession` |
| `(*service) LogoutAllDevices` | `func (s *service) LogoutAllDevices(ctx context.Context, userID uuid.UUID) error` | `RevokeAllUserSessions` for the user. | nil. | wrapped DB error. | `handler.go:142` |
| `(*service) GetSessions` | `func (s *service) GetSessions(ctx context.Context, userID uuid.UUID, currentSessionID uuid.UUID) ([]SessionInfo, error)` | Maps up to 10 active `sessions` rows to `SessionInfo`, flagging `is_current` (limit comes from the SQL, `sessions.sql:25`). | slice. | wrapped DB error. | `handler.go:165` |
| `(*service) RevokeSession` | `func (s *service) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error` | Pure delegation to `Logout` (`service.go:334-336`). | nil. | same as `Logout`. | `handler.go:190` |
| `generateTokens` | `func (s *service) generateTokens(ctx context.Context, user postgres.User, sessionID uuid.UUID) (*AuthResponse, error)` | Shared minting for login/refresh: access token + new-family refresh token (gen 0) persisted, response assembled with `mapUserResponse` (`service.go:341-379`). | `*AuthResponse`. | wrapped errors. | `service.go:119` |
| `findRefreshToken` | `func (s *service) findRefreshToken(ctx context.Context, rawToken string) (*postgres.RefreshToken, error)` | Loads all non-expired tokens (`GetAllActiveRefreshTokens`, cap 10000) and bcrypt-compares until match — includes revoked tokens for reuse detection (`service.go:390-407`). | `*postgres.RefreshToken`. | `ErrInvalidRefresh` if no hash matches. | `service.go:153` |
| `pgUUID` / `pgText` / `pgTimestamptz` / `uuidFromPgtype` | `pgUUID(uuid.UUID) pgtype.UUID`, `pgText(*string) pgtype.Text`, `pgTimestamptz(time.Time) pgtype.Timestamptz`, `uuidFromPgtype(pgtype.UUID) uuid.UUID` | Boundary conversions between `github.com/google/uuid` and pgx `pgtype` types required by sqlc (`service.go:411-428`). `pgText` maps empty string to NULL. | converted values. | none | throughout `service.go` |
| `mapUserResponse` | `func mapUserResponse(user postgres.User) UserResponse` | Projects the `postgres.User` row into the API `UserResponse` (`service.go:430-441`). | `UserResponse`. | none | `service.go:256,377` |

## 6. Dependencies

**Internal packages**
- `internal/adapters/postgres` — the sqlc-generated `Querier` interface (injected into `service` and `Middleware`; generated from `internal/adapters/postgres/queries/*.sql`, do not edit). Queries used by this module: `UpsertUserFromGoogle`, `GetUserByID` (`users.sql:1-2`), `CountActiveSessions`, `GetOldestActiveSession`, `RevokeSession`, `RevokeSessionTokens`, `CreateSession`, `GetSession`, `GetActiveSession`, `GetActiveSessions`, `RevokeAllUserSessions`, `CreateRefreshToken`, `RevokeRefreshToken`, `RevokeTokenFamily` (`refresh_tokens.sql:22-23`), `GetAllActiveRefreshTokens`, `UpdateSessionLastUsed` (all under `internal/adapters/postgres/queries/{users,sessions,refresh_tokens}.sql`).
- `internal/utils` — `DecodeJSON` (`internal/utils/json.go:14`), `WriteError`/`WriteSuccess` (`internal/utils/response.go:31,39`).

**External libraries**
- `github.com/go-chi/chi/v5` — URL params in `RevokeSession` (`handler.go:183`) and route wiring in `cmd/api.go`.
- `github.com/golang-jwt/jwt/v5` — HS256 JWT creation/validation (`jwt.go`).
- `github.com/coreos/go-oidc/v3/oidc` — Google OIDC discovery + ID-token verification (`google.go`).
- `github.com/jackc/pgx/v5` (+ `pgtype`) — `pgx.ErrNoRows` sentinel checks (`service.go:155,190,201,265`) and type conversions.
- `golang.org/x/crypto/bcrypt` — refresh-token hashing at `bcrypt.DefaultCost` (`jwt.go:94`).
- `github.com/google/uuid` — IDs and parsing.

**DB tables**: `users` (migration `00001_initial_schema.sql:11-28`), `sessions` (:33-44), `refresh_tokens` (:49-58). `oauth_states` is used by `internal/providers/service.go`, not here.

**Redis / external APIs**: none used by this module. The only external call is OIDC discovery + JWKS fetch against `https://accounts.google.com` at startup (`google.go:17`), cached by go-oidc inside `GoogleVerifier` — token verification itself is local (no per-request Google call).

## 7. Gotchas & design decisions

1. **Refresh-token lookup is an O(n) bcrypt scan.** Since hashes are salted, `GetRefreshTokenByHash` (`refresh_tokens.sql:6-7`) can never match (`service.go:128-131` explains this in a comment); the service instead loads up to 10,000 non-expired tokens and bcrypt-compares each (`service.go:390-407`). The code comment (`service.go:381-389`) budgets this as fine for an MVP (~5k-10k compares) and lists the production fixes: embed `session_id` in the token payload, Redis hash→id cache, or sharding. This is the single biggest scaling ceiling in the package.
2. **Rotation is not strictly enforced.** `GetLatestTokenInFamily` (`refresh_tokens.sql:14-17`) exists but is never called: the flow revokes the old token *after* matching, so two concurrent refreshes presenting the same token can both succeed before either revocation lands (there is no `WHERE generation = X AND revoked = false` guard on issuance). The reuse-detection path only fires for a token that is *already* revoked. A strict-rotation upgrade would check the presented token is the latest unrevoked generation in its family.
3. **The reuse 401 message overstates the blast radius.** The handler says "All sessions have been revoked" (`handler.go:94`) but the code only revokes the token's family and its one session (`service.go:168-176`), not all sessions.
4. **`last_used_at` is updated in a detached goroutine with errors swallowed** (`middleware.go:67,149-165`): a 2s timeout, `context.Background()` (no cancellation), and `_ =` on the error. It is best-effort telemetry — a slow DB won't block requests, but updates can silently drop. Also note it updates only the IP and timestamp, not the device fields.
5. **Dead code in this module:** `AbsoluteSessionLimit = 90d` (`types.go:26`) and `ErrTokenExpired` (`types.go:19`) are defined but never referenced anywhere (grep confirms); `OptionalAuth` (`middleware.go:80`) is never mounted on a route — currently every protected route is hard-required auth, so the optional variant is future scaffolding. `GoogleUser.GivenName`/`FamilyName` (`types.go:84-85`) are parsed but unused. In `refresh_tokens.sql`, `GetRefreshTokenByHash`, `GetLatestTokenInFamily`, `GetActiveRefreshTokensBySession`, and `CleanupExpiredTokens` have no callers (no cron runs cleanup).
6. **The middleware trusts the JWT's `sid`/`sub` pairing.** `RequireAuth` checks the session is active (`middleware.go:59-64`) but never verifies that the session's `user_id` equals `claims.Subject`. Server-issued tokens always carry a consistent pair, so this is safe today; it would only matter if tokens could be forged (they can't — HS256 + secret) or if sessions were re-parented.
7. **`X-Forwarded-For` is trusted as-is.** `extractIP` (`handler.go:216-226`) takes the first XFF entry, which a client can spoof if the API is not behind a proxy that overwrites it. chi's `middleware.RealIP` is mounted (`cmd/api.go:93`) and rewrites `RemoteAddr`, but the auth code reads the header directly. Same logic is duplicated in `middleware.go:168-178` (two copies of the same helper, one per file).
8. **Device-type normalization is narrower than the DB.** The `sessions` CHECK constraint allows `'android','ios','web','unknown'` (`00001_initial_schema.sql:43`), but `normalizeDeviceType` only ever produces `android`/`ios`/`unknown` (`handler.go:206-213`) — `web` is unreachable through this path.
9. **Session eviction is silent.** Logging in from a 6th device silently revokes the oldest session (`service.go:61-88`); the evicted device discovers it at its next API call ("Session revoked", `middleware.go:62`). Also note the eviction revokes the *session row* and tokens but leaves the user logged-in state elsewhere untouched.
10. **`RefreshTokens` does not bump `last_used_at`** — only access-token requests through the middleware do (`middleware.go:67`), so a device that only refreshes will show a stale last-used time.
11. **Config requirements are enforced at startup, not per request:** `GOOGLE_CLIENT_ID` non-empty (`cmd/main.go:128-131`) and `JWT_SECRET` ≥ 32 chars (`cmd/main.go:139-142`); both fail fast with `logger.Fatal`. The 32-char minimum protects the HS256 secret from brute force — the code enforces it, so don't shrink it.
12. **No transaction spans the multi-step flows.** `GoogleAuth` performs upsert → count → evict → create-session → insert-token as separate statements; a crash between steps leaves partial state (e.g., a session with no refresh token, which is harmless — the login just failed). Eviction's `RevokeSessionTokens` failure is logged but non-fatal (`service.go:80-83`).
13. **IP parsing is best-effort**: `netip.ParseAddr` failures are silently dropped to nil (`service.go:90-96`), and the handler's `extractIP` can produce a bare IPv6 hostname edge case (LastIndex `:` strip only handles the port suffix).

## 8. Tests

There are currently **no test files** in `internal/auth/` (verified: the package directory contains only the seven source files). The `Service` interface (`handler.go:16`) and the `postgres.Querier` injection point make handler/service tests straightforward to write with a fake repo — the sqlc interface is the seam. Middleware behavior (Bearer extraction, 401 paths, context injection) is also testable with `httptest` + a fake `Querier`.

Run (compiles the package even without tests):

```sh
cd api && go test ./internal/auth/...
```

Gate for this doc: `cd api && go build ./... && go vet ./...` — both pass.
