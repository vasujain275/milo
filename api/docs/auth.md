# Authentication — SIMKL OAuth and Milo sessions

> `internal/auth` implements SIMKL OAuth login, initial Instance Admin claim, invited member enrollment, admin-managed memberships, operator recovery, and the public speech-mode setting used by the transcription client. It is registered by `cmd`; SIMKL access and refresh credentials remain in the API database, while the app receives only a Milo session token ([`cmd/api.go:40-65`](../cmd/api.go:40), [`handler.go:376-514`](../internal/auth/handler.go:376), [`members.go:82-251`](../internal/auth/members.go:82), [`handler.go:77-80`](../internal/auth/handler.go:77)). Speech upload details are in [speech.md](speech.md).
> Status note: PostgreSQL 16 flow coverage and the Android fixture journey have passed. They use a local SIMKL simulator; live SIMKL provider behavior remains unverified. See [Tests](#8-tests).

## 1. Overview

The package creates short-lived OAuth attempts and binds each result to the mobile client that started it. The client submits an S256 challenge and retains the matching verifier locally. The API stores the challenge, a hash of OAuth state, attempt mode, optional invite ID, and expiry; the callback records an encrypted authorization code but does not return SIMKL credentials to the app ([`handler.go:88-196`](../internal/auth/handler.go:88), [`handler.go:199-243`](../internal/auth/handler.go:199)).

After the browser callback, the app polls the selected instance's completion endpoint with its verifier. The API checks the verifier against the challenge, exchanges the code with SIMKL, resolves the numeric SIMKL identity, encrypts provider tokens, and creates a random Milo session ([`handler.go:376-514`](../internal/auth/handler.go:376)). Active members sign in without a new invite. A new identity must present an invite code, which is bound to its OAuth attempt and consumed in the same transaction that creates the member and session ([`handler.go:88-196`](../internal/auth/handler.go:88), [`handler.go:524-648`](../internal/auth/handler.go:524)). Initial setup creates the singleton admin only if it is still unclaimed; local recovery transfers it and invalidates prior sessions ([`handler.go:524-648`](../internal/auth/handler.go:524)).

Admins issue 24-hour, one-use codes. The API returns a code only at creation and stores its SHA-256 digest. Admins can list and revoke unused invites, list enrolled members, and revoke a member. Member revocation disables the membership, erases the server-side provider credentials, deletes Milo sessions and active conversation threads, then attempts SIMKL token revocation; the library projection is preserved ([`members.go:108-221`](../internal/auth/members.go:108), [`members.go:230-252`](../internal/auth/members.go:230)).

The provider endpoints and scope are constants for the official SIMKL service. The only endpoint override is an unexported test seam in Go tests; there is no production endpoint environment setting ([`provider.go:14-25`](../internal/auth/provider.go:14)).

`GET /api/v1/instance` reports `ai_workflows` and `tonight_ai` independently. `ai_workflows` follows `AI_WORKFLOWS_ENABLED`; `tonight_ai` follows `TONIGHT_AI_ENABLED`. Each is `disabled` when its flag is false, `misconfigured` when opted in but the configured Conversation client is disabled, and `available` when opted in with that client enabled. These are startup-derived configuration signals, not live provider health checks. Existing model configuration validation still runs at startup regardless of these flags, so malformed or partial enabled-provider configuration prevents startup ([`handler.go:56-94`](../internal/auth/handler.go:56), [`handler.go:146`](../internal/auth/handler.go:146), [`config.go:50-60`](../internal/auth/config.go:50), [`main.go:82-88`](../cmd/main.go:82)).

## 2. Files

| File | Purpose |
|---|---|
| `internal/auth/config.go` | Validates server OAuth and conditional setup credential, plus optional speech provider settings ([`config.go:39-76`](../internal/auth/config.go:39)). |
| `internal/auth/speech.go` | Authenticated raw WAV transcription, provider HTTP client, WAV validation, and per-account throttling; see [speech.md](speech.md). |
| `internal/auth/provider.go` | Builds official SIMKL authorization requests and performs token, identity, and revocation requests. |
| `internal/auth/handler.go` | HTTP handlers, attempt state transitions, session issuance/validation, and admin transfer. |
| `internal/auth/test_provider.go` | Test-only provider transport seam. |
| `cmd/api.go` | Registers the HTTP handlers and readiness check. |
| `cmd/recovery.go` | Local interactive operator recovery command. |
| `adapters/postgres/migrations/00002_simkl_auth.sql` | Persists auth attempts, the singleton admin and Milo sessions. |
| `adapters/postgres/migrations/00003_simkl_members.sql` | Persists invite codes, member state, and invite binding on auth attempts. |

## 3. Key flows

| Method and path | Purpose |
|---|---|
| `GET /api/v1/instance` | Returns whether initial setup is required and the configured `speech` mode (`disabled`, `openai`, `groq`, or `custom`) ([`handler.go:77-80`](../internal/auth/handler.go:77)). |
| `POST /api/v1/auth/attempts` | Starts login/bootstrap/invited enrollment using a device challenge and optional credential. |
| `GET /api/v1/auth/simkl/callback` | Receives the registered SIMKL server callback. |
| `POST /api/v1/auth/attempts/{id}/complete` | Completes a browser attempt after matching the client-held verifier. |
| `DELETE /api/v1/auth/attempts/{id}` | Cancels a verifier-bound attempt. |
| `GET /api/v1/session` | Validates the Milo bearer session and returns its role. |
| `POST /api/v1/session/logout` | Revokes the current Milo session. |
| `GET /api/v1/admin/invites` | Lists invite metadata, never codes. |
| `POST /api/v1/admin/invites` | Issues a one-use invite code. |
| `DELETE /api/v1/admin/invites/{id}` | Revokes an unused invite. |
| `GET /api/v1/admin/members` | Lists member IDs, display names, and status. |
| `DELETE /api/v1/admin/members/{id}` | Revokes a member, invalidates their Milo sessions, and deletes their active conversation threads and taste preferences. |
| `GET /api/v1/taste-memory` | Returns the authenticated account's `{ "enabled": bool }` preference-memory consent state. |
| `PUT /api/v1/taste-memory` | Updates that account-scoped consent state; it defaults to false. |
| `GET /api/v1/taste-preferences` | Lists the authenticated account’s preferences. |
| `POST /api/v1/taste-preferences` | Creates a validated preference for the authenticated account. |
| `PUT /api/v1/taste-preferences/{id}` | Replaces an owned preference; other-account IDs are opaque 404s. |
| `DELETE /api/v1/taste-preferences/{id}` | Deletes an owned preference; other-account IDs are opaque 404s. |
| `DELETE /api/v1/taste-preferences` | Deletes all preferences for the authenticated account, including while consent is off. |

The route table is registered in `NewAPI` ([`cmd/api.go:40-77`](../cmd/api.go:40)); request bodies and status handling are implemented by the referenced handler methods below. Taste-preference validation and persistence are documented in [`taste_preferences.md`](taste_preferences.md).

### Login and first admin claim

```text
App                     Milo API / PostgreSQL             SIMKL
 | POST attempt (S256, optional setup credential) |
 |--------------------->| check admin; store attempt    |
 |<---------------------| attempt ID + authorization URL|
 | open SIMKL URL ------------------------------------->|
 |                                      callback (state, code)
 |                         <------------------------------|
 |                         hash state; encrypt code       |
 | poll completion + verifier |
 |--------------------->| verify S256; exchange code ---->|
 |                      |<---- token + verified account --|
 |                      | encrypt provider tokens; commit admin/session
 |<---------------------| Milo session token              |
```

The callback requires the configured issuer and an unexpired pending state; it stores only an encrypted code and returns a responsive, self-contained Milo result page. Both success and failure pages use the dark Milo palette, inline icons and reduced-motion-aware entrance styling. They set `no-store` and `no-referrer`. The success page says SIMKL approved access and instructs the user to switch back to Milo; the app then completes the code exchange and session handoff through its existing polling flow. The page does not claim the account is connected before that exchange succeeds. Its return cue is static text, with no external assets, scripts or custom deep links ([`handler.go:199-243`](../internal/auth/handler.go:199), [`handler.go:386-444`](../internal/auth/handler.go:386)). Completion checks the verifier before provider exchange and commits the account/session in a database transaction ([`handler.go:376-514`](../internal/auth/handler.go:376), [`handler.go:524-648`](../internal/auth/handler.go:524)).

`POST /api/v1/auth/attempts` accepts `device_challenge` and one optional credential: `setup_credential` while unclaimed or `invite_code` after bootstrap. Supplying both is rejected. A known active member may sign in without either credential. An unknown or revoked SIMKL identity must use an active invite. The challenge is canonical base64url encoding of 32 bytes. The route returns an attempt UUID and provider authorization URL ([`handler.go:88-196`](../internal/auth/handler.go:88)). An invite code is 32 random bytes encoded as base64url, expires after 24 hours, and is stored by SHA-256 digest. Issuance is limited to 20 per instance per hour, and invite attempts are limited to 10 per invite per hour ([`members.go:22-46`](../internal/auth/members.go:22), [`members.go:108-148`](../internal/auth/members.go:108), [`handler.go:149-184`](../internal/auth/handler.go:149)).

Invite lookup errors distinguish invalid, expired, used, and revoked codes. These errors are returned only for the submitted code; the invite value itself is never returned in errors or list responses ([`members.go:22-46`](../internal/auth/members.go:22), [`handler.go:124-135`](../internal/auth/handler.go:124)). The app's messages tell the user to retry or request a new code without disclosing member identity.

After SIMKL verifies the account identity, the transaction locks the attempt, schema marker and relevant identity rows. For invite enrollment, it also locks the invite, rechecks its status/expiry, marks it used, and creates the member and session together. A retry after cancellation can use the same still-active code; failed or replayed OAuth attempts cannot create a member without a fresh successful transaction ([`handler.go:524-648`](../internal/auth/handler.go:524)).

Admin endpoints require a live admin Milo session, validated against the database on every request ([`members.go:48-80`](../internal/auth/members.go:48)). Invite listing includes `id`, `expires_at`, and status, with expiry computed for display. Creating an invite returns `{id, code, expires_at}` once. Revoking an unused active invite returns 204; missing or already unavailable invites return a not-found error. Member revocation returns 204 and is idempotent ([`members.go:82-156`](../internal/auth/members.go:82), [`members.go:189-221`](../internal/auth/members.go:189)). Member listing returns the SIMKL numeric account ID as a string in both `id` and `name`, plus active/revoked status ([`members.go:158-187`](../internal/auth/members.go:158)).

Member revocation is separate from invite cancellation. It locks the admin and member rows, marks the member revoked, clears encrypted access and refresh credentials and taste-memory consent, deletes all their Milo sessions, conversation threads, and taste preferences, commits, then best-effort revokes the current SIMKL access token. The member's upstream SIMKL library and local library projection are not modified. Re-enrollment starts with consent off. Admin recovery clears preference rows for the old admin and transferred account and sets consent off for the resulting admin identity. On successful transfer it deletes the old admin's recommendation impression parents; feedback rows and mutation receipts cascade with those parents, so their card feedback and reason are removed in the same transaction. A failed transfer rolls this cleanup back. Disabling taste memory from settings retains preferences until the user deletes them; a bulk delete is available while consent is off. Deleting active conversation rows does not erase prior database backups or content already sent to external model or speech providers ([`members.go:189-259`](../internal/auth/members.go:189), [`handler.go:622-640`](../internal/auth/handler.go:622), [`handler.go:690-693`](../internal/auth/handler.go:690), [`conversation.md`](conversation.md), [`taste_preferences.md`](taste_preferences.md)). Each protected session check also verifies active membership; refresh uses the member's own credentials, and invalid provider credentials invalidate that membership and sessions ([`handler.go:682-793`](../internal/auth/handler.go:682)).

### Callback, completion, and cancellation

`GET /api/v1/auth/simkl/callback` checks `iss`, state, code, attempt status and expiry before recording the callback ([`handler.go:199-243`](../internal/auth/handler.go:199)). `POST /api/v1/auth/attempts/{id}/complete` requires the original verifier. It returns pending while the callback has not arrived, and rejects denied, cancelled, expired, replayed, or mismatched attempts with an error response ([`handler.go:376-514`](../internal/auth/handler.go:376)). `DELETE /api/v1/auth/attempts/{id}` uses the same verifier binding to cancel an unfinished attempt ([`handler.go:672-715`](../internal/auth/handler.go:672)).

The app polls its configured instance, not a URL supplied by the callback. The callback page tells the user to return to Milo; app-side polling is the handoff mechanism ([`instance_api.dart:1-21`](../../app/lib/features/instance/data/instance_api.dart:1), [`instance_controller.dart:137-220`](../../app/lib/features/instance/controller/instance_controller.dart:137)).

### Local operator recovery

Run `milo admin-recover` on the deployment host with the normal database and SIMKL OAuth configuration available to the process. The command requires interactive confirmation, starts a one-time recovery attempt, prints the official SIMKL authorization URL, and waits up to ten minutes for the callback and transfer ([`recovery.go:18-65`](../cmd/recovery.go:18)). Do not put secrets in command arguments. The operator opens the URL in a trusted browser; the API performs the provider exchange and verifies the returned SIMKL identity before transfer ([`handler.go:179-221`](../internal/auth/handler.go:179)).

The transfer is a database transaction: it replaces the singleton identity and encrypted provider tokens, deletes all existing Milo sessions and old-admin recommendation impressions (cascading their feedback and request receipts), and records attempt completion. If the new admin was a member, that membership is marked revoked and its stored credentials are cleared in the same transaction. After commit, recovery best-effort revokes the prior admin token and, when applicable, the transferred member token. The new owner signs in again in the app to obtain a session with the admin role. Recovery must remain an explicit operator action; it is not an HTTP endpoint ([`handler.go:278-297`](../internal/auth/handler.go:278), [`handler.go:543-570`](../internal/auth/handler.go:543)).

If the process is interrupted during recovery, wait until the attempt's ten-minute lifetime has elapsed, then rerun `milo admin-recover`. `BeginRecovery` closes expired open attempts before inserting a new one; transfer locks and rechecks its attempt status and expiry. An unexpired active attempt prevents a concurrent recovery, and the command reports that conflict ([`handler.go:300-324`](../internal/auth/handler.go:300), [`handler.go:524-648`](../internal/auth/handler.go:524), [`recovery.go:51-74`](../cmd/recovery.go:51)).

Attempt creation and recovery also run bounded cleanup: up to 100 expired open attempts are marked expired, and up to 100 terminal attempts older than one day are deleted per cleanup pass. Terminal transitions clear encrypted authorization codes and verifiers ([`handler.go:655-670`](../internal/auth/handler.go:655)).

## 4. Key types

| Type | Purpose |
|---|---|
| `Config` | OAuth client ID/secret, exact callback URL, encryption key, optional setup credential, and optional speech provider/key/endpoint/model settings ([`config.go:10-20`](../internal/auth/config.go:10)). |
| `Handler` | Holds the SQL database, validated config, token encryptor, official provider client, speech client/account limits, and clock ([`handler.go:27-37`](../internal/auth/handler.go:27)). |
| `provider` | Owns SIMKL OAuth requests and official endpoint constants ([`provider.go:14-25`](../internal/auth/provider.go:14)). |
| `createAttemptRequest` | App request with device challenge and optional setup credential or invite code ([`handler.go:77-81`](../internal/auth/handler.go:77)). |
| `createAttemptResponse` | Attempt identifier and browser authorization URL; it contains no provider token ([`handler.go:83-86`](../internal/auth/handler.go:83)). |
| `inviteListItem` | Admin-visible invite metadata without the one-time code ([`members.go:16-20`](../internal/auth/members.go:16)). |

Attempts expire after ten minutes; Milo sessions expire after thirty days ([`handler.go:23-24`](../internal/auth/handler.go:23)). The session token is random and only its SHA-256 digest is persisted ([`handler.go:419-483`](../internal/auth/handler.go:419)).

## 5. Function reference

| Function | Signature | What it does | Errors / HTTP behavior | Called by |
|---|---|---|---|---|
| `Config.Validate` | `func (c Config) Validate(requireSetup bool) error` | Requires client ID/secret, a valid exact HTTPS callback suffix, a 32-byte-minimum encryption key, and optionally a 32-byte-minimum setup credential ([`config.go:18-33`](../internal/auth/config.go:18)). | Returns config errors without secret values. | `main`, `NewHandler` |
| `Config.ValidateBase` | `func (c Config) ValidateBase() error` | Adds speech configuration validation to base SIMKL config validation ([`config.go:39-47`](../internal/auth/config.go:39)). | Returns a configuration error for unsupported provider combinations or malformed custom HTTPS endpoint ([`config.go:49-76`](../internal/auth/config.go:49)). | `NewHandler`, startup |
| `NewHandler` | `func NewHandler(db *sql.DB, config Config) (*Handler, error)` | Validates base config and builds encryptor/provider ([`handler.go:34-48`](../internal/auth/handler.go:34)). | Rejects nil DB or invalid config. | `cmd/main.go`, `cmd/recovery.go` |
| `Instance` | `func (h *Handler) Instance(w http.ResponseWriter, r *http.Request)` | Reports setup status and public speech mode without exposing credentials ([`handler.go:77-80`](../internal/auth/handler.go:77)). | 503 on query failure. | `GET /api/v1/instance` |
| `CreateAttempt` | `func (h *Handler) CreateAttempt(w http.ResponseWriter, r *http.Request)` | Validates challenge and setup credential or invite code, applies invite attempt throttle, chooses login/setup/invite mode, and persists the pending attempt ([`handler.go:88-164`](../internal/auth/handler.go:88)). | 400 malformed input; 403 invalid setup or invite code; 409 invite required after OAuth for an unknown identity; 429 invite rate limit; 503 storage failure. | `POST /api/v1/auth/attempts` |
| `Callback` | `func (h *Handler) Callback(w http.ResponseWriter, r *http.Request)` | Validates issuer/state and records encrypted code, or completes recovery mode ([`handler.go:129-221`](../internal/auth/handler.go:133)). | Returns generic no-store browser result page. | SIMKL callback route |
| `BeginRecovery` | `func (h *Handler) BeginRecovery(ctx context.Context) (string, error)` | Expires old recovery attempts and stores a new one with encrypted verifier, then returns authorization URL ([`handler.go:223-247`](../internal/auth/handler.go:223)). | Error if an unexpired recovery conflicts or storage/crypto fails. | `runAdminRecovery` |
| `WaitRecovery` | `func (h *Handler) WaitRecovery(ctx context.Context, output io.Writer) error` | Polls recovery status until transfer, denial, cancellation, or expiry ([`handler.go:249-278`](../internal/auth/handler.go:249)). | Returns terminal status/error; polls once per second. | `runAdminRecovery` |
| `CompleteAttempt` | `func (h *Handler) CompleteAttempt(w http.ResponseWriter, r *http.Request)` | Verifies device proof, exchanges callback code, verifies identity, then atomically records an admin/member session and consumes an invite when required ([`handler.go:376-514`](../internal/auth/handler.go:376)). | Pending/conflict/gone and sanitized invite or provider errors. | completion route |
| `commitIdentity` | `func (h *Handler) commitIdentity(ctx context.Context, id uuid.UUID, mode string, userID int64, inviteID, accessCipher, refreshCipher string, accessExpiry time.Time, rawSession string) error` | Enforces admin claim/transfer, active member login, or invite redemption and commits account/session changes together ([`handler.go:524-648`](../internal/auth/handler.go:524)). | Transaction errors, identity conflict, invite required/invalid/expired/used/revoked. | `CompleteAttempt`, recovery callback |
| `DeleteAttempt` | `func (h *Handler) DeleteAttempt(w http.ResponseWriter, r *http.Request)` | Verifier-bound cancellation for unfinished attempt ([`handler.go:672-715`](../internal/auth/handler.go:672)). | Rejects invalid ID/proof or non-cancellable state. | DELETE attempt route |
| `Session` | `func (h *Handler) Session(w http.ResponseWriter, r *http.Request)` | Validates Milo bearer token and active provider account, returning admin or member role ([`handler.go:721-753`](../internal/auth/handler.go:721)). | 401 for invalid/expired/revoked session; 503 auth/provider failure. | `GET /api/v1/session` |
| `validateMemberProviderSession` | `func (h *Handler) validateMemberProviderSession(ctx context.Context, tokenHash []byte) error` | Locks and validates the active member's session and credentials, refreshing with that member's SIMKL refresh token when needed ([`handler.go:755-819`](../internal/auth/handler.go:755)). | Invalidates member sessions on provider identity/authentication failure; returns DB/provider errors. | `Session`, `requireAdmin` |
| `invalidateMemberTx` | `func (h *Handler) invalidateMemberTx(ctx context.Context, tx *sql.Tx, userID int64) error` | Marks a member revoked, clears encrypted provider credentials, deletes their Milo sessions and taste preferences in the caller's transaction ([`handler.go:900-913`](../internal/auth/handler.go:900)). | Returns transaction query errors. | `validateMemberProviderSession` |
| `Logout` | `func (h *Handler) Logout(w http.ResponseWriter, r *http.Request)` | Revokes the current Milo session; it does not revoke SIMKL authorization ([`handler.go:834-852`](../internal/auth/handler.go:834)). | Returns no content or unauthorized. | `POST /api/v1/session/logout` |
| `ListInvites` | `func (h *Handler) ListInvites(w http.ResponseWriter, r *http.Request)` | Returns invite ID, expiry, and status without exposing code ([`members.go:82-106`](../internal/auth/members.go:82)). | 401/403/503 on access or storage failures. | `GET /api/v1/admin/invites` |
| `CreateInvite` | `func (h *Handler) CreateInvite(w http.ResponseWriter, r *http.Request)` | Generates and stores a random code digest with a 24-hour expiry, returning the code once ([`members.go:108-134`](../internal/auth/members.go:108)). | 401/403; 429 issue rate limit; 500/503 generation or storage error. | `POST /api/v1/admin/invites` |
| `RevokeInvite` | `func (h *Handler) RevokeInvite(w http.ResponseWriter, r *http.Request)` | Marks an active, unused invite revoked ([`members.go:136-156`](../internal/auth/members.go:136)). | 204, 404 when no active invite matches, or 401/403/503. | `DELETE /api/v1/admin/invites/{id}` |
| `ListMembers` | `func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request)` | Lists member IDs, names, and active/revoked status ([`members.go:158-187`](../internal/auth/members.go:158)). | 401/403/503 on access or storage failures. | `GET /api/v1/admin/members` |
| `RevokeMember` | `func (h *Handler) RevokeMember(w http.ResponseWriter, r *http.Request)` | Atomically disables a member and deletes their Milo sessions, then best-effort revokes the provider token ([`members.go:189-221`](../internal/auth/members.go:189)). | 204, 404 for missing/member-admin ID, or 401/403/503. | `DELETE /api/v1/admin/members/{id}` |

## 6. Dependencies

- PostgreSQL tables: `simkl_admin`, `auth_attempts`, `milo_sessions`, `simkl_invites`, `simkl_members`, and `simkl_taste_preferences` ([`00003_simkl_members.sql:1-39`](../internal/adapters/postgres/migrations/00003_simkl_members.sql:1), [`00014_taste_preferences.sql:6-38`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:6)).
- Internal package: `internal/crypto` AES-GCM encryptor ([`handler.go:21`](../internal/auth/handler.go:21)).
- Provider endpoints: SIMKL authorization, token exchange, user settings, and revoke; scope `media:read media:write` ([`provider.go:14-21`](../internal/auth/provider.go:14)).
- HTTP routes are registered in [`cmd/api.go`](../cmd/api.go); startup configuration and readiness are in [`cmd/main.go`](../cmd/main.go) and [`cmd/api.go`](../cmd/api.go).

## 7. Gotchas & design decisions

- `SIMKL_REDIRECT_URL` must be configured explicitly as the public HTTPS callback and registered byte-for-byte with the SIMKL server app. It must end in `/api/v1/auth/simkl/callback`; the API does not infer public scheme or host from proxy headers ([`config.go:18-33`](../internal/auth/config.go:18)).
- Startup requires client ID, secret, callback and encryption key. The setup credential is required only until the database has an admin; the key must be at least 32 bytes and is SHA-256-derived by the encryptor ([`main.go:72-92`](../cmd/main.go:72), [`config.go:18-39`](../internal/auth/config.go:18), [`encryptor.go:17-39`](../internal/crypto/encryptor.go:17)).
- Speech settings are optional and disabled by default; see [speech.md](speech.md) for provider modes, request limits, user disclosure, and data handling. The API key is only used by the server's transcription client ([`config.go:49-76`](../internal/auth/config.go:49), [`speech.go:137-162`](../internal/auth/speech.go:137)).
- Initial claim races are resolved by the durable singleton admin row and transaction. Normal login is limited to the current admin or an active member; a revoked identity must redeem a newly issued invite ([`handler.go:543-648`](../internal/auth/handler.go:543)).
- `GET /api/v1/session` and upstream-dependent catalog, write, and refresh operations retain strict provider identity/credential validation. Cached `GET /api/v1/library`, `/api/v1/next-up`, `/api/v1/discovery`, and `/api/v1/recommendations` instead check the live Milo session and active account locally under account/session locks, without decrypting credentials or calling SIMKL identity; expiry, logout, and membership revocation still deny them immediately ([`handler.go:721-903`](../internal/auth/handler.go:721), [`library.go:48-58`](../internal/auth/library.go:48), [`library.go:419-495`](../internal/auth/library.go:203), [`next_up.go:34-40`](../internal/auth/next_up.go:34), [`discovery.go:93-101`](../internal/auth/discovery.go:93), [`recommendations.go:28-36`](../internal/auth/recommendations.go:28)).
- The app persists only the Milo token using platform secure storage; SIMKL tokens are encrypted on the server ([`token_storage.dart:5-39`](../../app/lib/core/auth/token_storage.dart:5), [`handler.go:524-648`](../internal/auth/handler.go:524)).
- The partial unique index allows one open recovery attempt. Expired attempts are closed before a retry, and the transfer transaction rechecks attempt status and expiry ([`00002_simkl_auth.sql:37-37`](../internal/adapters/postgres/migrations/00002_simkl_auth.sql:37), [`handler.go:300-324`](../internal/auth/handler.go:300), [`handler.go:524-648`](../internal/auth/handler.go:524)).
- Invite codes are shown once; the database stores only their SHA-256 digest. Up to 20 codes can be issued per hour across the instance, and each invite can start up to 10 OAuth attempts per hour. Revoke a specific unused code when it should no longer work ([`members.go:108-148`](../internal/auth/members.go:108), [`handler.go:149-184`](../internal/auth/handler.go:149), [`members.go:151-171`](../internal/auth/members.go:151)).
- A revoked member retains their SIMKL library and invite history, while the Milo membership remains in revoked state to prevent silent re-enrollment. Taste preferences are deleted and consent reset on revocation or provider-driven invalidation; re-enrollment starts with consent off. Recovery clears taste preferences for the old admin and transferred account and resets consent for the resulting admin. Physical account deletion cascades preference rows. Recovery can transfer the admin role to a current member; that member's Milo session is cleared and membership revoked as part of the transfer ([`handler.go:560-570`](../internal/auth/handler.go:560), [`00003_simkl_members.sql:21-36`](../internal/adapters/postgres/migrations/00003_simkl_members.sql:21)).
- Library refresh is foreground-only and serialized per SIMKL account. Revoking a member blocks future protected requests and refreshes while retaining their local library projection; there is no queued/background sync to cancel ([`library.go:52-67`](../internal/auth/library.go:52), [`00004_simkl_library.sql:6-26`](../internal/adapters/postgres/migrations/00004_simkl_library.sql:6)).

## 8. Tests

`TestAuthFlowsPostgres` in `api/internal/auth/flows_integration_test.go` passed against PostgreSQL 16. Its subtests cover state/PKCE and replay rejection, concurrent first claim, failed recovery followed by successful retry and session invalidation, and serialized refresh with revoked-provider handling. It requires `MILO_TEST_DATABASE_URL` to point to a disposable PostgreSQL cluster; the provider is a local TLS test server. Configuration/provider unit tests are in `config_test.go` and `provider_test.go`.

`TestMemberInviteLifecyclePostgres` in `members_integration_test.go` covers invite issuance, direct-login rejection, use/replay, membership revocation, and session denial against PostgreSQL and the local HTTPS SIMKL provider fixture. `TestAuthFlowsPostgres` additionally covers recovery transfer to an existing member. The Android fixture journey exercises invited enrollment and admin member management on separate sessions. These fixtures do not verify live SIMKL behavior. Run API tests with `MILO_TEST_DATABASE_URL` set to a disposable PostgreSQL cluster. Taste-preference CRUD and migration/schema-guard coverage are documented in [`taste_preferences.md`](taste_preferences.md) and [`schema.md`](schema.md).

The operator CLI recovery path is separately covered by `TestAdminRecoveryCLIWithLocalTLSProvider` in `api/cmd/recovery_integration_test.go`; it passed against disposable PostgreSQL 16 with a local TLS provider fixture. The test runs the shared CLI approval flow, checks the authorization URL, sends the callback, and verifies admin replacement and session clearing. Run it from `api/` with `MILO_TEST_DATABASE_URL="$DISPOSABLE_PG_URL" go test -tags integration ./cmd -run TestAdminRecoveryCLIWithLocalTLSProvider -count=1`. This also does not exercise live SIMKL.
