# Watched episodes — verified SIMKL episode history writes

> The auth package accepts a member-confirmed Next Up episode, writes it to SIMKL history, and keeps a durable account-and-target operation record so a lost response can be checked before a deliberate retry. It is used by `POST /api/v1/episodes/watched`; it does not maintain a separate episode-progress projection or offer undo.

## 1. Overview

The app's candidate comes from Next Up, which projects the provider's `next_to_watch` marker into conservative coordinates; SIMKL does not supply an immutable episode ID ([`library.go:588-680`](../internal/auth/library.go:588), [`next_up.go:138-160`](../internal/auth/next_up.go:138)). The endpoint accepts that target only while it remains `watching` and `ready`. New submits and retries with stale targets are rejected before SIMKL is called. A saved operation can still be verified after the projection advances, provided its exact operation row exists ([`episode_watched.go:41-81`](../internal/auth/episode_watched.go:41), [`episode_watched_integration_test.go:45-56`](../internal/auth/episode_watched_integration_test.go:45)). TV targets use a positive season and episode number; anime targets use a positive absolute episode number without a season.

Each account and exact episode target has one durable operation row. The row is inserted as `uncertain` before the provider request, and the write result is retained across app or server restarts. A client must request verification for the same target; an ambiguous saved operation is never automatically resent ([`episode_watched.go:128-195`](../internal/auth/episode_watched.go:128), [`00006_episode_writes.sql:8-28`](../internal/adapters/postgres/migrations/00006_episode_writes.sql:8)).

SIMKL's history response acknowledges a write but is not read-back proof. A later verify request reads full watched timestamps and requires an exact provider ID and episode coordinate. Only an explicit `watched_at: null` or empty value allows a user-requested retry; omitted or missing evidence remains uncertain ([`episode_watched.go:265-296`](../internal/auth/episode_watched.go:265), [`episode_watched.go:410-494`](../internal/auth/episode_watched.go:410)).

## 2. Files

| File | Lines | Purpose |
|---|---:|---|
| `api/internal/auth/episode_watched.go` | 523 | Request validation, durable operation state, SIMKL history write and exact episode read-back. |
| `api/internal/auth/library.go` | 67-175 | Forces a full bounded library reconciliation after an accepted or read-back-confirmed episode write. |
| `api/internal/adapters/postgres/migrations/00006_episode_writes.sql` | 36 | Adds projection-dirty metadata and durable episode operations at schema version 6. |
| `api/cmd/api.go` | 40-64 | Registers `POST /api/v1/episodes/watched`. |
| `api/internal/auth/episode_watched_test.go` | 100 | Provider request and exact anime read-back unit coverage. |
| `api/internal/auth/episode_watched_integration_test.go` | 162 | PostgreSQL operation-state, cooldown, stale-target, retry, read-back, and dirty-projection coverage (requires `MILO_TEST_DATABASE_URL`). |

## 3. Key flows

### Submit

1. `WatchEpisode` validates the session, decodes the body, and checks that the target still matches the account's `watching` row and `ready` coordinates.
2. `processEpisodeOperation` inserts a durable `uncertain` row for a new exact target. Its unique target index makes repeated submits resolve to the existing operation.
3. The operation transaction commits before the provider call. The account/session transaction remains held to serialize same-account requests and fence revocation.
4. SIMKL receives `POST /sync/history`. TV sends `shows[].seasons[].episodes[]`; anime sends `anime[].episodes[]`. Exactly one added episode with no `not_found` entries returns `accepted`; `not_found` entries without a partial add return `rejected`; partial, malformed, incomplete, or ambiguous results remain uncertain ([`episode_watched.go:221-263`](../internal/auth/episode_watched.go:221), [`episode_watched.go:359-401`](../internal/auth/episode_watched.go:359)).

The command confirmation route shares this processor. It atomically links the confirmation to a durable operation before provider I/O, then passes `forceWrite=true` only when that claim inserted the operation. This lets the processor submit the newly claimed row; a repeated confirmation passes `false` and verifies the existing operation instead of submitting again ([`commands.go:248-309`](../internal/auth/commands.go:248), [`commands.go:354-365`](../internal/auth/commands.go:354), [`episode_watched.go:128-195`](../internal/auth/episode_watched.go:128)).

```text
App -> POST /api/v1/episodes/watched -> validate session + current target
                                      -> persist uncertain operation
                                      -> POST /sync/history
                                      <- accepted / rejected / temporary / uncertain
```

### Verify and retry

1. `verify` requires a saved operation and reads the account's full `shows` or `anime` list with episode timestamps enabled.
2. Verification matches the SIMKL ID, plus season and episode for TV or absolute episode for anime. A valid non-empty timestamp makes the target `already_watched`; only a present `null` or empty timestamp records `verified_unwatched_at`.
3. Missing rows, missing coordinates, absent timestamp fields, malformed responses, and transport failures do not prove unwatched. They remain uncertain or temporarily unavailable.
4. `retry` sends another history write only when the operation contains explicit unwatched evidence, the exact target is still current and ready, and any `retry_at` delay has elapsed. The server never retries a provider request automatically ([`episode_watched.go:58-81`](../internal/auth/episode_watched.go:58), [`episode_watched.go:149-183`](../internal/auth/episode_watched.go:149)).

```text
App -> verify -> full SIMKL all-items read -> exact episode timestamp
                                        -> watched: already_watched
                                        -> explicitly null/empty: retry available
                                        -> absent/ambiguous: uncertain; no retry
App -> explicit retry only after proof -> POST /sync/history
```

The app keeps the confirmed target visible until the library projection catches up; it does not optimistically advance Next Up. A provider acknowledgment or verified watched timestamp marks the cached library projection dirty. The next explicit refresh ignores the old activity cursor and performs a full bounded reconciliation before clearing that flag ([`library.go:88-92`](../internal/auth/library.go:88), [`library.go:122-130`](../internal/auth/library.go:122), [`episode_watched.go:222-240`](../internal/auth/episode_watched.go:222)).

## 4. Key types

| Type | Fields | Meaning |
|---|---|---|
| `watchedEpisodeRequest` | `Type`, `ID`, `Numbering`, `Season`, `Number`, `Action` | Caller-supplied target and `submit`, `verify`, or `retry` command. IDs must be canonical positive decimal strings; show is `season` numbered and anime is `absolute` numbered ([`episode_watched.go:17-24`](../internal/auth/episode_watched.go:17), [`episode_watched.go:81-97`](../internal/auth/episode_watched.go:81)). |
| `watchedEpisodeResponse` | `State`, `CanVerify`, `CanRetry`, `RetryAt`, `Reason` | Operation outcome and server-computed action availability. `Reason` currently identifies a stale submitted target ([`episode_watched.go:26-32`](../internal/auth/episode_watched.go:26), [`episode_watched.go:207-219`](../internal/auth/episode_watched.go:207)). |
| `episodeOperation` | `id`, `state`, `verifiedUnwatchedAt`, `retryAt` | Persisted operation identity and proof/cooldown fields loaded while the operation row is locked ([`episode_watched.go:34-39`](../internal/auth/episode_watched.go:34)). |
| `watchedEpisodeEvidence` | `Number`, `Watched` | One provider-reported episode coordinate and its optional watched timestamp. A missing field is different from an explicit null timestamp; watched proof also requires a valid RFC3339 timestamp ([`episode_watched.go:475-494`](../internal/auth/episode_watched.go:475)). |

States are `accepted` (SIMKL acknowledged one added episode), `already_watched` (read-back proves a valid watched timestamp), `rejected` (a new submit or retry is stale, or SIMKL lists the target in `not_found`), `temporarily_unavailable` (provider rate-limit or read failure), and `uncertain` (the write result or read-back evidence is inconclusive). `accepted` is not proof of provider convergence ([`episode_watched.go:58-81`](../internal/auth/episode_watched.go:58), [`episode_watched.go:221-296`](../internal/auth/episode_watched.go:221)).

## 5. Function reference

### `api/internal/auth/episode_watched.go`

| Function | Signature | What it does | Errors | Called by |
|---|---|---|---|---|
| `(*Handler).WatchEpisode` | `(w http.ResponseWriter, r *http.Request)` | Validates the signed-in account and target, then processes an operation and returns its state. Existing operations can be verified after the projection advances; stale submits/retries are JSON 200 `rejected` with `stale_target`. | 400 `invalid_episode_target`; 401 from session validation; 404 `operation_not_found` when verify/retry has no saved row; 503 `episode_write_unavailable` for local failures. | `api/cmd/api.go:61` |
| `validWatchedEpisodeRequest` | `(req watchedEpisodeRequest) bool` | Accepts only canonical positive IDs and coordinates with matching show/anime numbering. | Returns false for invalid request shapes. | `WatchEpisode` |
| `sameSeason` | `(stored sql.NullInt64, requested *int) bool` | Compares stored and requested season, including the seasonless anime case. | No error. | `WatchEpisode` |
| `(*Handler).processEpisodeOperation` | `(ctx context.Context, userID, itemID int64, req watchedEpisodeRequest, access string, forceWrite bool) (watchedEpisodeResponse, int, error)` | Creates or locks the durable operation, commits intent before network I/O, then writes or verifies according to action. `forceWrite` is true only when command confirmation has just claimed and created the operation row; an existing linked operation is verified. | Database errors propagate to the handler and become generic 503 `episode_write_unavailable`; missing operation is typed 404 `operation_not_found`; provider failures become operation states with HTTP 200. | `WatchEpisode` (false), `commands.go` confirmation (true only for a newly inserted operation) |
| `episodeResponse` | `(op episodeOperation, now time.Time) watchedEpisodeResponse` | Derives verify/retry availability and exposes a UTC retry deadline. | No error. | `processEpisodeOperation` |
| `episodeRetryAt` | `(err error, now time.Time) *time.Time` | Converts retryable provider HTTP errors and `Retry-After` into a persisted UTC deadline. | Returns nil when the provider error is not retryable. | `processEpisodeOperation` |
| `(*Handler).updateEpisodeOperation` | `(ctx context.Context, id uuid.UUID, state string, verified, retry *time.Time, dirty bool) error` | Updates operation state and optionally marks the account's cached library projection dirty in the same transaction. | SQL errors propagate. | `processEpisodeOperation` |
| `(*Handler).loadEpisodeOperation` | `(ctx context.Context, id uuid.UUID) (episodeOperation, error)` | Reads the durable operation result after an external request. | SQL errors propagate. | `processEpisodeOperation` |
| `isProviderRateLimit` | `(err error) bool` | Recognizes SIMKL HTTP 429 or HTTP 400 carrying `rate_limit`. | No error. | `processEpisodeOperation` |
| `(*provider).writeWatchedEpisode` | `(ctx context.Context, bearer string, req watchedEpisodeRequest) (bool, bool, error)` | Posts one exact TV or anime episode to `/sync/history`, classifying added-count and `not_found` results. | Propagates provider/transport errors and malformed `not_found`. | `processEpisodeOperation` |
| `(*provider).verifyWatchedEpisode` | `(ctx context.Context, bearer string, req watchedEpisodeRequest) (bool, bool, error)` | Fetches full `all-items` history and reports watched only for exact target evidence, unwatched only for explicit null/empty timestamp. | Propagates provider, transport, and JSON errors. Missing evidence returns neither result. | `processEpisodeOperation` |
| `(watchedEpisodeEvidence).isWatched` | `() bool` | Returns true only for a non-empty RFC3339 timestamp string. | Missing, null, empty, invalid JSON, or invalid timestamp yields false. | `verifyWatchedEpisode` |
| `(watchedEpisodeEvidence).isExplicitlyUnwatched` | `() bool` | Recognizes a present `null` or empty timestamp. | Missing field yields false. | `verifyWatchedEpisode` |

## 6. Dependencies

- The existing session/account lock and provider credential validation in [`library.md`](./library.md) and [`auth.md`](./auth.md).
- PostgreSQL `simkl_episode_operations` and `simkl_library_sync.projection_dirty`, added by migration 00006 ([`00006_episode_writes.sql:6-28`](../internal/adapters/postgres/migrations/00006_episode_writes.sql:6)).
- SIMKL `POST /sync/history` and `GET /sync/all-items/{shows,anime}`. The provider's shared JSON helper supplies the API key, bearer token, timeout, body limit, and typed HTTP errors ([`provider.go:121-160`](../internal/auth/provider.go:121), [`provider.go:224-232`](../internal/auth/provider.go:224)).
- No SQLC query, job queue, background retry, or local undo/history-removal call is used.

## 7. Gotchas & design decisions

- **An operation is keyed by account and exact target, not by a client-generated request ID.** This coalesces repeats across app restarts and separates accounts. A unique expression index treats seasonless targets as season zero ([`00006_episode_writes.sql:27-28`](../internal/adapters/postgres/migrations/00006_episode_writes.sql:27)).
- **Persist intent before network I/O.** The row starts `uncertain`, so process loss after the write cannot be mistaken for proof that no write occurred. Verification is required before a resend. The command-confirm path also claims its confirmation and creates/links the durable row before entering this processor; `forceWrite` permits that first write without creating a duplicate operation ([`episode_watched.go:128-195`](../internal/auth/episode_watched.go:128), [`commands.go:248-309`](../internal/auth/commands.go:248), [`commands.go:354-365`](../internal/auth/commands.go:354)).
- **No automatic retry.** Retryable provider HTTP errors use `Retry-After` when usable and otherwise set a 20-second fallback deadline. Write-side 5xx remains `uncertain` with that deadline. Verify failures are `temporarily_unavailable`; retryable provider HTTP failures use the same provider deadline, while other verification failures also use a 20-second fallback. The client must verify and then explicitly retry after exact negative proof and any cooldown ([`episode_watched.go:228-245`](../internal/auth/episode_watched.go:228), [`episode_watched.go:192-208`](../internal/auth/episode_watched.go:192), [`episode_watched.go:306-317`](../internal/auth/episode_watched.go:306), [`library.go:407-432`](../internal/auth/library.go:407)).
- **Quota handling is intentionally local and bounded.** Milo does not maintain daily SIMKL quota counters or infer the user's tier. It uses provider `Retry-After` data when available, applies a 20-second fallback for watched-episode operations, and never schedules background retries. Published account quotas and shared POST caps are summarized in [`../../docs/SIMKL_CONTRACT.md`](../../docs/SIMKL_CONTRACT.md) ([`episode_watched.go:306-317`](../internal/auth/episode_watched.go:306)).
- **The cache can lag after a successful write.** SIMKL history changes may not advance the saved activity snapshot. Accepted or read-back-confirmed writes mark the projection dirty, and explicit refresh then pulls a full bounded snapshot. Until refresh completes, Next Up can still show the old target ([`library.go:88-92`](../internal/auth/library.go:88), [`library.go:122-130`](../internal/auth/library.go:122)).
- **No undo or rewatch is implemented.** The provider request omits `allow_rewatch`; this endpoint writes only a positive watched event, and has no remove-history call. Do not use an operation retry to implement rewatches ([`episode_watched.go:359-367`](../internal/auth/episode_watched.go:359)).
- **Anime read-back is a native absolute-number lookup.** SIMKL all-items rows may identify the item under either the canonical `show` wrapper or the native `anime` wrapper; if both wrappers contain different nonzero SIMKL IDs, verification fails closed. Episode evidence may be a flat `episodes[]` list or one native pseudo-season numbered `1`; multiple/mapped seasons are ambiguous and do not prove state. A matching ID and absolute episode with a non-empty timestamp proves watched, while explicit `null` or empty timestamp can prove unwatched. Missing episode evidence or an omitted `watched_at` is unknown ([`episode_watched.go:410-506`](../internal/auth/episode_watched.go:410)).

## 8. Tests

The loopback SIMKL fixture models nested TV and flat anime history writes, persists per-account `watched_at` evidence, clears an exact next-watch marker, and can simulate pre-write rejection/failure, applied writes with lost responses, delay, and read-back failure ([`test/fixtures/simkl/README.md:118-126`](../../test/fixtures/simkl/README.md:118)). The Flutter widget and Android journey exercise confirmation, verification after a lost response, projection advancement, anime absolute numbering, and account isolation ([`widget_test.dart:920-1017`](../../app/test/widget_test.dart:920), [`simkl_sign_in_test.dart:250-430`](../../app/integration_test/simkl_sign_in_test.dart:250)).

Unit coverage exercises complete/ambiguous provider write results, the official history `not_found` shape without an anime bucket, both anime identity wrappers, native pseudo-season evidence, conflicting IDs, and ambiguous mapped seasons; the PostgreSQL integration test covers an ambiguous write, provider cooldown, explicit negative proof, verification after the projection advances, stale-retry rejection, explicit retry with fresh provider proof, watched read-back, and dirty-projection persistence ([`episode_watched_test.go:13-95`](../internal/auth/episode_watched_test.go:13), [`episode_watched_integration_test.go:15-75`](../internal/auth/episode_watched_integration_test.go:15)). Integration coverage requires `MILO_TEST_DATABASE_URL`; standard API gates are `task sqlc:generate`, `task test`, and `task lint` from `api/` ([README.md](./README.md)).
