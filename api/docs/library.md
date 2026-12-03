# SIMKL library sync — account-scoped library snapshots

> The auth package reads each signed-in SIMKL account's cached library and imports provider changes on explicit refresh. It also stores conservative next-episode candidates from SIMKL and serves a cache-only Next Up projection. This keeps provider credentials and sync state on the server while the app gets a scoped snapshot and freshness metadata. All routes are registered by the active API.

## 1. Overview

`GET /api/v1/library` reads the caller's cached projection. `POST /api/v1/library/refresh` checks SIMKL activities, fetches the changed movie, show, and anime records, reconciles removals when the corresponding removal activity advances, and commits projection and cursor changes together ([`api.go:58-60`](../cmd/api.go:58), [`library.go:32-159`](../internal/auth/library.go:32)). For shows and anime it requests `next_watch_info=yes`; the provider response includes `next_to_watch_info`, used to verify or enrich a candidate ([`library.go:298-312`](../internal/auth/library.go:298), [`library.go:588-680`](../internal/auth/library.go:588)). `GET /api/v1/next-up` reads only that cached projection and sync metadata ([`api.go:60`](../cmd/api.go:60), [`next_up.go:33-169`](../internal/auth/next_up.go:33)). Refresh is foreground-only and is initiated by an explicit app action.

Every query and mutation uses the SIMKL account ID validated from the Milo session. The session and owning account rows remain locked through each request's database work. Refresh also locks its per-account sync row, so concurrent refreshes for one account serialize and membership revocation cannot commit during a refresh ([`library.go:161-223`](../internal/auth/library.go:161), [`library.go:60-67`](../internal/auth/library.go:60)).

## 2. Files

| File | Lines | Purpose |
|---|---:|---|
| `api/cmd/api.go` | 58-59 | Registers cached-read and refresh routes. |
| `api/internal/auth/library.go` | 16-724 | Session-scoped handlers, cursor processing, bounded provider reads, persistence, snapshot response, and next-watch decoding. |
| `api/internal/auth/provider.go` | 121-160, 224-232 | Authenticated SIMKL JSON GET, timeout, 32 MiB response-body limit, and preserved response headers. |
| `api/internal/adapters/postgres/migrations/00004_simkl_library.sql` | 1-34 | Adds schema version 4, per-account cursor metadata, and the library projection. |
| `api/internal/adapters/postgres/migrations/00005_simkl_next_watch.sql` | 1-28 | Adds last-watched and next-watch projection fields at schema version 5 and resets cursors for a full refresh. |
| `api/internal/adapters/postgres/migrations/00006_episode_writes.sql` | 1-28 | Adds the projection-dirty marker used to keep cached library state conservative around episode writes. |
| `api/internal/adapters/postgres/schema_prepare.go` | 151, 287-346, 596-830, 986-1122 | Allows schema versions through 11 and validates library, episode, command, watchlist, and conversation-proposal schemas. |
| `api/internal/auth/next_up.go` | 1-169 | Validates a selected series and returns a cache-only ranked Next Up response. |
| `api/internal/auth/library_integration_test.go` | 21-522 | PostgreSQL-backed account isolation, refresh, failure, rate-limit, max-items fallback, and modeled tier-quota boundary tests using a local HTTPS provider. |
| `api/internal/auth/library_boundaries_integration_test.go` | 18-363 | PostgreSQL tests for removal/re-add reconciliation and duplicate provider ordering with local fixtures. |
| `api/internal/auth/next_up_integration_test.go` | 1-114 | PostgreSQL Next Up selection/ranking and provider marker decoding tests. |

## 3. Key flows

### Read a cached snapshot

1. The handler hashes the bearer token and validates its unexpired Milo session and active account.
2. It validates the provider session and account identity (which can call SIMKL to refresh an expiring access token and verify identity), then locks the owning admin/member row followed by the Milo session row.
3. It reads freshness metadata and items filtered by the verified SIMKL account ID, commits, and returns HTTP 200.

```text
app -> GET /api/v1/library -> session/provider validation -> account-scoped DB read -> snapshot JSON
```

Invalid or revoked sessions return HTTP 401 `session_invalid`. Database or transient provider-session failures return HTTP 503 `library_unavailable`; provider unauthorized responses invalidate the Milo session and return 401. GET serves the local projection but still depends on SIMKL session validation ([`library.go:32-50`](../internal/auth/library.go:32), [`library.go:164-230`](../internal/auth/library.go:164), [`handler.go:755-790`](../internal/auth/handler.go:755), [`handler.go:856-921`](../internal/auth/handler.go:856)).

### Refresh the projection

1. Validate and lock the account and session, create the account's sync row if needed, then lock it.
2. Persist `last_attempt_at`. If `retry_at` is still in the future, return HTTP 429 with the cached snapshot and `Retry-After`.
3. Fetch SIMKL `/sync/activities` before fetching library records. The initial import has no `date_from` and fetches all three media types. Later imports use the saved top-level `all` timestamp as `date_from` and fetch library records only if the new `all` timestamp is newer.
4. When a type's nested `removed_from_list` timestamp is within the new activity window, fetch its `simkl_ids_only` list and delete local IDs absent upstream.
5. Apply upserts and any bounded ID reconciliation under a savepoint. Update the activity cursor and `last_success_at` only after provider fetches and projection writes succeed. Commit and return the current snapshot.

```text
app -> POST refresh -> account + sync row locks -> activities -> changed media + optional ID lists
   -> projection and cursor transaction -> snapshot JSON
```

Any provider or projection failure rolls back projection and cursor changes. HTTP 429 stores a bounded retry time, returns the unchanged cached snapshot, and exposes `Retry-After`. Other upstream failures return HTTP 503 with `{"error":"library_unavailable","snapshot":...}`. `last_attempt_at` remains updated so the client can label cached data stale ([`library.go:52-159`](../internal/auth/library.go:52), [`library.go:271-379`](../internal/auth/library.go:271)).

### Response shape

Both library routes return an object containing `items`, `last_success_at`, `last_attempt_at`, and `retry_at`. `items` is always an array, including for an empty library. Each row has a decimal string SIMKL `id`, `type` (`movie`, `show`, or `anime`), `title`, and lowercase SIMKL list `status` (`watching`, `completed`, `plantowatch`, `hold`, or `dropped`). Timestamps are nullable UTC RFC3339 values ([`library.go:16-28`](../internal/auth/library.go:16), [`library.go:233-269`](../internal/auth/library.go:233)).

The internal snapshot reader also restores persisted last-watched and Next Up marker/state/title/coordinates from the account projection. These fields are tagged `json:"-"` and do not appear in `GET /api/v1/library`; saved conversation turns may use them, only after library consent, to construct an exact episode proposal from the persisted ready Next Up target. The proposal regression test verifies both the exact S02E04 target and that these internal fields do not leak through the public library response ([`library.go:16-28`](../internal/auth/library.go:16), [`library.go:253-317`](../internal/auth/library.go:253), [`conversation_threads.go:386-400`](../internal/auth/conversation_threads.go:386), [`conversation_threads_integration_test.go:163-202`](../internal/auth/conversation_threads_integration_test.go:163)).

### Read Next Up

`GET /api/v1/next-up` is cache-only. It accepts either no selection (choose the next candidate across the account's show/anime rows) or both `type=show|anime` and a positive canonical decimal `id`. Partial, unsupported, or malformed selections return 400 `invalid_selection`; a well-formed selection absent from that account's library returns 404 `series_not_found`. Session and provider-identity validation still run through the library session boundary ([`next_up.go:33-69`](../internal/auth/next_up.go:33), [`library.go:164-230`](../internal/auth/library.go:164)).

The response contains `state`, nullable `series` and `episode`, plus `last_success_at`, `last_attempt_at`, and `retry_at`. States are `ready`, `no_eligible_episode`, and `unsupported`; infrastructure failures return 503 `next_up_unavailable`. With no selection, watching rows are ordered by `last_watched_at DESC NULLS LAST`, then `media_type` ascending, then numeric SIMKL ID ascending. The handler skips rows marked `no_eligible_episode` and searches this order for the highest-ranked `ready` candidate. It returns the first `unsupported` candidate only if no ready candidate exists; this keeps an unverified anime row from masking a later verified TV target. Within a selected series, only that row is considered ([`next_up.go:64-70`](../internal/auth/next_up.go:64), [`next_up.go:76-132`](../internal/auth/next_up.go:76)).

```text
app -> GET /api/v1/next-up[?type=show|anime&id=...]
    -> session/provider validation -> account-scoped cached projection
    -> candidate order + conservative state -> JSON (no provider sync call)
```

SIMKL's provider docs define `next_to_watch` as a marker and describe optional `next_to_watch_info` details; the request flag is `next_watch_info=yes`. They do not provide an immutable episode ID. Milo marks a watching TV show ready for a positive `S<n>E<n>` marker, optionally checking matching details. It marks anime ready only for a strict `E<n>` marker plus matching positive `next_to_watch_info.episode` and no season, stored with `numbering=absolute`. Optional next-watch dates accept strict `YYYY-MM-DD` or RFC3339 timestamps; timestamps are projected as their provider-local calendar date without UTC conversion. Other anime shapes and malformed/mismatched markers or dates remain `unsupported`; an explicit null marker is `no_eligible_episode` for a watching item ([`library.go:588-680`](../internal/auth/library.go:588), [`next_up.go:138-160`](../internal/auth/next_up.go:138)). See [`../../docs/SIMKL_CONTRACT.md`](../../docs/SIMKL_CONTRACT.md). Since ordinary refreshes re-decode only rows returned by SIMKL's activity delta, an already cached unsupported row may remain so until a later delta includes it or a full reconciliation runs. Migration 00011 clears cursors only for accounts with a marked unsupported watching show/anime, retaining their existing cache until their next explicit refresh; this may also refresh unsupported rows caused by another validation failure because the old projection does not preserve failure reasons ([`00011_repair_unsupported_next_watch.sql:1-20`](../internal/adapters/postgres/migrations/00011_repair_unsupported_next_watch.sql:1)). Confirmed targets can be written through [`episodes.md`](./episodes.md); writes dirty the cached projection so the next explicit refresh forces a full reconciliation ([`library.go:88-92`](../internal/auth/library.go:88), [`library.go:122-130`](../internal/auth/library.go:122)).

## 4. Key types

| Type | Fields | Meaning |
|---|---|---|
| `libraryItem` | `ID`, `Type`, `Title`, `Status` | Public projected media row. SIMKL IDs are strings to preserve numeric identity across JSON clients. |
| `librarySnapshot` | `Items`, `LastSuccessAt`, `LastAttemptAt`, `RetryAt` | Cached library and independent success, attempt, and retry timestamps. |
| `libraryActivities` | `map[string]json.RawMessage` | Provider activity document, kept raw so nested per-type timestamps can be decoded independently. |

## 5. Function reference

### `api/internal/auth/library.go`

| Function | Signature | What it does | Errors | Called by |
|---|---|---|---|---|
| `(*Handler).Library` | `(w http.ResponseWriter, r *http.Request)` | Validates session, reads the caller's cached snapshot, and returns JSON. | 401 `session_invalid`; 503 `library_unavailable`. | `api.go:58` |
| `(*Handler).RefreshLibrary` | `(w http.ResponseWriter, r *http.Request)` | Serializes a per-account refresh and commits the new projection/cursor only after successful fetch and apply. | 401 invalid session; 429 cached response and retry hint; 503 with cached snapshot on upstream error. | `api.go:59` |
| `(*Handler).NextUp` | `(w http.ResponseWriter, r *http.Request)` | Validates the library session, checks the optional typed series selection, and returns a cache-only ranked candidate or selected-series state. It makes no library sync or history write. | 400 `invalid_selection`; 401 `session_invalid`; 404 `series_not_found`; 503 `next_up_unavailable`. | `api.go:60` |
| `(*Handler).beginLibrarySession` | `(r *http.Request) (*sql.Tx, int64, string, string, error)` | Validates Milo/provider session and begins a transaction holding account and session locks. | Invalid bearer/session returns `errSessionInvalid`; database, provider, or decrypt errors propagate to the handler. | Both library handlers |
| `readLibrarySnapshot` | `(ctx context.Context, q interface{...}, userID int64) (librarySnapshot, error)` | Reads timestamp metadata, public item fields, and internal last-watched/Next Up projection fields scoped by SIMKL account ID; JSON-hidden fields remain absent from the Library response and support consented saved-conversation targeting. | Query and row scan errors. | Library handlers, saved conversation turn, and refresh error paths ([`library.go:253-317`](../internal/auth/library.go:253), [`conversation_threads.go:386-400`](../internal/auth/conversation_threads.go:386)) |
| `(*Handler).fetchLibraryDelta` | `(ctx context.Context, access string, oldCursor sql.NullTime, newCursor *time.Time, activities libraryActivities) ([]libraryItem, map[string][]int64, http.Header, error)` | Fetches all three media types with the previous cursor and optional type-specific ID lists for removals; a null new cursor disables timestamp-based removals. | Provider, payload, and timestamp errors. | `RefreshLibrary` |
| `activityCursor` | `(activities libraryActivities) (*time.Time, error)` | Parses the top-level `all` activity cursor as RFC3339; JSON `null` is a valid absent cursor. | Missing or invalid cursor. | `RefreshLibrary` |
| `removalChanged` | `(activities libraryActivities, media string, oldCursor sql.NullTime, newCursor time.Time) (bool, error)` | Checks whether `removed_from_list` advanced within this import's activity interval. | Invalid nested activity JSON or timestamp. | `fetchLibraryDelta` |
| `applyLibraryDelta` | `(ctx context.Context, tx *sql.Tx, userID int64, updates []libraryItem, removals map[string][]int64) error` | Upserts changed items and reconciles an affected media type against its full ID list. | Rejects incomplete IDs/items and propagates SQL errors. | `RefreshLibrary` |
| `classifyLibraryError` | `(err error, headers http.Header, now time.Time) (int, *time.Time)` | Maps provider 429 to HTTP 429 and retryable provider 500/502/503 to HTTP 503; both return retry metadata. | Returns status and optional retry timestamp rather than an error. | `RefreshLibrary` |
| `isRetryableProviderStatus` | `(status int) bool` | Recognizes provider statuses 429, 500, 502, and 503 for retry metadata. | No error. | `classifyLibraryError` |
| `parseRetryAfter` | `(value string, now time.Time) time.Duration` | Parses seconds or HTTP date, caps retry delay at one hour, and defaults to 30 seconds. | Invalid or nonpositive values use the default. | `classifyLibraryError` |
| `mediaSingular` | `(media string) string` | Maps SIMKL endpoint names to local media type names. | No error. | `fetchLibraryDelta`, `decodeLibraryItem` |
| `(*provider).getActivities` | `(ctx context.Context, bearer string) (libraryActivities, http.Header, error)` | Gets account activity JSON. | Request, HTTP, or JSON errors. | `RefreshLibrary` |
| `(*provider).getLibraryItems` | `(ctx context.Context, bearer, media string, query url.Values) ([]libraryItem, http.Header, error)` | Reads a media type; on SIMKL `max_items` it retries by list status, bounded by per-request and per-sync caps. | Request, HTTP, malformed payload, size-limit, or invalid identity errors. | `fetchLibraryDelta` |
| `(*provider).getLibraryItemsRequest` | `(ctx context.Context, bearer, endpoint string, query url.Values) ([]libraryItem, http.Header, error)` | Reads one all-items endpoint, checks the response item cap, and decodes normalized items. | Request, HTTP, oversized response, malformed payload, or invalid identity errors. | `getLibraryItems` |
| `(*provider).getLibraryIDs` | `(ctx context.Context, bearer, media string) ([]int64, http.Header, error)` | Gets the compact SIMKL ID list for removal reconciliation; on `max_items` it retries by list status within the ID caps. | Request, HTTP, malformed payload, size-limit, or invalid identity errors. | `fetchLibraryDelta` |
| `(*provider).getLibraryIDsRequest` | `(ctx context.Context, bearer, endpoint string, query url.Values) ([]int64, http.Header, error)` | Reads one compact ID endpoint and checks its response cap. | Request, HTTP, oversized response, malformed payload, or invalid identity errors. | `getLibraryIDs` |
| `libraryStatuses` | `(media string) []string` | Returns the valid status filters used for the split fallback. | No error. | `getLibraryItems`, `getLibraryIDs` |
| `isMaxItemsError` | `(err error) bool` | Recognizes SIMKL HTTP 400 with error code `max_items`, which triggers the status-filter fallback. | No error. | `getLibraryItems`, `getLibraryIDs` |
| `decodeLibraryItem` | `(raw json.RawMessage, media string) (libraryItem, error)` | Decodes title, SIMKL ID, media type, and status from the provider's media-specific object. | Malformed JSON or missing/invalid ID. | Provider item/ID helpers |
| `setVerifiedNextWatchInfo` | `(item *libraryItem, marker string, raw json.RawMessage, media string)` | Promotes a watching TV row when a positive `S<n>E<n>` marker parses, or anime only when strict `E<n>` matches positive provider episode details without a season. Optional details may add title/date; dates accept strict `YYYY-MM-DD` and RFC3339Nano, preserving the timestamp's offset-local calendar day. | Invalid JSON, malformed dates, or mismatched coordinates leave the row unsupported. | `decodeLibraryItem` |
| `librarySessionHash` | `(r *http.Request) ([]byte, error)` | SHA-256 hashes the bearer token for session lookup. | Empty token returns `errSessionInvalid`. | `beginLibrarySession` |

The provider's shared `getAPIJSON` sends the SIMKL key and bearer token, uses a 10-second default HTTP timeout, limits successful JSON bodies to 32 MiB, preserves response headers for rate-limit handling, and returns typed HTTP errors ([`provider.go:121-160`](../internal/auth/provider.go:121), [`provider.go:224-232`](../internal/auth/provider.go:224)).

## 6. Dependencies

- Internal auth session validation and the encrypted SIMKL access tokens maintained by [`auth.md`](./auth.md).
- PostgreSQL `simkl_library_sync` and `simkl_library_items`; migration 00005 adds `last_watched_at` and next-watch projection fields/states. SQL statements are inline in `library.go` and `next_up.go`; there are no SQLC library queries ([`00005_simkl_next_watch.sql:1-22`](../internal/adapters/postgres/migrations/00005_simkl_next_watch.sql:1)).
- SIMKL `/sync/activities` and `/sync/all-items/{shows,movies,anime}` endpoints, authenticated with the account's access token.
- No Redis cache or background worker. The projection is persisted in PostgreSQL and refresh starts from the explicit HTTP request.

## 7. Gotchas & design decisions

- The cursor is SIMKL's top-level `all` activity timestamp, not Milo's wall clock. A JSON `null` cursor is kept as SQL `NULL`; a fresh account still gets a full item snapshot, and the next timestamped activity triggers another full snapshot. On an established account, a null cursor leaves its prior cursor and projection unchanged. Equal or older timestamps skip item fetches, while successful attempt metadata still updates ([`library.go:113-143`](../internal/auth/library.go:113)).
- SIMKL activity deltas do not represent removals directly. If a nested removal timestamp advances, the code compares the provider's compact full-ID response with local IDs for that one media type.
- A provider 429 is stored as `retry_at`; subsequent refresh requests during that interval return the database snapshot without calling SIMKL library sync endpoints. Session validation may still call SIMKL.
- The simulator fixture records documented daily request limits of Free 500, PRO 1,000, and VIP 10,000 requests per user across v2 apps. These numbers drive a modeled boundary test only; Milo has no local daily quota counter and the test does not validate live account-tier quotas or SIMKL's current enforcement. At the modeled cap, the fixture returns HTTP 429 with `Retry-After: 2`; Milo preserves the cached projection and suppresses another library sync during the stored cooldown ([`sync.json:59-71`](../../docs/fixtures/simkl/sync.json:59), [`library_integration_test.go:169-223`](../internal/auth/library_integration_test.go:169)).
- Provider 500, 502, and 503 responses also set bounded `retry_at` and `Retry-After`, but return HTTP 503 with the cached snapshot. Retry delay parses seconds or an HTTP date, is capped at one hour, and defaults to 30 seconds; 429 returns HTTP 429 with the same snapshot and retry metadata ([`library.go:374-399`](../internal/auth/library.go:374)).
- The API has no separate daily quota counter or background refresh scheduler. It serializes refreshes per account and enforces the upstream retry window; SIMKL remains the source of quota decisions ([`library.go:59-100`](../internal/auth/library.go:59), [`library.go:374-399`](../internal/auth/library.go:374)).
- The database transaction holds the member/admin and session locks across provider calls. This fences revocation against in-flight import but means a slow provider request holds DB locks until the request completes or times out.
- Normal provider reads make one all-items request per media type and one compact-ID request for a type with removals. If SIMKL replies with HTTP 400 `max_items`, the code retries sequentially by status: shows/anime use `watching`, `plantowatch`, `hold`, `completed`, `dropped`; movies use `plantowatch`, `completed`, `dropped`. Each response is limited to 20,000 library rows or 60,000 IDs; an entire sync is limited to 100,000 projected rows and 300,000 reconciliation IDs. The JSON body limit is 32 MiB. These fixed bounds still reject larger results ([`library.go:32-36`](../internal/auth/library.go:32), [`library.go:284-317`](../internal/auth/library.go:284), [`library.go:418-509`](../internal/auth/library.go:418), [`provider.go:224-232`](../internal/auth/provider.go:224)).
- All Items normally contains the requested media bucket as an array. SIMKL's confirmed empty scoped response `{}` means an empty library. Any non-empty object must contain only the requested media bucket as a valid array; top-level `null`, a null/malformed bucket, or an unexpected media key is an upstream payload error. The compact-ID reader applies the same shape checks before deletion reconciliation ([`library.go:476-511`](../internal/auth/library.go:476)).
- Library rows have no foreign key to membership and revocation does not delete them. They are retained indefinitely; no expiry or cleanup job is implemented ([`00004_simkl_library.sql:6-26`](../internal/adapters/postgres/migrations/00004_simkl_library.sql:6), [`members.go:234-241`](../internal/auth/members.go:234)). The app cache is in-memory Riverpod state scoped by verified session; no library data is persisted on the device ([`library_controller.dart:17-56`](../../app/lib/features/library/controller/library_controller.dart:17), [`library_screen.dart:18-20`](../../app/lib/features/library/presentation/library_screen.dart:18)).
- The UI calls GET when opening Library and POST only after the user presses Refresh. It labels data stale when `last_attempt_at` is newer than `last_success_at`, keeps the prior in-memory snapshot when a refresh fails, and observes both `Retry-After` and `retry_at` before enabling another attempt. A provider validation failure during GET returns an error; an already-open app can retain its current snapshot, while a new route entry cannot fetch it until validation works ([`library_controller.dart:31-78`](../../app/lib/features/library/controller/library_controller.dart:31), [`library_screen.dart:44-132`](../../app/lib/features/library/presentation/library_screen.dart:44), [`instance_api.dart:104-138`](../../app/lib/features/instance/data/instance_api.dart:104)).
- Next Up ranks eligible account rows by most recent provider `last_watched_at`; missing timestamps sort last, then media type and numeric SIMKL ID break ties. `anime` sorts before `show` under the current ascending text order. It returns the highest-ranked ready row if any exists; only when none exists does it return the highest-ranked unsupported row. A selected target bypasses cross-series ranking. The cache can be stale: the response carries library sync timestamps, and the app labels a failed read, a newer attempt, or a future retry time as stale. It does not refresh the library from this route ([`next_up.go:64-70`](../internal/auth/next_up.go:64), [`next_up.go:90-131`](../internal/auth/next_up.go:90), [`next_up_screen.dart:25-39`](../../app/lib/features/next_up/presentation/next_up_screen.dart:25)).
- The API supports anime only when SIMKL supplies the explicit flat marker and matching seasonless episode details; it does not derive an absolute number from watched counts or reinterpret a season marker. SIMKL's marker/details are not an immutable episode ID. Ambiguous data stays unsupported ([`library.go:588-680`](../internal/auth/library.go:588), [`next_up.go:138-160`](../internal/auth/next_up.go:138)). The watched-episode route revalidates the selected target and uses exact SIMKL ID and coordinates for write proof; see [`episodes.md`](./episodes.md).
- The local integration fixture models SIMKL responses, including tier-quota boundary outcomes. Live-provider response and quota behavior have not been verified.

### Operator troubleshooting

| Symptom | Meaning and action |
|---|---|
| `GET /api/v1/library` returns 401 | The Milo session is expired/revoked or the linked account is no longer active. Sign in again; do not clear the server projection as part of routine reauthentication ([`library.go:225-231`](../internal/auth/library.go:225)). |
| `GET` or refresh returns 503 | Check PostgreSQL availability and SIMKL session/API reachability. Refresh 503 includes the last valid snapshot when readable; `last_attempt_at` advances, while successful cursor/data remain unchanged. Retryable upstream 500/502/503 responses also include `retry_at` and `Retry-After` ([`library.go:70-121`](../internal/auth/library.go:70), [`library.go:124-158`](../internal/auth/library.go:124)). |
| Refresh returns 429 | Honor `Retry-After` and returned `retry_at`; the server serializes refresh per account and skips library sync endpoints during the stored cooldown. Session validation may still contact SIMKL ([`library.go:60-79`](../internal/auth/library.go:60), [`library.go:95-119`](../internal/auth/library.go:95)). |
| Library is stale | Compare `last_attempt_at` with `last_success_at`; inspect API/provider connectivity and retry after recovery or the indicated cooldown. Refresh is user-triggered, so no background job will repair it automatically ([`library.go:60-121`](../internal/auth/library.go:60), [`library_screen.dart:44-132`](../../app/lib/features/library/presentation/library_screen.dart:44)). |
| Large account fails to import | The API retries `max_items` responses by status, but rejects responses over its per-response or aggregate per-sync caps, or the 32 MiB JSON cap. Check SIMKL response and account size; these caps require a code change to raise ([`library.go:32-36`](../internal/auth/library.go:32), [`library.go:284-317`](../internal/auth/library.go:284), [`library.go:418-498`](../internal/auth/library.go:418), [`provider.go:224-232`](../internal/auth/provider.go:224)). |

## 8. Tests

`TestLibrarySyncPostgres`, `TestLibraryNullActivityCursorKeepsFirstSnapshotUncachedPostgres`, `TestLibraryMaxItemsFallbackPostgres`, and `TestLibraryDocumentedQuotaProfilesPostgres` are build-tagged `integration` and skip without `MILO_TEST_DATABASE_URL`. They verify initial import, null cursor handling, established-cursor preservation, and the subsequent first timestamped full snapshot, unchanged activities avoiding item pulls, per-account isolation, removal reconciliation, failed partial fetch preserving the previous projection, 429 retry behavior, max-items fallback by status, split-pull rollback, and modeled Free/PRO/VIP quota boundaries. The quota test seeds a four-request refresh just below each fixture cap, checks the provider 429 at cap, verifies cached data remains unchanged, and confirms cooldown suppression does not make another provider sync request; it does not create hundreds or thousands of fake requests or test live quotas ([`library_integration_test.go:21-223`](../internal/auth/library_integration_test.go:21)). `TestNextUpPostgres` covers candidate ranking and tie-breaks, scoped selected-series reads, invalid and missing selections, state behavior, and marker decoding including mismatch/anime cases ([`next_up_integration_test.go:13-95`](../internal/auth/next_up_integration_test.go:13)). Flutter widget and Android integration tests cover route parsing, UI states, typed targets, scoped responses, GET-only behavior, and stale cached rendering ([`widget_test.dart:695-900`](../../app/test/widget_test.dart:695), [`simkl_sign_in_test.dart:123-390`](../../app/integration_test/simkl_sign_in_test.dart:123)). Provider unit tests cover documented `{}` empty lists, malformed bucket rejection, cursor `null`, and unexpected ID media keys ([`provider_test.go:93-180`](../internal/auth/provider_test.go:93)). The fixture checks request counts per provider account. Run via `task test` or the focused command below from `api/`:

```sh
MILO_TEST_DATABASE_URL="$DISPOSABLE_PG_URL" go test -tags integration ./internal/auth -run 'TestLibrary(Sync|NullActivityCursorKeepsFirstSnapshotUncached|MaxItemsFallback|DocumentedQuotaProfiles)Postgres' -count=1
```

The broader documented API gates are `task sqlc:generate`, `task test`, and `task lint` from `api/` ([README.md](./README.md)).
