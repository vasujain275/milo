# Plumbing — shared infrastructure packages (crypto, env, logging, stream, utils)

> Five small cross-cutting packages under `internal/` that the feature modules depend on:
> `crypto` (AES-256-GCM encryption of provider OAuth tokens), `env` (typed env-var access),
> `logging` (zap wrapper used by nearly every service), `stream` (async job interface — currently a
> no-op placeholder), and `utils` (JSON request decoding + the standard `{success, data, error}`
> HTTP response envelope used by every handler).
> Status note: `utils` and `logging` are load-bearing and used everywhere; `crypto` is used only by
> the providers module; `env` is used only by `cmd/main.go`; **`stream` is effectively dead — a
> vestigial interface whose only implementation logs jobs and drops them** (see §3.3 and §7).

## 1. Overview

These five packages are the "plumbing" layer of the API: generic infrastructure with no domain
knowledge that the feature modules (`auth`, `providers`, `watchhistory`, `chat`, `discover`, …)
and the entrypoint `cmd/main.go` are built on top of. They exist to avoid repeating the same
boilerplate in every module: loading config from the environment, constructing a logger, decoding
and encoding JSON, writing HTTP responses, and (in the case of `stream`) providing a seam for
future async processing.

Three of the five are small, boring, and healthy. `utils` defines the API's wire contract — every
HTTP handler writes its responses through `utils.WriteJSON`/`WriteError`/`WriteSuccess`, so the
`{success, data, error}` envelope is uniform across the whole API. `logging` wraps
`zap.SugaredLogger` so all services share one logger type and a consistent production/dev
configuration. `crypto` implements AES-256-GCM encryption for provider OAuth tokens, which is the
"encrypted at rest" story described in [AUTH.md](../../docs/AUTH.md:114).

`env` and `stream` are the interesting ones for a reader. `env` has five helpers but only two
(`GetString`, `GetBool`) have any callers — and all of them are in `cmd/main.go`. `stream` is a
three-file package defining an async job type system (`Producer` interface, job-type constants,
`Job`/`JobResult` structs) whose only implementation is `noopProducer`, which logs each job with
`WarnContext` and returns `nil` — i.e. jobs are silently dropped. It is wired in
`cmd/main.go:181` with the comment "NoOp for now - real Redis Streams implementation is POST-MVP".
The one real caller of the interface is `watchhistory.Service.ImportFromProvider`
([watchhistory/service.go:317](../../internal/watchhistory/service.go:317)), which means that
endpoint returns `202 Accepted` with an `ImportResult` whose counts are never populated — the
import never actually runs today (see §3.3).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/crypto/encryptor.go` | 89 | AES-256-GCM `TokenEncryptor`: encrypt/decrypt provider tokens with SHA-256-derived key |
| `internal/env/env.go` | 53 | Typed env-var getters with defaults (`GetString/GetInt/GetBool/GetDuration`) + `MustGetString` (panics) |
| `internal/logging/logging.go` | 69 | zap wrapper: `Logger` (embeds `*zap.SugaredLogger`), `New(env)`, `With`, leveled log methods, `Fatal` |
| `internal/stream/types.go` | 24 | Async job vocabulary: 5 `JobType*` constants, `Job`, `JobResult` |
| `internal/stream/producer.go` | 8 | `Producer` interface: `Enqueue(ctx, Job) error` |
| `internal/stream/noop.go` | 24 | `noopProducer` — logs job intent via `slog.WarnContext` and drops the job; `NewNoopProducer()` |
| `internal/utils/json.go` | 48 | `MaxBodySize` (1 MB), `DecodeJSON` (size-limited, strict request decoding), `DecodeJSONStrict`, `EncodeJSON(Pretty)` |
| `internal/utils/response.go` | 53 | `Response`/`ErrorResponse` envelopes and `WriteJSON`/`WriteError`/`WriteSuccess`/`WriteErrorWithCode` writers |

## 3. Key flows

### 3.1 Provider token encryption at rest (crypto + providers)

The only production consumer of `crypto` is the providers module; `cmd/main.go:155` constructs
the encryptor from `TOKEN_ENCRYPT_KEY` and injects it into `providers.NewService`
([cmd/main.go:177](../../internal/../cmd/main.go:177), [providers/service.go:32](../../internal/providers/service.go:32)).

```
OAuth callback (providers/handler.go:60-100)
  → service.Connect: fetch profile, then Encrypt(access token)      [service.go:167]
  → Encrypt also called on refresh token when present               [service.go:174]
  → UpsertProviderToken stores base64(nonce‖ct‖tag) + separate nonce [service.go:189]
  → later: GetValidToken → Decrypt(access_token_encrypted)          [service.go:229]
  → expired? → Decrypt(refresh_token_encrypted) → refresh → re-Encrypt [service.go:291, 307]
```

Failure paths: `Encrypt` errors only on nonce generation failure; `Decrypt` returns
`ErrDecryptionFailed` (not a wrapped error) on tampered or truncated data — the providers service
wraps it in its own `ErrTokenDecrypt` ([providers/service.go:231](../../internal/providers/service.go:231)).

### 3.2 HTTP request → response (utils)

Every request handler follows the same pattern:

```
HTTP request
  → DecodeJSON(r, &body)  — 1 MB cap via MaxBytesReader, unknown fields rejected,
                            trailing data rejected                       [json.go:14-29]
  → on error: WriteError(w, 400, "Invalid request body")                 [e.g. auth/handler.go:36-37]
  → on success: WriteSuccess(w, 200/201, payload)                        [e.g. auth/handler.go:78]
  → errors mid-flow: WriteError(w, <status>, <message>)                  [e.g. providers/handler.go:42]
```

The envelope is `{"success": bool, "data": …, "error": …}` for `Response` and
`{"success": false, "error": …, "code": …, "details": …}` for `ErrorResponse`. Several handlers
(e.g. `onboarding`) bypass the helpers and build `utils.Response` literals inline, but still use
`utils.WriteJSON` — see [onboarding/handler.go:41](../../internal/onboarding/handler.go:41).

### 3.3 Async job enqueue (stream) — the dead flow

```
POST /api/v1/watch/import  (watchhistory/handler.go:183-201)
  → service.ImportFromProvider: verifies provider linked, then
    s.stream.Enqueue(ctx, Job{Type: JobTypeProviderImport, Data: {user_id, provider}})
                                                                    [service.go:317-322]
  → noopProducer.Enqueue: slog.WarnContext("...job not enqueued (dropped)") → returns nil
                                                                    [noop.go:18-22]
  → handler returns 202 + ImportResult{Provider: …}  ("Actual counts populated via
    webhook/polling" — service.go:330-333)
```

Since the only registered producer is the noop one ([cmd/main.go:181](../../cmd/main.go:181)),
`Enqueue` always succeeds and the job is **dropped**. The endpoint therefore reports success but
no import is ever performed. When a real producer (Redis Streams) lands, the same call path
starts working without changes to `watchhistory` — that is the entire point of the seam.

(Do not confuse this with `stream.Stream()` / `stream.Err()` in `agent/runtime.go:359,384` —
that is a local variable holding an SSE response stream in the chat module, unrelated to this
package.)

## 4. Key types

### 4.1 crypto

**`TokenEncryptor`** ([encryptor.go:17-19](../../internal/crypto/encryptor.go:17)) — holds one
field, `aead cipher.AEAD` (an AES-256-GCM instance). Created once at startup
([cmd/main.go:155](../../cmd/main.go:155)), stored on the providers service
([providers/service.go:24](../../internal/providers/service.go:24)). Key derivation: SHA-256 of
the secret ([encryptor.go:28](../../internal/crypto/encryptor.go:28)), so any non-empty secret
works at the crypto layer; `cmd/main.go:151-153` additionally requires ≥ 32 characters at boot.

**`ErrDecryptionFailed`** ([encryptor.go:14](../../internal/crypto/encryptor.go:14)) — package
sentinel returned for any authentication failure or truncated input; callers distinguish it from
other errors via `errors.Is` (the providers service wraps it: [providers/service.go:231](../../internal/providers/service.go:231)).

### 4.2 logging

**`Logger`** ([logging.go:11-13](../../internal/logging/logging.go:11)) — struct embedding
`*zap.SugaredLogger`; all zap methods are promoted, plus the redefined `With`/`Fatal` and the
convenience `Error/Warn/Info/Debug` wrappers. Carried as a field on nearly every service:
`cmd/api.go:28`, `tmdb/client.go:28`, `anilist/client.go:28`, `metadata/service.go:28`,
`onboarding/service.go:32`, `discover/service.go:133`, `chat/service.go:55`,
`agent/runtime.go:181`, `providercache/service.go:79`.

### 4.3 stream

**`Producer`** ([producer.go:6-7](../../internal/stream/producer.go:6)) — one-method interface
(`Enqueue(ctx context.Context, job Job) error`). Implemented only by `noopProducer`
([noop.go:9-11](../../internal/stream/noop.go:9)). Consumed as a dependency by
`watchhistory.NewService` ([service.go:59,63](../../internal/watchhistory/service.go:59)).

**`Job`** ([types.go:13-16](../../internal/stream/types.go:13)) — `Type string` + `Data
map[string]any`. Only the `JobTypeProviderImport` type is ever constructed
([watchhistory/service.go:318](../../internal/watchhistory/service.go:318)).

**`JobResult`** ([types.go:19-24](../../internal/stream/types.go:19)) — `JobID`, `Success`,
`Error`, `Data`. **Zero usages anywhere in the tree.**

**Job type constants** ([types.go:4-10](../../internal/stream/types.go:4)) — five constants
(`chat.respond`, `memory.extract`, `embedding.generate`, `provider.import`, `watch.log`); four
of the five have no callers.

### 4.4 utils

**`Response`** ([response.go:9-13](../../internal/utils/response.go:9)) — the standard success
envelope: `Success bool`, `Data interface{}` (`omitempty`), `Error string` (`omitempty`).

**`ErrorResponse`** ([response.go:16-21](../../internal/utils/response.go:16)) — detailed error
envelope adding `Code` and `Details`. Only used by `WriteErrorWithCode` — which itself has no
callers.

**`MaxBodySize`** ([json.go:11](../../internal/utils/json.go:11)) — `1 << 20` (1 MB); used only
inside `DecodeJSON`; no external references.

## 5. Function reference

### 5.1 crypto (internal/crypto/encryptor.go)

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewTokenEncryptor` | `(secret string) (*TokenEncryptor, error)` | Derives 32-byte key via SHA-256 of `secret`, builds AES-GCM AEAD ([encryptor.go:22-41](../../internal/crypto/encryptor.go:22)) | `secret`: any non-empty string | `"encryption secret is required"` if empty; `"create cipher: %w"` / `"create GCM: %w"` (unreachable in practice — AES-256 always valid) | `cmd/main.go:155` |
| `Encrypt` | `(plaintext string) (ciphertext string, nonce string, err error)` | Generates random 12-byte nonce, seals, stores `base64(nonce‖ct‖tag)` and separately `base64(nonce)` ([encryptor.go:44-62](../../internal/crypto/encryptor.go:44)) | Empty `plaintext` → `("", "", nil)` (silent no-op) | `"generate nonce: %w"` if `rand.Reader` fails | `providers/service.go:167,174,307,314` |
| `Decrypt` | `(encoded string) (string, error)` | Base64-decodes, splits embedded nonce, opens GCM ([encryptor.go:65-87](../../internal/crypto/encryptor.go:65)) | Empty `encoded` → `("", nil)` | `"decode base64: %w"` on bad base64; `ErrDecryptionFailed` if input < nonce size or GCM auth fails | `providers/service.go:229,259,291` |

### 5.2 env (internal/env/env.go)

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `GetString` | `(key, defaultValue string) string` | Returns `os.Getenv(key)` or default if unset/empty ([env.go:10-15](../../internal/env/env.go:10)) | — | none (no error) | `cmd/main.go:86,91,111,128,139,151,163-171,190,342,349,369,393,457` |
| `GetInt` | `(key string, defaultValue int) int` | Parses int; falls back to default on unset/empty/parse error ([env.go:18-25](../../internal/env/env.go:18)) | — | parse errors silently swallowed | **none** |
| `GetBool` | `(key string, defaultValue bool) bool` | Parses bool via `strconv.ParseBool`; default on failure ([env.go:28-35](../../internal/env/env.go:28)) | — | parse errors silently swallowed | `cmd/main.go:95` (`AUTO_MIGRATE`) |
| `GetDuration` | `(key string, defaultValue time.Duration) time.Duration` | Parses duration via `time.ParseDuration`; default on failure ([env.go:38-45](../../internal/env/env.go:38)) | — | parse errors silently swallowed | **none** |
| `MustGetString` | `(key string) string` | Returns value or panics `"required environment variable not set: <key>"` ([env.go:48-53](../../internal/env/env.go:48)) | — | **panics** if unset/empty | **none** |

### 5.3 logging (internal/logging/logging.go)

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `New` | `(env string) *Logger` | Builds a zap config: production → `zap.NewProductionConfig` with `timestamp` key + ISO8601 time; otherwise development config with capitalized colored levels. Output to stdout, errors to stderr. Falls back to `zap.NewExample()` if `config.Build()` fails ([logging.go:16-38](../../internal/logging/logging.go:16)) | `env`: any string; only `"production"` selects the prod config | never returns error — fallback logger | `cmd/main.go:86`; `logging.New("development")` in many test files, e.g. `tmdb/cached_client_test.go:65`, `onboarding/service_test.go:271` |
| `With` | `(args ...interface{}) *Logger` | Returns a new `*Logger` with extra structured fields ([logging.go:41-44](../../internal/logging/logging.go:41)) | — | — | **no callers found in the tree** (zap's `SugaredLogger.With` is used, but not this wrapper) |
| `Fatal` | `(msg string, keysAndValues ...interface{})` | Logs at fatal level then `os.Exit(1)` ([logging.go:46-49](../../internal/logging/logging.go:46)) | — | **exits the process** | `cmd/main.go:93-443` (config validation + startup failures, e.g. `cmd/main.go:141,153,407`) |
| `Error` | `(msg string, keysAndValues ...interface{})` | `Errorw` wrapper ([logging.go:52-54](../../internal/logging/logging.go:52)) | — | — | e.g. `onboarding/handler.go:60,84,132`; `anilist/client.go:136` |
| `Warn` | `(msg string, keysAndValues ...interface{})` | `Warnw` wrapper ([logging.go:57-59](../../internal/logging/logging.go:57)) | — | — | e.g. `tmdb/cached_client.go:264,270`; `anilist/client.go:97,110,128` |
| `Info` | `(msg string, keysAndValues ...interface{})` | `Infow` wrapper ([logging.go:62-64](../../internal/logging/logging.go:62)) | — | — | e.g. `metadata/refresher.go:39,50,53`; `tmdb/cached_client.go:257` |
| `Debug` | `(msg string, keysAndValues ...interface{})` | `Debugw` wrapper ([logging.go:67-69](../../internal/logging/logging.go:67)) | — | — | e.g. `metadata/service.go:67,75,82` |

### 5.4 stream (internal/stream/)

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewNoopProducer` | `() Producer` | Returns a `*noopProducer` ([noop.go:12-15](../../internal/stream/noop.go:12)) | — | — | `cmd/main.go:181` |
| `(*noopProducer) Enqueue` | `(ctx context.Context, job Job) error` | Logs `"NoopProducer: job not enqueued (dropped)"` with `slog.WarnContext` including type + data, returns nil ([noop.go:18-22](../../internal/stream/noop.go:18)) | — | never errors (always nil) | `watchhistory/service.go:317` (via interface) |

### 5.5 utils (internal/utils/)

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `DecodeJSON` | `(r *http.Request, dst interface{}) error` | Wraps `r.Body` in `http.MaxBytesReader(nil, …, 1MB)`, decodes with `DisallowUnknownFields`, rejects trailing data via `decoder.More()` ([json.go:14-29](../../internal/utils/json.go:14)) | `dst`: pointer to target struct | `"invalid JSON: %w"` (includes size-limit errors); `"body must contain only a single JSON object"` | `auth/handler.go:36,84`; `providers/handler.go:68`; `entities/handler.go:96`; `watchhistory/handler.go:36,139`; `discover/handler.go:59`; `onboarding/handler.go:110,159,246`; `chat/handler.go:158` |
| `DecodeJSONStrict` | `(body io.Reader, dst interface{}) error` | Same strict decode (unknown fields rejected) but no size limit, takes any reader ([json.go:34-38](../../internal/utils/json.go:34)) | — | raw decode error | **none** |
| `EncodeJSON` | `(data interface{}) ([]byte, error)` | `json.Marshal` ([json.go:41-43](../../internal/utils/json.go:41)) | — | marshal error | **none** |
| `EncodeJSONPretty` | `(data interface{}) ([]byte, error)` | `json.MarshalIndent(data, "", "  ")` ([json.go:46-48](../../internal/utils/json.go:46)) | — | marshal error | **none** |
| `WriteJSON` | `(w http.ResponseWriter, status int, data interface{})` | Sets `Content-Type: application/json`, writes status, encodes body ([response.go:24-28](../../internal/utils/response.go:24)) | — | encode error ignored | `cmd/api.go:233,248,255`; `providers/handler.go:50,100,123,152,187,222`; `onboarding/handler.go:29-263` (many) |
| `WriteError` | `(w http.ResponseWriter, status int, message string)` | `WriteJSON` with `Response{Success:false, Error:message}` ([response.go:31-36](../../internal/utils/response.go:31)) | — | — | every handler: `auth/handler.go:37,68,…`; `providers/handler.go:32-217`; `entities/handler.go:28-162`; `watchhistory/handler.go:31-219`; `discover/handler.go:21-70`; `chat/handler.go:27-153`; `watchlist/handler.go:28-67`; `profile/handler.go:23-141` |
| `WriteSuccess` | `(w http.ResponseWriter, status int, data interface{})` | `WriteJSON` with `Response{Success:true, Data:data}` ([response.go:39-44](../../internal/utils/response.go:39)) | — | — | `auth/handler.go:78,108,131,148,172,201`; `entities/handler.go:39,57,90,110,138`; `watchhistory/handler.go:47,92,118,150,176,201`; `discover/handler.go:31,46,75`; `chat/handler.go:46,66,123,138,153`; `watchlist/handler.go:38,63` |
| `WriteErrorWithCode` | `(w http.ResponseWriter, status int, code, message string)` | `WriteJSON` with `ErrorResponse` including `Code` ([response.go:47-52](../../internal/utils/response.go:47)) | — | — | **none** |

## 6. Dependencies

- **Internal**: `crypto` ← `providers` (service field + constructor, [providers/service.go:24,32](../../internal/providers/service.go:24)) and `cmd/main.go:155`. `logging` ← `cmd/`, and the `tmdb`, `anilist`, `metadata`, `onboarding`, `discover`, `chat`, `agent`, `providercache` modules. `stream` ← `cmd/main.go:181` and `watchhistory` ([service.go:59,63,317](../../internal/watchhistory/service.go:59)). `utils` ← every HTTP-handler module (`auth`, `providers`, `entities`, `watchhistory`, `onboarding`, `profile`, `discover`, `chat`, `watchlist`) and `cmd/api.go`.
- **External**:
  - `crypto`: stdlib only (`crypto/aes`, `crypto/cipher`, `crypto/rand`, `crypto/sha256`, `encoding/base64`).
  - `env`: stdlib only (`os`, `strconv`, `time`).
  - `logging`: `go.uber.org/zap` v1.27.0 + `zapcore` ([go.mod:18](../../go.mod:18)). Test-only: `go.uber.org/zap/zaptest/observer` (`chat/service_test.go:1180`, `agent/runtime_test.go:22`).
  - `stream`: stdlib `log/slog` (noop.go:3) + `context`.
  - `utils`: stdlib only (`encoding/json`, `net/http`, `io`, `fmt`).
- **DB tables / queries**: `crypto`'s output is persisted via `UpsertProviderToken` (columns `access_token_encrypted`, `refresh_token_encrypted`, `token_nonce` — see [SCHEMA.md:155](../../docs/SCHEMA.md:155)); `stream`'s `JobTypeProviderImport` is enqueued inside `watchhistory.ImportFromProvider` which reads `GetProviderToken` first ([service.go:304-313](../../internal/watchhistory/service.go:304)).
- **Redis keys / external APIs**: none of these packages touch Redis or external services directly.

## 7. Gotchas & design decisions

1. **`stream` is a placeholder, and one endpoint currently lies because of it.** The only
   producer is `noopProducer`; `Enqueue` always returns nil after logging a warning
   ([noop.go:18-22](../../internal/stream/noop.go:18)). `POST /api/v1/watch/import` therefore
   returns `202` with an empty `ImportResult` whose comment admits "Actual counts populated via
   webhook/polling" ([watchhistory/service.go:330-333](../../internal/watchhistory/service.go:330)) —
   but nothing ever populates them. Top-level docs already acknowledge this
   ("real Redis Streams workers — Not live yet", [API_IMPLEMENTATION.md:195](../../docs/API_IMPLEMENTATION.md:195)), so the doc and code agree; the package is kept as the seam for the POST-MVP worker. `JobResult` and four of five job-type constants are dead weight until then.
2. **The nonce is stored twice.** `Encrypt` prepends the nonce to the ciphertext
   ([encryptor.go:54-59](../../internal/crypto/encryptor.go:54)) *and* returns it separately,
   which the providers service persists as `token_nonce`
   ([providers/service.go:189,327](../../internal/providers/service.go:189)) even though
   `Decrypt` never reads that column — it re-extracts the nonce from the stored blob
   ([encryptor.go:80-81](../../internal/crypto/encryptor.go:80)). Redundant column; possibly
   intended for future nonce-replay checks, but today it is write-only.
3. **`logging.Fatal`'s `os.Exit(1)` is redundant.** zap's `Fatal` "then calls os.Exit(1), even if
   logging at FatalLevel is suppressed" (zap v1.27.0 `logger.go:292`), so the explicit call at
   [logging.go:48](../../internal/logging/logging.go:48) only matters if an `OnFatal` hook were
   ever configured differently. Harmless, but the wrapper exists mainly to give the codebase a
   single `Fatal` API on the sugared logger.
4. **`New` treats anything that isn't `"production"` as development** ([logging.go:21-24](../../internal/logging/logging.go:21)),
   so `logging.New("test")` in tests gets colored console output — fine in CI logs, but worth
   knowing when grepping test output. Production config gets `timestamp` + ISO8601 encoding; the
   development config keeps zap's defaults with `CapitalColorLevelEncoder`.
5. **`DecodeJSON`'s size limit has a quirk**: it passes `nil` as the `ResponseWriter` to
   `http.MaxBytesReader` ([json.go:16](../../internal/utils/json.go:16)), so the connection is not
   closed on oversized bodies and handlers can't detect `*http.MaxBytesError` — any body over
   1 MB simply surfaces as `"invalid JSON: …"` and the handler replies `400`. Also note it
   permanently replaces `r.Body` with the limited reader (fine, since decoding happens once).
   The trailing-data check `decoder.More()` ([json.go:26-27](../../internal/utils/json.go:26))
   rejects e.g. two concatenated JSON objects.
6. **Silent defaults in `env`.** `GetInt`/`GetBool`/`GetDuration` fall back to the default on
   *any* parse error with no log ([env.go:24,34,44](../../internal/env/env.go:24)), so a
   typo like `AUTO_MIGRATE=treu` silently disables auto-migration. Boot-time validation of the
   critical strings is done manually in `cmd/main.go` (empty/length checks at
   [cmd/main.go:140-141,152-153](../../cmd/main.go:140)), not by `MustGetString` — which has no callers.
7. **Two response envelopes coexist.** `WriteError`/`WriteSuccess` emit `Response`
   (`success/data/error`), while `WriteErrorWithCode` emits `ErrorResponse` (`error/code/details`)
   — but nothing calls the latter, so the `code`/`details` fields never appear in real API
   responses. The `Response.Success` field is also redundant on error paths (always `false`) and
   partially redundant on success paths (many handlers pass `Success: true` explicitly when
   calling `WriteJSON` directly, e.g. [profile/handler.go:32](../../internal/profile/handler.go:32)).
8. **The crypto secret length policy lives in two places.** `NewTokenEncryptor` only requires a
   non-empty secret ([encryptor.go:24-25](../../internal/crypto/encryptor.go:24)); the ≥32-char
   policy is enforced at boot in `cmd/main.go:151-153` with `logger.Fatal`. Because the key is
   SHA-256-derived, any length is cryptographically fine — the length check is policy, not a
   technical requirement.

## 8. Tests

- **crypto, env, stream, utils/json.go, utils/response.go**: **no test files exist** in these
  packages (`internal/crypto/`, `internal/env/`, `internal/stream/`, `internal/utils/` contain
  only the source files listed in §2). The AES-GCM behavior is exercised indirectly through
  `internal/providers` tests if any.
- **logging**: no unit test file either; the logger is constructed in tests across the tree
  (`logging.New("development")` in `tmdb/cached_client_test.go:65`, `anilist/client_test.go:35`,
  `onboarding/service_test.go:271`, `discover/source_refresher_test.go:30`), and two tests
  substitute a zaptest observer logger for assertion on log output:
  `chat/service_test.go:1180-1182` and `agent/runtime_test.go:22-24`
  (`&logging.Logger{SugaredLogger: zap.New(core).Sugar()}`).
- `cmd/api_test.go:15` builds the API with a zero-value `&logging.Logger{}` — valid because the
  embedded `*zap.SugaredLogger` is nil; any log call on it would panic, so those tests must not
  trigger logging.
- How to run: `cd api && go test ./...` (the packages themselves contribute no tests).

## Related docs

- [api/docs/README.md](./README.md) — module index (module docs are wave 1 of 6, still being generated)
- [docs/AUTH.md](../../docs/AUTH.md) — provider token encryption at rest (§"Provider tokens are stored encrypted in `provider_tokens`", AUTH.md:98)
- [docs/API_IMPLEMENTATION.md](../../docs/API_IMPLEMENTATION.md) — API overview; confirms Redis Streams workers are not live (line 195)
- [docs/SCHEMA.md](../../docs/SCHEMA.md) — `provider_tokens` encrypted columns (line 155)
- Cross-cutting consumers: `auth`, `providers`, `watchhistory`, `entities`, `chat`, `discover`, `profile`, `onboarding`, `watchlist` modules (their docs will link back here)
