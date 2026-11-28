# Authentication — SIMKL OAuth and Milo sessions

> `internal/auth` implements the active SIMKL login, initial Instance Admin claim, and operator recovery flow. It is registered by `cmd`; SIMKL access and refresh credentials remain in the API database, while the app receives only a Milo session token ([`cmd/api.go:40-52`](../cmd/api.go:40), [`handler.go:303-418`](../internal/auth/handler.go:303)).
> Status note: PostgreSQL 16 flow coverage and the Android fixture journey have passed. They use a local SIMKL simulator; live SIMKL provider behavior remains unverified. See [Tests](#8-tests).

## 1. Overview

The package creates short-lived OAuth attempts and binds each result to the mobile client that started it. The client submits an S256 challenge and retains the matching verifier locally. The API stores the challenge, a hash of OAuth state, attempt mode, and expiry; the callback records an encrypted authorization code but does not return SIMKL credentials to the app ([`handler.go:85-127`](../internal/auth/handler.go:85), [`handler.go:133-178`](../internal/auth/handler.go:133)).

After the browser callback, the app polls the selected instance's completion endpoint with its verifier. The API checks the verifier against the challenge, exchanges the code with SIMKL, resolves the numeric SIMKL identity, encrypts provider tokens, and creates a random Milo session ([`handler.go:296-451`](../internal/auth/handler.go:303)). Existing sign-in is limited to the already-claimed SIMKL identity. Initial setup creates the singleton admin only if it is still unclaimed; local recovery transfers it and invalidates existing Milo sessions ([`handler.go:419-483`](../internal/auth/handler.go:419)).

The provider endpoints and scope are constants for the official SIMKL service. The only endpoint override is an unexported test seam in Go tests; there is no production endpoint environment setting ([`provider.go:14-25`](../internal/auth/provider.go:14)).

## 2. Files

| File | Purpose |
|---|---|
| `internal/auth/config.go` | Validates server OAuth settings and conditional setup credential. |
| `internal/auth/provider.go` | Builds official SIMKL authorization requests and performs token, identity, and revocation requests. |
| `internal/auth/handler.go` | HTTP handlers, attempt state transitions, session issuance/validation, and admin transfer. |
| `internal/auth/test_provider.go` | Test-only provider transport seam. |
| `cmd/api.go` | Registers the HTTP handlers and readiness check. |
| `cmd/recovery.go` | Local interactive operator recovery command. |
| `adapters/postgres/migrations/00002_simkl_auth.sql` | Persists auth attempts, the singleton admin and Milo sessions. |

## 3. Key flows

| Method and path | Purpose |
|---|---|
| `GET /api/v1/instance` | Returns whether initial setup is required. |
| `POST /api/v1/auth/attempts` | Starts login/bootstrap using a device challenge and optional first-claim credential. |
| `GET /api/v1/auth/simkl/callback` | Receives the registered SIMKL server callback. |
| `POST /api/v1/auth/attempts/{id}/complete` | Completes a browser attempt after matching the client-held verifier. |
| `DELETE /api/v1/auth/attempts/{id}` | Cancels a verifier-bound attempt. |
| `GET /api/v1/session` | Validates the Milo bearer session and returns its role. |
| `POST /api/v1/session/logout` | Revokes the current Milo session. |

The route table is registered in `NewAPI` ([`cmd/api.go:40-52`](../cmd/api.go:40)); request bodies and status handling are implemented by the referenced handler methods below.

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

The callback requires the configured issuer and an unexpired pending state; it stores only an encrypted code and returns a no-store result page ([`handler.go:133-178`](../internal/auth/handler.go:133), [`handler.go:287-302`](../internal/auth/handler.go:287)). Completion checks the verifier before provider exchange and commits the account/session in a serializable transaction ([`handler.go:303-418`](../internal/auth/handler.go:303), [`handler.go:419-483`](../internal/auth/handler.go:419)).

`POST /api/v1/auth/attempts` accepts `device_challenge` and, only while the instance is unclaimed, `setup_credential`. The challenge is canonical base64url encoding of 32 bytes. The route returns an attempt UUID and provider authorization URL ([`handler.go:75-127`](../internal/auth/handler.go:75)). An invalid or absent setup credential is rejected before starting first-claim OAuth ([`handler.go:99-109`](../internal/auth/handler.go:99)).

### Callback, completion, and cancellation

`GET /api/v1/auth/simkl/callback` checks `iss`, state, code, attempt status and expiry before recording the callback ([`handler.go:133-178`](../internal/auth/handler.go:133)). `POST /api/v1/auth/attempts/{id}/complete` requires the original verifier. It returns pending while the callback has not arrived, and rejects denied, cancelled, expired, replayed, or mismatched attempts with an error response ([`handler.go:303-418`](../internal/auth/handler.go:303)). `DELETE /api/v1/auth/attempts/{id}` uses the same verifier binding to cancel an unfinished attempt ([`handler.go:505-553`](../internal/auth/handler.go:505)).

The app polls its configured instance, not a URL supplied by the callback. The callback page tells the user to return to Milo; app-side polling is the handoff mechanism ([`instance_api.dart:1-21`](../../app/lib/features/instance/data/instance_api.dart:1), [`instance_controller.dart:137-220`](../../app/lib/features/instance/controller/instance_controller.dart:137)).

### Local operator recovery

Run `milo admin-recover` on the deployment host with the normal database and SIMKL OAuth configuration available to the process. The command requires interactive confirmation, starts a one-time recovery attempt, prints the official SIMKL authorization URL, and waits up to ten minutes for the callback and transfer ([`recovery.go:18-65`](../cmd/recovery.go:18)). Do not put secrets in command arguments. The operator opens the URL in a trusted browser; the API performs the provider exchange and verifies the returned SIMKL identity before transfer ([`handler.go:179-221`](../internal/auth/handler.go:179)).

The transfer is a database transaction: it replaces the singleton identity and encrypted provider tokens, deletes all existing Milo sessions, and records attempt completion. A successful transfer best-effort revokes the prior provider access token ([`handler.go:419-483`](../internal/auth/handler.go:419), [`handler.go:179-221`](../internal/auth/handler.go:179)). The new owner signs in again in the app to obtain a session with the admin role. Recovery must remain an explicit operator action; it is not an HTTP endpoint.

If the process is interrupted during recovery, wait until the attempt's ten-minute lifetime has elapsed, then rerun `milo admin-recover`. `BeginRecovery` closes expired open attempts before inserting a new one; transfer locks and rechecks its attempt status and expiry. An unexpired active attempt prevents a concurrent recovery, and the command reports that conflict ([`handler.go:223-250`](../internal/auth/handler.go:223), [`handler.go:419-486`](../internal/auth/handler.go:419), [`recovery.go:51-54`](../cmd/recovery.go:51)).

Attempt creation and recovery also run bounded cleanup: up to 100 expired open attempts are marked expired, and up to 100 terminal attempts older than one day are deleted per cleanup pass. Terminal transitions clear encrypted authorization codes and verifiers ([`handler.go:488-503`](../internal/auth/handler.go:488)).

## 4. Key types

| Type | Purpose |
|---|---|
| `Config` | OAuth client ID/secret, exact callback URL, encryption key, and optional setup credential ([`config.go:10-16`](../internal/auth/config.go:10)). |
| `Handler` | Holds the SQL database, validated config, token encryptor, official provider client, and clock ([`handler.go:26-32`](../internal/auth/handler.go:26)). |
| `provider` | Owns SIMKL OAuth requests and official endpoint constants ([`provider.go:14-25`](../internal/auth/provider.go:14)). |
| `createAttemptRequest` | App request with device challenge and optional setup credential ([`handler.go:75-79`](../internal/auth/handler.go:75)). |
| `createAttemptResponse` | Attempt identifier and browser authorization URL; it contains no provider token ([`handler.go:81-84`](../internal/auth/handler.go:81)). |

Attempts expire after ten minutes; Milo sessions expire after thirty days ([`handler.go:23-24`](../internal/auth/handler.go:23)). The session token is random and only its SHA-256 digest is persisted ([`handler.go:419-483`](../internal/auth/handler.go:419)).

## 5. Function reference

| Function | Signature | What it does | Errors / HTTP behavior | Called by |
|---|---|---|---|---|
| `Config.Validate` | `func (c Config) Validate(requireSetup bool) error` | Requires client ID/secret, a valid exact HTTPS callback suffix, a 32-byte-minimum encryption key, and optionally a 32-byte-minimum setup credential ([`config.go:18-33`](../internal/auth/config.go:18)). | Returns config errors without secret values. | `main`, `NewHandler` |
| `NewHandler` | `func NewHandler(db *sql.DB, config Config) (*Handler, error)` | Validates base config and builds encryptor/provider ([`handler.go:34-48`](../internal/auth/handler.go:34)). | Rejects nil DB or invalid config. | `cmd/main.go`, `cmd/recovery.go` |
| `Instance` | `func (h *Handler) Instance(w http.ResponseWriter, r *http.Request)` | Reports whether setup is still required ([`handler.go:66-73`](../internal/auth/handler.go:66)). | 503 on query failure. | `GET /api/v1/instance` |
| `CreateAttempt` | `func (h *Handler) CreateAttempt(w http.ResponseWriter, r *http.Request)` | Validates challenge and setup credential, chooses login/setup mode, persists pending attempt ([`handler.go:85-127`](../internal/auth/handler.go:85)). | 400 malformed input; 403 invalid setup credential; 503 storage failure. | `POST /api/v1/auth/attempts` |
| `Callback` | `func (h *Handler) Callback(w http.ResponseWriter, r *http.Request)` | Validates issuer/state and records encrypted code, or completes recovery mode ([`handler.go:129-221`](../internal/auth/handler.go:133)). | Returns generic no-store browser result page. | SIMKL callback route |
| `BeginRecovery` | `func (h *Handler) BeginRecovery(ctx context.Context) (string, error)` | Expires old recovery attempts and stores a new one with encrypted verifier, then returns authorization URL ([`handler.go:223-247`](../internal/auth/handler.go:223)). | Error if an unexpired recovery conflicts or storage/crypto fails. | `runAdminRecovery` |
| `WaitRecovery` | `func (h *Handler) WaitRecovery(ctx context.Context, output io.Writer) error` | Polls recovery status until transfer, denial, cancellation, or expiry ([`handler.go:249-278`](../internal/auth/handler.go:249)). | Returns terminal status/error; polls once per second. | `runAdminRecovery` |
| `CompleteAttempt` | `func (h *Handler) CompleteAttempt(w http.ResponseWriter, r *http.Request)` | Verifies device proof, exchanges callback code, verifies identity, and atomically records session ([`handler.go:299-413`](../internal/auth/handler.go:299)). | Pending/conflict/gone and sanitized failure responses. | completion route |
| `commitIdentity` | `func (h *Handler) commitIdentity(ctx context.Context, id uuid.UUID, mode string, userID int64, accessCipher, refreshCipher string, accessExpiry time.Time, rawSession string) error` | Enforces the one-admin claim/transfer and commits session or clears sessions on recovery ([`handler.go:415-459`](../internal/auth/handler.go:415)). | Transaction errors or identity/account conflict. | `CompleteAttempt`, recovery callback |
| `DeleteAttempt` | `func (h *Handler) DeleteAttempt(w http.ResponseWriter, r *http.Request)` | Verifier-bound cancellation for unfinished attempt ([`handler.go:505-553`](../internal/auth/handler.go:505)). | Rejects invalid ID/proof or non-cancellable state. | DELETE attempt route |
| `Session` | `func (h *Handler) Session(w http.ResponseWriter, r *http.Request)` | Validates Milo bearer token and provider account ([`handler.go:554-581`](../internal/auth/handler.go:554)). | 401 for invalid/expired session. | `GET /api/v1/session` |
| `Logout` | `func (h *Handler) Logout(w http.ResponseWriter, r *http.Request)` | Revokes the current Milo session; it does not revoke SIMKL authorization ([`handler.go:582-603`](../internal/auth/handler.go:582)). | Returns no content or unauthorized. | `POST /api/v1/session/logout` |

## 6. Dependencies

- PostgreSQL tables: `simkl_admin`, `auth_attempts`, `milo_sessions` ([`00002_simkl_auth.sql:1-76`](../internal/adapters/postgres/migrations/00002_simkl_auth.sql:1)).
- Internal package: `internal/crypto` AES-GCM encryptor ([`handler.go:21`](../internal/auth/handler.go:21)).
- Provider endpoints: SIMKL authorization, token exchange, user settings, and revoke; scope `media:read media:write` ([`provider.go:14-21`](../internal/auth/provider.go:14)).
- HTTP routes are registered in [`cmd/api.go`](../cmd/api.go); startup configuration and readiness are in [`cmd/main.go`](../cmd/main.go) and [`cmd/api.go`](../cmd/api.go).

## 7. Gotchas & design decisions

- `SIMKL_REDIRECT_URL` must be configured explicitly as the public HTTPS callback and registered byte-for-byte with the SIMKL server app. It must end in `/api/v1/auth/simkl/callback`; the API does not infer public scheme or host from proxy headers ([`config.go:18-33`](../internal/auth/config.go:18)).
- Startup requires client ID, secret, callback and encryption key. The setup credential is required only until the database has an admin; the key must be at least 32 bytes and is SHA-256-derived by the encryptor ([`main.go:72-92`](../cmd/main.go:72), [`config.go:18-39`](../internal/auth/config.go:18), [`encryptor.go:17-39`](../internal/crypto/encryptor.go:17)).
- Initial claim races are resolved by the durable singleton admin constraint and transaction; normal login can create a session only for the claimed SIMKL identity ([`handler.go:419-483`](../internal/auth/handler.go:419)).
- Session validation checks SIMKL identity and refreshes credentials near expiry while holding a transaction lock; revoked provider credentials invalidate local sessions ([`handler.go:604-690`](../internal/auth/handler.go:604)).
- The app persists only the Milo token using platform secure storage; SIMKL tokens are encrypted on the server ([`token_storage.dart:5-39`](../../app/lib/core/auth/token_storage.dart:5), [`handler.go:419-483`](../internal/auth/handler.go:419)).
- The partial unique index allows one open recovery attempt. Expired attempts are closed before a retry, and the transfer transaction rechecks attempt status and expiry ([`00002_simkl_auth.sql:37-37`](../internal/adapters/postgres/migrations/00002_simkl_auth.sql:37), [`handler.go:223-244`](../internal/auth/handler.go:223), [`handler.go:419-483`](../internal/auth/handler.go:419)).

## 8. Tests

`TestAuthFlowsPostgres` in `api/internal/auth/flows_integration_test.go` passed against PostgreSQL 16. Its subtests cover state/PKCE and replay rejection, concurrent first claim, failed recovery followed by successful retry and session invalidation, and serialized refresh with revoked-provider handling. It requires `MILO_TEST_DATABASE_URL` to point to a disposable PostgreSQL cluster; the provider is a local TLS test server. Configuration/provider unit tests are in `config_test.go` and `provider_test.go`.

The Android fixture journey `fresh operator claims admin and reconnects after signing out` also passed against the real Go API and PostgreSQL 16 with the local SIMKL simulator. It covers first claim, sign-out, and reconnect. These fixture results do not verify against the live SIMKL service. The Android debug APK build passed; broader Flutter platform runners remain unverified. See [`app/README.md`](../../app/README.md) for the fixture command and emulator setup. The API matrix and Android fixture journey are the gates reported here; this section does not claim that every repository-wide lint or test gate passed.

The operator CLI recovery path is separately covered by `TestAdminRecoveryCLIWithLocalTLSProvider` in `api/cmd/recovery_integration_test.go`; it passed against disposable PostgreSQL 16 with a local TLS provider fixture. The test runs the shared CLI approval flow, checks the authorization URL, sends the callback, and verifies admin replacement and session clearing. Run it from `api/` with `MILO_TEST_DATABASE_URL="$DISPOSABLE_PG_URL" go test -tags integration ./cmd -run TestAdminRecoveryCLIWithLocalTLSProvider -count=1`. This also does not exercise live SIMKL.
