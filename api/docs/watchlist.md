# SIMKL catalog and Watchlist — search titles and change list status

> The authenticated catalog endpoints search SIMKL and fetch one title's details. A separate durable operation endpoint changes the signed-in account's SIMKL list status after checking the current status. This is the active catalog/list implementation; it does not provide custom-list management or removal.

## 1. Overview

`GET /api/v1/search` searches the SIMKL catalog, and `GET /api/v1/titles/{type}/{id}` fetches details by canonical SIMKL ID. Both require a valid Milo session and revalidate its SIMKL account through the shared library-session boundary. Catalog fields are cached in process memory; the optional `status` is overlaid from the current account's PostgreSQL library projection and is not shared between accounts ([`search.go:87-129`](../internal/auth/search.go:87), [`search.go:132-174`](../internal/auth/search.go:132)). Search and detail poster values are normalized to Milo's `https://simkl.in/posters/<key>_m.jpg` form only when the provider returns a valid SIMKL poster key or a valid HTTPS URL on `simkl.in`; other origins and malformed values are omitted. The same normalized search records feed conversation candidate cards ([`search.go:67-85`](../internal/auth/search.go:67), [`search.go:392-404`](../internal/auth/search.go:392), [`conversation.go:185-203`](../internal/auth/conversation.go:185)).

`POST /api/v1/watchlist/operations` provides submit, verify, and retry actions for one exact movie, show, or anime ID. A submit stores an operation before provider I/O, re-reads that title's current SIMKL status, and writes only if the status still matches the caller's `expected_status`. This compare-before-write check prevents a stale app projection from silently replacing a newer SIMKL status ([`watchlist.go:47-207`](../internal/auth/watchlist.go:47)).

SIMKL's product status `plantowatch` is what the app labels Watchlist. Other supported statuses remain available for list updates, but are not included by that filter. The API uses SIMKL's `/sync/add-to-list` response to confirm the exact item and actual resulting status; anime acknowledgments are returned in the `shows` bucket and must identify the exact item with `type: "show"`. Provider coercion is reported as `rejected` with the returned status instead of being presented as the requested status ([`watchlist.go:398-449`](../internal/auth/watchlist.go:398), [`../../app/lib/features/library/presentation/library_screen.dart:171-185`](../../app/lib/features/library/presentation/library_screen.dart:171)).

## 2. Files

| File | Lines | Purpose |
|---|---:|---|
| `api/cmd/api.go` | 66-68 | Registers search, title details, and watchlist operation routes. |
| `api/internal/auth/search.go` | 1-420 | Request validation, per-process catalog cache, account status overlay and pending-operation recovery, SIMKL search/details adapters. |
| `api/internal/auth/watchlist.go` | 1-459 | Durable operation state machine, account scoping, provider status check, add-to-list request and response matching. |
| `api/internal/auth/provider.go` | 121-160, 220-232 | Authenticated provider JSON requests, timeout, response cap, response-header preservation, and common SIMKL query fields. |
| `api/internal/adapters/postgres/migrations/00008_watchlist_operations.sql` | 1-37 | Bumps schema to v8 and adds durable account-scoped status-change operations. |
| `api/internal/adapters/postgres/schema_prepare.go` | 986-1122 | Validates the v8 watchlist operation table and indexes. |
| `api/internal/auth/provider_test.go` | 222-312 | Checks catalog request parameters, raw-key and full-URL poster normalization, and rejection of malformed or untrusted origins with local HTTP servers. |
| `api/internal/auth/watchlist_integration_test.go` | 16-293 | PostgreSQL tests for account-scoped UUID replay, concurrent submit/retry claims, stranded-submit recovery, fresh-status checks, and cooldown behavior using a local provider fixture. Replay tests count tracking requests separately from session identity verification. |
| `api/internal/auth/library_integration_test.go` | 169-223 | Models documented account-tier quota boundaries for library refresh; this does not test live SIMKL quota enforcement. |
| `api/internal/auth/library_boundaries_integration_test.go` | 18-363 | Covers library removal/re-add and duplicate ordering against local provider and PostgreSQL fixtures. |

## 3. Key flows

### Search and details

1. Validate the Milo session and linked SIMKL identity, then begin the account-scoped database transaction.
2. Search trims `q`, requires 2–200 UTF-8 bytes, defaults `type=all`, `page=1`, and `limit=10`, and rejects page over 20, limit over 50, or an unsupported type with HTTP 400 `invalid_search` ([`search.go:87-104`](../internal/auth/search.go:87)).
3. Search calls SIMKL `/search/{movie|tv|anime|all}` with `extended=full`, using `tv` for local type `show`; result records must include a recognized endpoint type, positive SIMKL ID, and title ([`search.go:381-404`](../internal/auth/search.go:381)). Details call `/movies/{id}`, `/tv/{id}`, or `/anime/{id}` and require the returned ID to equal the requested ID; valid detail responses also expose optional overview, genres, runtime, SIMKL rating, and episode count ([`search.go:407-420`](../internal/auth/search.go:407)).
4. Overlay the current account's cached status and return JSON. Search responds `{items:[{id,type,title,year,poster,status,url}],page,has_more}`; details return the common fields plus available `overview`, `genres`, `runtime` (minutes), `rating` (SIMKL community rating from 0 to 10), and `episodes`, mapped from SIMKL `total_episodes`. Details may also add `pending_operation` for that exact account/title. Optional values are omitted when absent or malformed; malformed optional metadata does not invalidate a title. A null rating is omitted while a numeric zero is retained. Search stays lean even though SIMKL search uses `extended=full`.

```text
app -> authenticated search/details -> process catalog cache or SIMKL -> account projection status -> JSON
```

When an account/title has an open operation, title details add `pending_operation` with `operation_id`, `requested_status`, public state, last known `status`, `can_verify`, `can_retry`, and `retry_at`. This lookup is filtered by account, media type, and exact SIMKL ID, so the app can resume its own pending operation without discovering another account's operation ([`search.go:132-186`](../internal/auth/search.go:132)).

Search provider 429 is returned as 429 with `Retry-After` when supplied; other provider or projection errors return 503 `catalog_unavailable`. Details map provider 404 to 404 `title_not_found`. The catalog cache holds up to 256 entries per API process, with a five-minute search TTL and six-hour details TTL. Account status and any pending operation are read separately for each request ([`search.go:132-174`](../internal/auth/search.go:132), [`search.go:189-212`](../internal/auth/search.go:189), [`search.go:242-320`](../internal/auth/search.go:242)).

### Submit, verify, and retry a status change

`POST /api/v1/watchlist/operations` accepts:

```json
{
  "operation_id": "a4b86534-5964-4b8c-a73b-9a7e7fd9e96d",
  "action": "submit",
  "type": "show",
  "id": "12345",
  "status": "watching",
  "expected_status": "plantowatch"
}
```

For a title not present in the cached projection, `expected_status` may be JSON `null`. `verify` and `retry` use the same `operation_id`, `type`, `id`, and requested `status`, with `action` changed and `expected_status` omitted. The response is HTTP 200 for business outcomes:

```json
{
  "operation_id": "a4b86534-5964-4b8c-a73b-9a7e7fd9e96d",
  "state": "accepted",
  "status": "watching",
  "can_verify": true,
  "can_retry": false,
  "retry_at": null
}
```

The server validates type/status/ID/UUID, inserts the operation under the authenticated SIMKL account, then reads the provider's current All Items status. If it already equals the requested status, the result is `already_set`. If it differs from the saved expected status, the operation is `rejected` and no write is issued. Otherwise, it stores `submitting` before calling SIMKL `/sync/add-to-list` ([`watchlist.go:47-207`](../internal/auth/watchlist.go:47), [`watchlist.go:227-305`](../internal/auth/watchlist.go:227)).

```text
submit -> durable operation -> fresh All Items status
        -> expected matches -> persist submitting -> add-to-list -> match exact ack
        -> expected differs -> rejected, no write
verify -> fresh All Items read -> already_set | retryable proof | rejected
retry  -> cooldown expired + fresh All Items read matches expected
       -> atomically consume exact unused proof -> write once
```

Public response states are `accepted`, `already_set`, `rejected`, `temporarily_unavailable`, and `uncertain`. An exact verify read that finds the item still at the saved expected status records an internal `retryable` proof; the public state is `uncertain`, and `can_retry` becomes true when its retry window has elapsed. An interrupted `submitting` operation is also exposed as `uncertain`. Retry is explicit. It requires an unexpired cooldown, a fresh All Items read that still matches the exact expected status, and the unused proof created by verify. A row-locked compare-and-set consumes that exact proof and changes the operation to `submitting` before provider I/O; concurrent or replayed claims cannot consume it twice. A provider failure clears the proof, so another retry requires a new verify. During a 429 cooldown, retry returns the stored result and `Retry-After` without contacting SIMKL; after the cooldown, the user must verify and then explicitly retry. The authenticated account/member lock remains held across the provider read, proof claim, and write ([`watchlist.go:114-212`](../internal/auth/watchlist.go:114), [`watchlist.go:336-359`](../internal/auth/watchlist.go:336), [`watchlist.go:398-415`](../internal/auth/watchlist.go:398)).

The provider response must include exactly the requested SIMKL ID and one non-empty `to` status. Milo reports that returned status. If SIMKL coerces the requested status, Milo returns `rejected` with the actual status and dirties the cached library projection. An exact `already_set` read also dirties the projection; an `accepted` acknowledgment alone is not treated as a subsequent All Items read-back proof ([`watchlist.go:129-207`](../internal/auth/watchlist.go:129), [`watchlist.go:312-346`](../internal/auth/watchlist.go:312), [`watchlist.go:398-434`](../internal/auth/watchlist.go:398)).

## 4. Key types

| Type | Fields | Meaning |
|---|---|---|
| `catalogTitle` | `ID`, `Type`, `Title`, `Year`, `Poster`, `Status`, `URL`, `Overview`, `Genres`, `Runtime`, `Rating`, `Episodes` | Public title DTO. IDs are canonical decimal strings; `Status` is nullable and comes from the requesting account's cached projection. `Poster` is emitted only after strict SIMKL host/path validation and is normalized to the small-poster URL form. Detail-only metadata is optional and omitted from search results. |
| `searchResponse` | `Items`, `Page`, `HasMore` | Search page envelope. |
| `watchlistOperationRequest` | `OperationID`, `Action`, `Type`, `ID`, `Status`, `ExpectedStatus` | Idempotency key, action, exact SIMKL target, requested status, and compare-before-write status. |
| `watchlistOperationResponse` | `OperationID`, `State`, `Status`, `CanVerify`, `CanRetry`, `RetryAt` | Durable operation result; `Status` is the provider's observed/acknowledged actual status when available. |
| `storedWatchlistOperation` | account/target/request fields, state, retry/proof timestamps | Database state used to scope, reconcile, and gate a repeated action. |

## 5. Function reference

### `api/internal/auth/search.go`

| Function | Signature | What it does | Errors | Called by |
|---|---|---|---|---|
| `(*Handler).SearchTitles` | `(w http.ResponseWriter, r *http.Request)` | Validates session and parameters, uses cached/provider search results, overlays account status, commits, and returns the search envelope. | 400 `invalid_search`; 401 session error; 429 provider rate limit; 503 `catalog_unavailable`. | `api.go:66` |
| `(*Handler).TitleDetails` | `(w http.ResponseWriter, r *http.Request)` | Validates exact type/ID, fetches or caches detail, overlays account status, and returns any open operation for that account/title. | 400 `invalid_title`; 401 session error; 404 `title_not_found`; 429/503 provider failure. | `api.go:67` |
| `queryInt` | `(r *http.Request, key string, fallback int) (int, error)` | Parses an optional query integer. | Returns parse error to caller. | `SearchTitles` |
| `validSearchType` | `(value string) bool` | Accepts `all` or a canonical media type. | No error. | `SearchTitles` |
| `validCanonicalType` | `(value string) bool` | Accepts `movie`, `show`, or `anime`. | No error. | Search/details and watchlist validation |
| `validSimklID` | `(value string) bool` | Requires a positive canonical decimal `int64`. | No error. | `TitleDetails`, watchlist validation |
| `readProjectedStatuses` | `(ctx context.Context, tx *sql.Tx, userID int64) (map[string]string, error)` | Reads statuses for one SIMKL account to overlay cached catalog records. | SQL and scan errors. | `SearchTitles` |
| `writeCatalogError` | `(w http.ResponseWriter, err error)` | Maps provider 404/429 and general catalog errors to stable HTTP results. | Writes HTTP response. | Search/details handlers |
| `(*Handler).catalogCacheGet` | `(key string) ([]catalogTitle, bool, bool)` | Returns an unexpired copy of cached search results. | Cache miss/expiry is a false result. | `SearchTitles` |
| `(*Handler).catalogCacheGetTitle` | `(key string) (catalogTitle, bool)` | Returns an unexpired cached detail. | Cache miss/expiry is a false result. | `TitleDetails` |
| `(*Handler).catalogCachePut` | `(key string, items []catalogTitle, hasMore bool, ttl time.Duration)` | Prunes expired entries, enforces the 256-entry process cap, and stores copied results. | No error. | `SearchTitles` |
| `(*Handler).catalogCachePutTitle` | `(key string, item catalogTitle, ttl time.Duration)` | Stores a detail entry under the same bounded process cache. | No error. | `TitleDetails` |
| `(*Handler).pruneCatalogCacheLocked` | `()` | Removes expired entries while the cache mutex is held. | No error. | Cache put methods |
| `normalizedCatalogPoster` | `(*string) *string` | Converts a valid SIMKL poster key or strict `https://simkl.in/posters/<key>_m.jpg` URL to the canonical small-poster URL; drops malformed values and other origins. | Invalid values become nil. | Provider search/details |
| `(*provider).searchTitles` | `(ctx context.Context, bearer, mediaType, query string, page, limit int) ([]catalogTitle, bool, error)` | Calls SIMKL search, maps `show` to `tv`, validates records, normalizes poster values, and derives `has_more` from pagination headers or page fullness. | Provider and invalid-response errors. | `SearchTitles`, conversation candidates |
| `(*provider).titleDetails` | `(ctx context.Context, bearer, mediaType, id string) (catalogTitle, error)` | Calls the typed detail endpoint, enforces exact returned SIMKL ID, and normalizes its poster value. | Provider and invalid-response errors. | `TitleDetails` |

### `api/internal/auth/watchlist.go`

| Function | Signature | What it does | Errors | Called by |
|---|---|---|---|---|
| `(*Handler).WatchlistOperation` | `(w http.ResponseWriter, r *http.Request)` | Validates account/session and operation, persists or loads it, reads current provider status, and conditionally writes or reconciles. | 400 `invalid_watchlist_operation`; 401 session error; 404 `operation_not_found`; 409 `operation_conflict`; 503 `watchlist_unavailable`; otherwise HTTP 200 business state. | `api.go:68` |
| `validWatchlistRequest` | `(req watchlistOperationRequest) bool` | Validates canonical UUID, type, positive canonical SIMKL ID, status, and action. | No error. | `WatchlistOperation` |
| `validWatchlistStatus` | `(mediaType, status string) bool` | Allows movie `plantowatch/completed/dropped`; show/anime additionally allow `watching/hold`. | No error. | `validWatchlistRequest` |
| `(*Handler).createWatchlistOperation` | `(ctx context.Context, userID int64, id uuid.UUID, req watchlistOperationRequest, expected *string) (storedWatchlistOperation, bool, error)` | Inserts before provider I/O and reuses an identical ID or open same-target operation; the bool reports whether this call created it. Conflicting reuse fails. | SQL errors and `errWatchlistConflict`. | `WatchlistOperation` |
| `(*Handler).loadWatchlistOperation` | `(ctx context.Context, userID int64, id uuid.UUID) (storedWatchlistOperation, error)` | Loads an operation by UUID and account ID. | SQL/scan errors. | `WatchlistOperation` |
| `scanWatchlistOperation` | `(row rowScanner, op *storedWatchlistOperation) error` | Scans the durable row. | SQL scan error. | Store helpers |
| `nullableStringEqual` | `(stored sql.NullString, value *string) bool` | Compares nullable expected status values. | No error. | `createWatchlistOperation` |
| `statusEqual` | `(current *string, expected sql.NullString) bool` | Compares provider status (including absence) with the saved expected status. | No error. | Submit/verify/retry flow |
| `(*Handler).readProviderWatchlistStatus` | `(ctx context.Context, access, mediaType string, itemID int64) (*string, http.Header, error)` | Reads exact target from provider All Items for its media type. | Provider and decode errors. | `WatchlistOperation` |
| `(*Handler).markWatchlistSubmitting` | `(ctx context.Context, userID int64, id uuid.UUID) error` | Persists the account-scoped in-flight state before a provider write. | SQL error. | `WatchlistOperation` |
| `(*Handler).claimWatchlistRetry` | `(ctx context.Context, userID int64, id uuid.UUID, proof sql.NullTime) error` | Locks the operation row and atomically consumes the exact unused verified-unwatched proof if state and cooldown still permit retry. | `errWatchlistConflict` for stale, missing, consumed, or cooling-down proof; SQL error. | `WatchlistOperation` |
| `(*Handler).finishWatchlistOperation` | `(ctx context.Context, userID int64, id uuid.UUID, state string, actual *string, verified bool) (storedWatchlistOperation, error)` | Stores outcome/proof metadata and optionally marks the account projection dirty. | SQL error. | `WatchlistOperation` |
| `(*Handler).setWatchlistProviderFailure` | `(ctx context.Context, userID int64, id uuid.UUID, cause error, headers http.Header) (storedWatchlistOperation, error)` | Stores uncertain or rate-limited outcome and one-minute fallback retry time. | SQL error. | `WatchlistOperation` |
| `watchlistResponse` | `(op storedWatchlistOperation, now time.Time) watchlistOperationResponse` | Hides internal `retryable`/`submitting` states as `uncertain` and derives action hints. | No error. | `WatchlistOperation`, title details |
| `(*provider).addToWatchlist` | `(ctx context.Context, bearer, mediaType string, id int64, status string) (error, string, http.Header)` | Posts exact SIMKL ID and `to` status, then matches one exact add acknowledgment or a single not-found result. | Provider or ambiguous-response error. | `WatchlistOperation` |

## 6. Dependencies

- Shared Milo and SIMKL session validation in [`library.md`](./library.md) and [`auth.md`](./auth.md).
- PostgreSQL `simkl_library_items` for account-specific status overlays and `simkl_watchlist_operations` for durable requests; migration details are in [`schema.md`](./schema.md).
- SIMKL `GET /search/{movie|tv|anime|all}`, typed title detail endpoints, `GET /sync/all-items/{movies|shows|anime}/all`, and `POST /sync/add-to-list`.
- No external catalog cache, background retry worker, custom-list API, or remove operation.

## 7. Gotchas & design decisions

- Search bounds are Milo request limits: UTF-8 query length 2–200 bytes, page 1–20, default limit 10 and max 50. SIMKL's documented search caps are page 20 and limit 50. The app uses 10 results per page and debounces input locally; see [SIMKL contract](../../docs/SIMKL_CONTRACT.md).
- The process cache is shared only for provider catalog data. It is not account-keyed because the account-specific status is overlaid from PostgreSQL after cache lookup; each API replica has its own cache.
- SIMKL can return `{}` for an empty scoped All Items list. The shared reader treats only that exact empty object as an empty list; top-level `null`, unexpected media keys, and malformed buckets remain errors. Thus first-submit and retry preflight still require a valid read before any mutation.
- `expected_status` protects against stale projections: a missing projected row is represented as JSON `null`, and the fresh provider status must still be absent for the write to proceed. The provider recheck happens before both first submit and each allowed retry. Retry also consumes the exact verify proof once; any provider failure clears that proof and requires another verify.
- The UUID is idempotent only for the exact same request fields. A different operation for an already-open account+target can reuse the existing matching operation or return `operation_conflict`; it cannot create a parallel active write ([`watchlist.go:227-270`](../internal/auth/watchlist.go:227), [`00008_watchlist_operations.sql:23-27`](../internal/adapters/postgres/migrations/00008_watchlist_operations.sql:23)).
- SIMKL's acknowledgment is not an independent read-back. `accepted` means the exact ID returned the requested `to` status; use `verify` when the client needs a fresh All Items read. The request uses the media-specific `movies`, `shows`, or `anime` array, with `to` as the requested status. Anime acknowledgments are normalized from `added.shows` and accepted only when the entry's type is `show` and its SIMKL ID matches. If SIMKL normalizes/coerces the `to` status, the actual returned status is surfaced as `rejected` and no silent rewrite is attempted.
- Movie status choices intentionally exclude `watching` and `hold`, matching the documented All Items status categories. SIMKL's add-to-list may normalize a request; the API reports the returned status rather than assuming the request took effect exactly.
- Watchlist means `plantowatch` only. This slice does not implement custom lists, deleting/removing list entries, history, or an undo action.
- A provider 429 sets a durable one-minute fallback deadline when `Retry-After` is missing or unusable; other ambiguous errors remain `uncertain` and require verification, not automatic resubmission.

## 8. Tests

Provider unit tests `TestCatalogRequestsUseOfficialSearchShapeAndRequiredParameters`, `TestCatalogDetailsNormalizePosterAndRejectUntrustedOrigins`, `TestCatalogDetailsExtractOptionalMetadataAndKeepSearchLean`, `TestCatalogDetailsIgnoreMalformedOptionalMetadata`, and `TestCatalogDetailsRatingPreservesZeroAndIgnoresNull` check catalog request shape, detail metadata extraction, lean search records, poster normalization, and tolerance of invalid optional fields. `TestLibraryProviderAcceptsDocumentedEmptyObjectAndRejectsMalformedBuckets` and `TestLibraryIDsEmptyObjectAndUnexpectedMedia` check fail-closed All Items bucket decoding. These tests accept an empty scoped object and explicit empty array while rejecting top-level null, null/object buckets, and unexpected media keys. PostgreSQL integration tests `TestWatchlistOperationUUIDIsAccountScopedPostgres`, `TestWatchlistConcurrentSameTargetClaimPostgres`, `TestWatchlistStrandedSubmitReplayIsVerifyOnlyPostgres`, `TestWatchlistRetryClaimsProofOncePostgres`, `TestWatchlistRetryRequiresFreshExpectedStatusPostgres`, and `TestWatchlistRetryCooldownAndAmbiguousResultRequireFreshVerifyPostgres` cover account isolation, single claims, stranded-submit recovery, stale status rejection, and retry proof/cooldown rules. `TestLibraryRemovalReaddAndDuplicateOrderingPostgres` covers library removal/re-add and duplicate ordering. These tests require `MILO_TEST_DATABASE_URL` and use local provider fixtures; they do not establish live SIMKL compatibility. `TestLibraryDocumentedQuotaProfilesPostgres` models the documented Free 500, PRO 1,000, and VIP 10,000 refresh profiles, but the fixture does not simulate actual provider quota enforcement ([`provider_test.go:222-320`](../internal/auth/provider_test.go:222), [`watchlist_integration_test.go:16-289`](../internal/auth/watchlist_integration_test.go:16), [`library_integration_test.go:169-223`](../internal/auth/library_integration_test.go:169), [`library_boundaries_integration_test.go:18-363`](../internal/auth/library_boundaries_integration_test.go:18)).

The API worker reported `go test -tags=integration ./... -count=1` passed from `api/` against a disposable PostgreSQL database, with `MILO_TEST_DATABASE_URL` set; `task test`, `task lint`, and `task sqlc:generate` also passed, with SQLC generation idempotent. These gates exercise local fixtures and modeled boundaries, not live SIMKL behavior.
