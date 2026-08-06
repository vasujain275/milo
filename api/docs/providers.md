# Providers — AniList & Trakt OAuth linking, token encryption, and rate-limit cooldowns

> `internal/providers/` owns the two external-account integrations in Milo: AniList and Trakt. It implements the full OAuth 2.0 authorization-code flow (auth-URL generation with server-side state, callback validation, code exchange, profile fetch), encrypts provider tokens at rest via `internal/crypto`, stores them in the `provider_tokens` table, and transparently refreshes Trakt tokens. The package also exports a small process-local cooldown primitive (`SetCooldown`/`WaitForCooldown`) that the TMDB and AniList *metadata* clients use to throttle requests after upstream 429s — that is the "provider cooldown logic", and despite living in the same package it is independent of the OAuth linking code.
>
> Status: actively used. Routes are mounted in [cmd.md](./cmd.md) (see [Dependencies](#6-dependencies)); the profile and watch-history modules read the same `provider_tokens` table.

## 1. Overview

Milo users connect their AniList and Trakt accounts so the backend can act on their behalf (importing watch history, provider-aware features). This module is the server side of that link. It never issues the OAuth dance inside the API process: the mobile app asks the API for an authorization URL (`GET /providers/{provider}/auth`), opens it in the system browser, and after the user approves, the provider redirects with a `code` plus the `state` the API generated. The app then POSTs both back to `POST /providers/{provider}/callback`, and the API exchanges the code for tokens, fetches the user's profile from the provider, encrypts both tokens with AES-256-GCM, and upserts a row into `provider_tokens`.

Two security properties shape the design. First, the OAuth `state` parameter is a cryptographically random 32-byte value (service.go:395-401) stored in the `oauth_states` table and consumed with an atomic `DELETE ... RETURNING` (queries/oauth_states.sql:12-15), so a callback can only be redeemed once, by the user who started the flow, within 10 minutes (types.go:18). Second, tokens never touch the database in plaintext: `service.go` encrypts them with `crypto.TokenEncryptor` (AES-256-GCM, key derived from `TOKEN_ENCRYPT_KEY`) before the upsert (service.go:167, 172-179, 182). The encryptor is documented in [plumbing.md](./plumbing.md); the schema for both tables is in [schema.md](./schema.md).

The two providers differ in token semantics, and the code encodes those differences. AniList access tokens last ~1 year and are **not** refreshable (anilist.go:114), so an expired AniList connection just dies and the user must reconnect. Trakt issues refresh tokens (trakt.go:31-38), so `GetValidToken` and `RefreshToken` can silently rotate the stored pair (service.go:246, 263-339). Token expiry is computed from the provider's own timestamps (`ExpiresIn`/`CreatedAt`) and stored in `provider_tokens.expires_at`; reads treat "expires within 5 minutes" as already expired (service.go:235).

Separately — and somewhat confusingly — this package is also where the TMDB and AniList metadata clients park their rate-limit cooldowns. On a 429 response those clients call `providers.SetCooldown(providerKey, delay)` (tmdb/client.go:419, anilist/client.go:108), and before every upstream request they call `providers.WaitForCooldown(ctx, providerKey)` (tmdb/client.go:400, 460; anilist/client.go:82, 161). The cooldown is an in-memory map of `provider → until` guarded by a mutex (cooldown.go:9-12): if a cooldown is active, `WaitForCooldown` blocks until it elapses or the context dies. It is process-local and global (not per-user, not shared between replicas) — see [Gotchas](#7-gotchas--design-decisions).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| api/internal/providers/types.go | 101 | Provider constants, `Service` interface, domain error sentinels, and all shared types (`ProviderConfig`, `TokenData`, `ProviderProfile`, `ProviderConnection`, request/response DTOs) |
| api/internal/providers/service.go | 409 | The `Service` implementation: OAuth state lifecycle, code exchange orchestration, token encryption/decryption, refresh, disconnect, listing, plus helpers (`generateState`, pgtype converters) |
| api/internal/providers/handler.go | 231 | Chi HTTP handlers for all six `/providers` routes; maps sentinel errors to HTTP statuses |
| api/internal/providers/anilist.go | 164 | AniList-specific OAuth constants, auth-URL builder, code exchange, GraphQL `Viewer` profile fetch |
| api/internal/providers/trakt.go | 222 | Trakt-specific OAuth constants, auth-URL builder, code exchange, token refresh, `/users/settings` profile fetch |
| api/internal/providers/cooldown.go | 64 | Process-local per-provider rate-limit cooldown (`SetCooldown`, `WaitForCooldown`) |
| api/internal/providers/cooldown_test.go | 31 | Single test for the cooldown wait/clear behavior |

## 3. Key flows

### 3.1 Provider link (OAuth connect)

```
App                      API handler                  Service                     DB / external
 |  GET /providers/{provider}/auth                     |                           |
 |───────────────────────>| GetAuthURL (handler.go:26) |                           |
 |                        |──auth check──────────────>| GetAuthURL (service.go:46)|
 |                        |                            |──generateState (57)──────>|
 |                        |                            |──CreateOAuthState (63)───>| oauth_states
 |                        |                            |──build {AniList,Trakt}    |
 |                        |                            |   auth URL (78, 80)      |
 |<──── auth_url + state ─|                            |                           |
 | (app opens URL, user approves in browser)                                     |
 | provider redirects with ?code=…&state=…                                      |
 |  POST /providers/{provider}/callback {code,state}                            |
 |───────────────────────>| Callback (handler.go:57)   |                           |
 |                        |──validate code+state─────>| HandleCallback (96)      |
 |                        |                            |──GetAndDeleteOAuthState (107) ──>| oauth_states (atomic DELETE)
 |                        |                            |──expiry check (123)      |
 |                        |                            |──exchange code (132-139) ──>| anilist.co / trakt.tv token endpoint
 |                        |                            |──fetch profile (149-156) ───>| GraphQL / users/settings
 |                        |                            |──Encrypt tokens (167,174) |
 |                        |                            |──UpsertProviderToken (182)──>| provider_tokens
 |<──── ProviderConnection JSON ──|                   |                           |
```

Details and error paths:

1. Every route requires `authMiddleware.RequireAuth` (cmd/api.go:133), and each handler re-checks `auth.GetUserID(ctx)`, returning 401 if absent (handler.go:30-32).
2. `GetAuthURL` rejects unknown providers with `ErrInvalidProvider` → 400 (service.go:47, handler.go:40) and providers with no `ClientID` config with `ErrMissingConfig` → 503 (service.go:53, handler.go:42).
3. The state is stored with `ExpiresAt = now + StateExpiration` (10 min) (service.go:68, types.go:18). Note the `code_verifier` column exists in the schema but is never populated — no PKCE in practice (see [Gotchas](#7-gotchas--design-decisions)).
4. On callback, `GetAndDeleteOAuthState` atomically deletes the row; `pgx.ErrNoRows` becomes `ErrInvalidState` → 400 (service.go:107-119, handler.go:86). A found-but-expired state becomes `ErrExpiredState` → 400 (service.go:123-127, handler.go:88). Both cases log a warning with provider + user id (service.go:114-116, 124-126).
5. Code exchange failures are wrapped in `ErrTokenExchange` → 502 (service.go:146, handler.go:90); profile failures in `ErrProfileFetch` → 502 (service.go:163, handler.go:92). Both log the underlying error (service.go:141-146, 158-163).
6. Success writes `ProviderConnection` back to the app (service.go:202-207); the handler wraps it in the standard `utils.Response` envelope (handler.go:100-102).

### 3.2 Token retrieval with silent refresh

```
App                    Handler                  Service
 | GET /providers/{provider}/token              |
 |─────────────────────>| GetToken (handler.go:161)
 |                      |──service─────────────>| GetValidToken (service.go:211)
 |                      |                       |──GetProviderToken (217) → provider_tokens
 |                      |                       |──Decrypt access token (229)
 |                      |                       |──expires_at > now+5min ? (235)
 |                      |                       |   yes ── return decrypted token
 |                      |                       |   no ── refresh path:
 |                      |                       |     no refresh token stored → ErrProviderNotFound (240-242)
 |                      |                       |     else RefreshToken (246) → 3.3
 |                      |                       |──re-fetch + Decrypt (251-259)
 |<──── access_token JSON ──|                  |
```

Error mapping in the handler: `ErrInvalidProvider` → 400, `ErrProviderNotFound` → 404 "Provider not connected", `ErrTokenRefresh` → 401 "Token expired, please reconnect" (handler.go:173-183). The 401-on-refresh-failure case is the "reconnect needed" signal for the app.

### 3.3 Trakt token refresh

`RefreshToken` (service.go:263) is deliberately Trakt-only: any other provider returns `ErrTokenRefresh` immediately (service.go:264-266). For Trakt it:

1. Reads the stored row (`GetProviderToken`, service.go:275); missing → `ErrProviderNotFound` (service.go:279-282); row without a refresh token → `ErrTokenRefresh` (service.go:286-287).
2. Decrypts the stored refresh token (service.go:291) — decryption failure is wrapped in `ErrTokenDecrypt` (service.go:293).
3. Calls `refreshTraktToken` against `https://api.trakt.tv/oauth/token` with `grant_type=refresh_token` (trakt.go:125-132, grant type at 131). A non-200 response becomes `ErrTokenRefresh` (service.go:303) and is logged (service.go:298-302).
4. Encrypts the new access + refresh tokens (service.go:307, 314) and writes them with `UpdateProviderTokens` (service.go:322), which also bumps `updated_at` (queries/provider_tokens.sql:29-36).
5. Logs "Token refreshed" (service.go:334).

The manual route `POST /providers/{provider}/refresh` (handler.go:196, api.go:139) maps the same `ErrTokenRefresh` to 400 "Provider does not support token refresh" (handler.go:213-214) — which is misleading when the refresh genuinely failed at Trakt (see [Gotchas](#7-gotchas--design-decisions)).

### 3.4 Cooldown (TMDB / AniList metadata clients)

```
TMDB/AniList client                providers package
 | 429 from upstream                    |
 | SetCooldown(key, delay) ────────────>| set() (cooldown.go:52): until = max(now+delay, existing)
 | next request                          |
 | WaitForCooldown(ctx, key) ──────────>| wait() (cooldown.go:28)
 |                                       |  no active cooldown → return immediately
 |                                       |  active → block on timer until `until`, or ctx.Done()
 |<── nil / ctx.Err() ──|                |
```

Call sites: TMDB sets on 429 at tmdb/client.go:419 and waits before every request at tmdb/client.go:400/460 with key `"tmdb"` (tmdb/client.go:470); AniList sets on 429 at anilist/client.go:108 and waits at anilist/client.go:82/161 with key `"anilist"` (the `ProviderAniList` constant, types.go:13). The delay comes from `rateLimitDelay`: `Retry-After` (seconds or HTTP date), then `X-RateLimit-Reset` (unix seconds), else exponential backoff `retryDelay*(attempt+1)` (tmdb/client.go:481-503, anilist/client.go:186-208). Both clients also wait `delay` inline before retrying that same request (tmdb/client.go:428-431, anilist/client.go:116-119), so the cooldown's main effect is on *subsequent* concurrent requests from other goroutines.

### 3.5 Disconnect and list

- `DELETE /providers/{provider}` → `Disconnect` (handler.go:130) → `DisconnectProvider` (service.go:342) → `DeleteProviderToken` (service.go:347, queries/provider_tokens.sql:25-27). Responds `{"disconnected": true}` (handler.go:152-157).
- `GET /providers` → `ListConnections` (handler.go:107) → `ListConnections` (service.go:363) → `GetUserProviders` (service.go:364, queries/provider_tokens.sql:22-23). Username falls back to `provider_user_id` when `provider_username` is NULL (service.go:377-379); `expires_at` is omitted from the JSON when NULL (types.go:60, service.go:369-375).

## 4. Key types

### `Service` interface (types.go:78-96)

The module's contract; the HTTP handler depends on it, `service` implements it, and `NewService` (service.go:30-43) is the only constructor. Six methods: `GetAuthURL`, `HandleCallback`, `GetValidToken`, `RefreshToken`, `DisconnectProvider`, `ListConnections`. `cmd/main.go:177` builds the concrete service and `cmd/main.go:178` wires it into `providers.NewHandler`.

### `service` struct (service.go:22-27)

| Field | Meaning |
|-------|---------|
| `repo postgres.Querier` | sqlc-generated query interface for `provider_tokens` + `oauth_states` (see [schema.md](./schema.md)) |
| `encryptor *crypto.TokenEncryptor` | AES-256-GCM encryptor built from `TOKEN_ENCRYPT_KEY` (cmd/main.go:151-155); documented in [plumbing.md](./plumbing.md) |
| `configs map[string]ProviderConfig` | Per-provider OAuth credentials from env (cmd/main.go:161-172) |
| `httpClient *http.Client` | Shared HTTP client with a 30s timeout (service.go:39-41) used for all upstream token/profile calls |

### `ProviderConfig` (types.go:34-41)

OAuth client credentials: `ClientID`, `ClientSecret`, `RedirectURI`, `Scopes`, plus `AuthURL` and `TokenURL` — **dead fields**, never read (see [Gotchas](#7-gotchas--design-decisions)). Populated in cmd/main.go:161-172 from `ANILIST_CLIENT_ID`/`ANILIST_CLIENT_SECRET`/`ANILIST_REDIRECT_URI` (163-165) and `TRAKT_CLIENT_ID`/`TRAKT_CLIENT_SECRET`/`TRAKT_REDIRECT_URI` (169-171), each with empty `Scopes` (166, 172). A config is considered present iff `ClientID != ""` (service.go:51-53).

### Token/state DTOs

- `TokenData` (types.go:71-75): `AccessToken`, `RefreshToken *string` (nil for AniList), `ExpiresAt`. Produced by the four exchange/refresh functions; consumed by `HandleCallback` and `RefreshToken`.
- `ProviderProfile` (types.go:64-68): `ID`, `Username`, `Avatar` from the provider; `ID` becomes `provider_user_id`.
- `ProviderConnection` (types.go:56-61): the public JSON shape for connected accounts.
- `AuthURLResponse` (types.go:44-47): `auth_url` + `state` returned to the app.
- `CallbackRequest` (types.go:50-53): `code` + `state` POSTed by the app; both marked `validate:"required"`, though the handler enforces emptiness itself (handler.go:73-74).

### Domain errors (types.go:21-31)

Nine sentinels: `ErrInvalidProvider`, `ErrInvalidState`, `ErrExpiredState`, `ErrProviderNotFound`, `ErrTokenExchange`, `ErrProfileFetch`, `ErrTokenRefresh`, `ErrTokenDecrypt`, `ErrMissingConfig`. `ErrTokenExchange`, `ErrProfileFetch`, `ErrTokenRefresh`, and `ErrTokenDecrypt` wrap a lower-level error with `fmt.Errorf("%w: %v", sentinel, err)` (service.go:146, 163, 303, 293) so the sentinel matches `errors.Is` while the message keeps detail. Handler mapping table lives in [Gotchas](#7-gotchas--design-decisions)'s neighbor, handler.go:38-47, 80-96, 173-183, 208-218.

### `cooldownState` (cooldown.go:9-12)

`{mu sync.Mutex, until map[string]time.Time}`; package-level singleton `providerCooldowns` (cooldown.go:14-16). Keys are provider strings: `"tmdb"` (tmdb/client.go:470) and `"anilist"` (types.go:13). Values are absolute `time.Time` deadlines.

## 5. Function reference

### types.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `ValidProvider` | `func ValidProvider(provider string) bool` | True iff provider is `"anilist"` or `"trakt"` (types.go:99-101) | string → bool | — | service.go:47, 97, 212, 343; exported for other packages (profile/service.go:184-185) |

### service.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewService` | `func NewService(repo postgres.Querier, encryptor *crypto.TokenEncryptor, configs map[string]ProviderConfig) Service` | Builds the service with a 30s-timeout HTTP client (service.go:30-43) | — | — | cmd/main.go:177 |
| `GetAuthURL` | `func (s *service) GetAuthURL(ctx context.Context, userID uuid.UUID, provider string) (*AuthURLResponse, error)` | Validates provider+config, generates and stores a 10-min OAuth state row, returns provider auth URL + state (service.go:46-93) | — | `ErrInvalidProvider` (47-48), `ErrMissingConfig` (53), wrapped `generate state` (59), wrapped `store oauth state` (71) | Handler `GetAuthURL` (handler.go:36) |
| `HandleCallback` | `func (s *service) HandleCallback(ctx context.Context, userID uuid.UUID, provider, code, state string) (*ProviderConnection, error)` | Validates state (atomic delete + expiry), exchanges code, fetches profile, encrypts tokens, upserts `provider_tokens` (service.go:96-208) | — | `ErrInvalidProvider` (98, 138), `ErrMissingConfig` (103), `ErrInvalidState` (117), `ErrExpiredState` (127), `ErrTokenExchange` (146), `ErrProfileFetch` (163), wrapped encrypt/upsert errors (169, 176, 194) | Handler `Callback` (handler.go:78) |
| `GetValidToken` | `func (s *service) GetValidToken(ctx context.Context, userID uuid.UUID, provider string) (string, error)` | Returns a decrypted, unexpired access token; refreshes Trakt automatically if the stored token expires within 5 minutes (service.go:211-260) | string (raw access token) | `ErrInvalidProvider` (213), `ErrProviderNotFound` (223, 242), `ErrTokenDecrypt` (231), errors from `RefreshToken` (246), wrapped `get refreshed token` (256) | Handler `GetToken` (handler.go:171) |
| `RefreshToken` | `func (s *service) RefreshToken(ctx context.Context, userID uuid.UUID, provider string) error` | Trakt-only: decrypts the stored refresh token, calls Trakt, encrypts and persists the new pair (service.go:263-339) | — | `ErrTokenRefresh` (266, 287, 303), `ErrMissingConfig` (271), `ErrProviderNotFound` (281), `ErrTokenDecrypt` (293), wrapped encrypt/update errors (309, 316, 331) | Handler `RefreshToken` (handler.go:206); `GetValidToken` (service.go:246) |
| `DisconnectProvider` | `func (s *service) DisconnectProvider(ctx context.Context, userID uuid.UUID, provider string) error` | Deletes the user's `provider_tokens` row (service.go:342-360) | — | `ErrInvalidProvider` (344), wrapped delete error (348) | Handler `Disconnect` (handler.go:140) |
| `ListConnections` | `func (s *service) ListConnections(ctx context.Context, userID uuid.UUID) ([]ProviderConnection, error)` | Lists the user's connected providers, falling back to `provider_user_id` as username (service.go:363-391) | — | wrapped `get user providers` (366) | Handler `ListConnections` (handler.go:116) |
| `generateState` | `func generateState() (string, error)` | 32 random bytes, base64url-encoded without padding (service.go:395-401) | — | raw `rand.Read` error (398) | `GetAuthURL` (service.go:57) |
| `pgUUID` | `func pgUUID(id uuid.UUID) pgtype.UUID` | Wraps a uuid in a valid `pgtype.UUID` (service.go:403-405) | — | — | All service repo calls |
| `pgTimestamptz` | `func pgTimestamptz(t time.Time) pgtype.Timestamptz` | Wraps a time in a valid `pgtype.Timestamptz` (service.go:407-409) | — | — | `GetAuthURL` (68), `HandleCallback` (190), `RefreshToken` (328) |

### handler.go

| Function | Signature | What it does | Errors → HTTP | Called by |
|----------|-----------|--------------|---------------|-----------|
| `NewHandler` | `func NewHandler(service Service) *Handler` | Constructor (handler.go:21-23) | — | cmd/main.go:178 |
| `GetAuthURL` | `func (h *Handler) GetAuthURL(w http.ResponseWriter, r *http.Request)` | `GET /providers/{provider}/auth` (handler.go:26) | 401 no user (32); `ErrInvalidProvider`→400 (40); `ErrMissingConfig`→503 (42); default→500 (45) | Route api.go:135 |
| `Callback` | `func (h *Handler) Callback(w http.ResponseWriter, r *http.Request)` | `POST /providers/{provider}/callback` (handler.go:57) | 401 (63); 400 bad body (69); 400 missing code/state (74); `ErrInvalidProvider`→400 (82); `ErrMissingConfig`→503 (84); `ErrInvalidState`→400 (86); `ErrExpiredState`→400 (88); `ErrTokenExchange`→502 (90); `ErrProfileFetch`→502 (92); default→500 (95) | Route api.go:136 |
| `ListConnections` | `func (h *Handler) ListConnections(w http.ResponseWriter, r *http.Request)` | `GET /providers` (handler.go:107) | 401 (112); default→500 (119) | Route api.go:134 |
| `Disconnect` | `func (h *Handler) Disconnect(w http.ResponseWriter, r *http.Request)` | `DELETE /providers/{provider}` (handler.go:130) | 401 (136); `ErrInvalidProvider`→400 (144); default→500 (148) | Route api.go:137 |
| `GetToken` | `func (h *Handler) GetToken(w http.ResponseWriter, r *http.Request)` | `GET /providers/{provider}/token` (handler.go:161) | 401 (167); `ErrInvalidProvider`→400 (175); `ErrProviderNotFound`→404 (177); `ErrTokenRefresh`→401 (179); default→500 (182) | Route api.go:138 |
| `RefreshToken` | `func (h *Handler) RefreshToken(w http.ResponseWriter, r *http.Request)` | `POST /providers/{provider}/refresh` (handler.go:196) | 401 (202); `ErrInvalidProvider`→400 (209); `ErrProviderNotFound`→404 (211); `ErrTokenRefresh`→400 (213); default→500 (217) | Route api.go:139 |

`var _ uuid.UUID` (handler.go:230-231) exists only to keep the `uuid` import compiling — the handler never uses it.

### anilist.go (all unexported, called only from service.go)

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `buildAniListAuthURL` | `func buildAniListAuthURL(cfg ProviderConfig, state string) string` | Builds the OAuth authorize URL against `https://anilist.co/api/v2/oauth/authorize` with `response_type=code` + `state` (anilist.go:53-63, const 15) | — | service.go:78 |
| `exchangeAniListCode` | `func exchangeAniListCode(ctx context.Context, client *http.Client, cfg ProviderConfig, code string) (*TokenData, error)` | POSTs `grant_type=authorization_code` JSON to `https://anilist.co/api/v2/oauth/token` (anilist.go:65-118, const 16). Defaults `ExpiresIn` to 365 days when absent (108-109); returns `RefreshToken: nil` (114) | wrapped marshal/create/send/decode errors (76, 81, 88, 98); `token request failed: status N` (93); `empty access token` (102) | service.go:135 |
| `fetchAniListProfile` | `func fetchAniListProfile(ctx context.Context, client *http.Client, accessToken string) (*ProviderProfile, error)` | POSTs GraphQL `query { Viewer { id name avatar { large } } }` to `https://graphql.anilist.co` with `Authorization: Bearer` (anilist.go:120-164, const 17) | wrapped errors (125, 130, 138, 148); `profile request failed: status N` (143); first GraphQL error message (152); `empty viewer` (156) | service.go:149 |

### trakt.go (all unexported, called only from service.go)

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `buildTraktAuthURL` | `func buildTraktAuthURL(cfg ProviderConfig, state string) string` | Builds the authorize URL against `https://trakt.tv/oauth/authorize` (trakt.go:57-67, const 15) | — | service.go:80 |
| `exchangeTraktCode` | `func exchangeTraktCode(ctx context.Context, client *http.Client, cfg ProviderConfig, code string) (*TokenData, error)` | POSTs `grant_type=authorization_code` to `https://api.trakt.tv/oauth/token` (trakt.go:69-123, const 16). Computes `ExpiresAt` from `created_at + expires_in` (115) | wrapped errors (80, 85, 92, 102); `token request failed: status N` (97); `empty access token` (106) | service.go:136 |
| `refreshTraktToken` | `func refreshTraktToken(ctx context.Context, client *http.Client, cfg ProviderConfig, refreshToken string) (*TokenData, error)` | Same endpoint with `grant_type=refresh_token` (trakt.go:125-178). New refresh token kept if returned (165-168) | wrapped errors (136, 141, 148, 158); `refresh request failed: status N` (153); `empty access token` (162) | service.go:297 |
| `fetchTraktProfile` | `func fetchTraktProfile(ctx context.Context, client *http.Client, cfg ProviderConfig, accessToken string) (*ProviderProfile, error)` | GETs `https://api.trakt.tv/users/settings` (const 17) with `Authorization`, `trakt-api-key`, `trakt-api-version: 2` headers (trakt.go:180-222, 187-190). ID = `ids.uuid`, falling back to `ids.slug` (211-215) | wrapped errors (183, 194, 204); `profile request failed: status N` (199); `empty username` (208) | service.go:150 |

### cooldown.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `WaitForCooldown` | `func WaitForCooldown(ctx context.Context, provider string) error` | Blocks until the provider's cooldown elapses; returns immediately if none active (cooldown.go:19-21 → 28-50) | `ctx.Err()` if cancelled while waiting (46) | tmdb/client.go:460, anilist/client.go:161 |
| `SetCooldown` | `func SetCooldown(provider string, delay time.Duration)` | Extends the provider's cooldown deadline by `delay`; no-op for `delay <= 0`; only ever extends, never shortens (cooldown.go:24-26 → 52-63) | — | tmdb/client.go:419, anilist/client.go:108 |

`wait` internals: expired entries are deleted lazily on read (cooldown.go:31-34); the actual wait is a `time.NewTimer(delay)` raced against `ctx.Done()` (cooldown.go:41-49). `set` keeps `max(now+delay, existing)` under the mutex (cooldown.go:57-61).

## 6. Dependencies

**Internal packages**
- `internal/crypto` — `TokenEncryptor` (AES-256-GCM) encrypts/decrypts tokens before DB writes and after DB reads; injected at cmd/main.go:155, 177. Full detail in [plumbing.md](./plumbing.md).
- `internal/adapters/postgres` — `Querier` interface; rows are `postgres.ProviderToken` (models.go:448-461) and `postgres.OauthState` (models.go:422-431). The SQL is generated by sqlc from `internal/adapters/postgres/queries/provider_tokens.sql` and `oauth_states.sql` — do not edit the `.sql.go` output.
- `internal/auth` — `auth.GetUserID(ctx)` for the authenticated user (handler.go:30, 61, 110, 134, 165, 200); `auth.Middleware.RequireAuth` guards the route group (cmd/api.go:133).
- `internal/utils` — `WriteError`, `WriteJSON`, `DecodeJSON`, `Response` envelope (handler.go throughout).

**External libraries**
- `github.com/go-chi/chi/v5` — route params `chi.URLParam(r, "provider")` (handler.go:28, 59, 132, 163, 198).
- `github.com/jackc/pgx/v5` + `pgtype` — `pgx.ErrNoRows` detection (service.go:113, 222, 280), `pgtype.UUID`/`pgtype.Text`/`pgtype.Timestamptz` conversions.
- `github.com/google/uuid` — user IDs (and the compile-only `var _ uuid.UUID`, handler.go:231).
- `log/slog` — structured logging of failures and successes.

**DB tables / queries**
- `provider_tokens` (migrations/00001_initial_schema.sql:64-79): unique `(user_id, provider)` (77), `provider` CHECK `('anilist','trakt')` (78). Queries: `UpsertProviderToken` (provider_tokens.sql:1-16), `GetProviderToken` (18-20), `GetUserProviders` (22-23), `DeleteProviderToken` (25-27), `UpdateProviderTokens` (29-36).
- `oauth_states` (migrations/00001_initial_schema.sql:83-94): unique `state` (92). Queries: `CreateOAuthState` (oauth_states.sql:1-4), `GetAndDeleteOAuthState` (12-15), plus `GetOAuthStateByState`, `DeleteOAuthState`, `CleanupExpiredOAuthStates` (6-10, 17-18) which this module does not call.

**External APIs**
- AniList OAuth: authorize `https://anilist.co/api/v2/oauth/authorize` (anilist.go:15), token `https://anilist.co/api/v2/oauth/token` (16), GraphQL `https://graphql.anilist.co` (17).
- Trakt OAuth: authorize `https://trakt.tv/oauth/authorize` (trakt.go:15), token `https://api.trakt.tv/oauth/token` (16), API base `https://api.trakt.tv` (17).
- All upstream calls go through the service's single 30s-timeout client (service.go:39-41).

**Redis keys / cooldown keys**
- No Redis usage. Cooldown keys are in-memory strings: `"tmdb"` (tmdb/client.go:470) and `"anilist"` (types.go:13).

**Route wiring**
- `cmd/api.go:132-139` mounts all six routes under `/providers` behind `RequireAuth`; `cmd/main.go:177-178` constructs service + handler. See [cmd.md](./cmd.md).

**Consumers of provider data outside this module**
- `internal/watchhistory` — `ImportFromProvider` verifies the link with `GetProviderToken` (watchhistory/service.go:304) then enqueues an async job `JobTypeProviderImport = "provider.import"` (stream/types.go:8) via `s.stream.Enqueue` (watchhistory/service.go:317-323).
- `internal/profile` — reads `GetUserProviders` directly (profile/service.go:45) and folds connections into the profile response via `normalizeProviders` (profile/service.go:182-201), using the `ProviderAniList`/`ProviderTrakt` constants (184-185).

## 7. Gotchas & design decisions

- **`ProviderConfig.AuthURL`/`TokenURL` are dead fields** (types.go:37-38). Nothing reads them — the provider endpoints are hardcoded in anilist.go:15-17 and trakt.go:15-17. The config map is checked only for `ClientID` (service.go:51-53, 101-103, 269-271).
- **PKCE is schema-ready but not implemented.** `oauth_states.code_verifier` exists (migrations/00001_initial_schema.sql:88, models.go:427) and `CreateOAuthStateParams` carries `CodeVerifier` (oauth_states.sql.go:33), but `GetAuthURL` never sets it (service.go:63-69), so the column is always NULL. Plain `state` is the only CSRF defense.
- **`token_nonce` is stored but never read.** `Encrypt` returns both a combined blob `base64(nonce‖ciphertext‖tag)` and the nonce separately (crypto/encryptor.go:59-61); `HandleCallback` and `RefreshToken` store both (service.go:182-192, 322-329), but `Decrypt` reconstructs the nonce from the blob (crypto/encryptor.go:80-81), so `provider_tokens.token_nonce` is redundant. The combined blob is what must not be truncated — `Decrypt` fails with `ErrDecryptionFailed` if `len < nonceSize` (crypto/encryptor.go:76-77).
- **"Provider not connected" can really mean "token expired".** AniList has no refresh tokens (anilist.go:114), so `GetValidToken` maps an expired, non-refreshable token to `ErrProviderNotFound` (service.go:240-242) → 404 (handler.go:177). The client sees "Provider not connected" and must re-run the OAuth flow, which is the intended UX, just with a misleading message.
- **The 5-minute buffer** (service.go:235): a token whose `expires_at` is within 5 minutes is treated as expired and force-refreshed. Protects against clock skew and in-flight request latency, at the cost of refreshing slightly early.
- **`ErrTokenRefresh` is overloaded.** The sentinel means both "provider doesn't support refresh" (service.go:266, 287) and "Trakt rejected the refresh" (service.go:303). The manual refresh route maps it to 400 "Provider does not support token refresh" (handler.go:213-214) even when the refresh actually failed upstream — a genuinely confusing response for the user. `GetValidToken` maps the same sentinel to 401 "Token expired, please reconnect" (handler.go:179), which is the more honest framing.
- **Cooldown is process-local and global.** It's an in-memory map (cooldown.go:14-16), so it is not shared across API replicas and not per-user. A 429 from one user's request throttles *all* TMDB/AniList metadata traffic in that process, and the cooldown vanishes on restart. Fine for a single-replica deployment; a distributed rate limiter (Redis) would be needed for horizontal scaling. `ponytail:` in-repo note — the hardening plan lives in docs/PROVIDER_RATE_LIMIT_HARDENING_PLAN.md.
- **Cooldown is only ever extended, never shortened** (cooldown.go:60-61), and is armed only on 429 (tmdb/client.go:416-419, anilist/client.go:106-108), never proactively. `delay <= 0` is a no-op (cooldown.go:53-55). Waiters race `ctx.Done()` against the timer (cooldown.go:44-48), so a cancelled request stops waiting.
- **The 429 path also waits inline** before retrying the same request (tmdb/client.go:428-431, anilist/client.go:116-119), so `SetCooldown` mostly protects *other concurrent* requests; the hitting request pays the delay itself.
- **Trakt profile fetch requires three headers** — `Authorization`, `trakt-api-key`, `trakt-api-version: 2` (trakt.go:187-190); missing any of them yields a non-200 from Trakt. AniList's profile fetch is a GraphQL POST with just the bearer header (anilist.go:132-134).
- **Expiry math differs per provider**: Trakt computes `ExpiresAt` from `created_at + expires_in` (trakt.go:115, 170); AniList uses `now + expires_in` with a 365-day default when the field is absent (anilist.go:107-115). Both store the absolute time in `provider_tokens.expires_at`.
- **`err` shadowing in `HandleCallback`'s profile switch**: the `switch` assigns `profile, err` inside cases (service.go:151-155), and the nil check after (158-163) relies on that; if a future provider were added without assignment, the nil check would silently pass with `profile == nil`. Currently both branches assign.
- **AniList code exchange sends JSON** despite the comment "form-encoded also works" (anilist.go:20) — `Content-Type: application/json` (anilist.go:83-84). Both formats are accepted by AniList; only JSON is implemented.
- **The cooldown test swaps the package singleton** via `providerCooldowns = &cooldownState{...}` + `t.Cleanup` (cooldown_test.go:10-12) — the only test in the package and the only place the singleton is reassigned. Keep that pattern if adding tests; a parallel test would race on the global.

## 8. Tests

- `api/internal/providers/cooldown_test.go` (31 lines) — one test, `TestCooldownWaitForCooldown` (line 9): sets a 40ms cooldown, asserts `WaitForCooldown` blocks ≥35ms (lines 14-22), then asserts the second wait returns in ≤10ms because the entry was deleted lazily (lines 24-29). It replaces the global `providerCooldowns` with a fresh instance and restores it in `t.Cleanup` (lines 10-12).
- No tests exist for the OAuth flows, encryption-at-rest, or handler error mapping — those paths are exercised manually against the real providers (see docs/manual-testing-scenarios.md at the repo root). The crypto layer's behavior is covered by the encryptor's own tests in `internal/crypto` (see [plumbing.md](./plumbing.md)).

Run: `cd api && go test ./internal/providers/`.
