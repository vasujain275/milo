# SIMKL discovery — bounded public trending charts

> `GET /api/v1/discovery` serves SIMKL's shared trending feed to an authenticated Milo session. The API validates and bounds the public feed, caches it in process memory, and can return a marked stale snapshot during a temporary upstream failure. [`GET /api/v1/recommendations`](./recommendations.md) reuses this same cache and ranks its candidates against the current account's library snapshot.

## 1. Overview

Discovery reads the public SIMKL JSON feed at `https://data.simkl.in/discover/trending/today_100.json`; it does not send a SIMKL token or API key to that host. Milo labels the screen “Trending on SIMKL” and “The same public charts for everyone,” and exposes the source update timestamp and stale status from the API response ([`discovery.go:19-25`](../internal/auth/discovery.go:19), [`discovery.go:93-109`](../internal/auth/discovery.go:93), [`discovery_screen.dart:66-83`](../../app/lib/features/discovery/presentation/discovery_screen.dart:66)).

The upstream has `movies`, `tv`, and `anime` arrays. Milo returns those in stable `movie`, `show`, `anime` order, with at most 12 valid unique titles per section. Every returned title carries the canonical SIMKL ID, title, optional year and poster URL, and SIMKL page URL. Invalid item identity or path is skipped; malformed JSON or an oversized feed is rejected ([`discovery.go:199-248`](../internal/auth/discovery.go:199)).

The cache is process-local and shared across authenticated accounts because this is the same public chart for everyone. It is fresh for one hour, revalidated with `If-Modified-Since` after that, and usable as stale fallback through 24 hours from its last successful fetch. Failed requests and rejected upstream responses suppress another fetch for 30 seconds by default or the positive integer `Retry-After` value, capped at five minutes. There is no persistent cache or production configuration knob ([`discovery.go:20-25`](../internal/auth/discovery.go:20), [`discovery.go:137-198`](../internal/auth/discovery.go:137)). This endpoint returns global chart order; the separate recommendations endpoint ranks the bounded candidates using only the authenticated account's current library snapshot ([`recommendations.md`](./recommendations.md)).

## 2. Files

| File | Relevant lines | Purpose |
|---|---:|---|
| `api/cmd/api.go` | 69-70 | Registers authenticated discovery and recommendations routes. |
| `api/internal/auth/handler.go` | 36-40, 55-57 | Holds one synchronized process-local snapshot and initializes its state. |
| `api/internal/auth/discovery.go` | 1-284 | Authenticated handler, bounded HTTP client, conditional fetch/cache, response mapping, and validation. |
| `api/internal/auth/discovery_test.go` | 1-78 | Unit coverage for section normalization, bounds, malformed JSON, oversized bodies, and redirect rejection. |
| `api/internal/auth/discovery_integration_test.go` | 1-122 | PostgreSQL-backed auth, cache, 304, stale fallback, cooldown, and credential-isolation checks against a local HTTPS feed. |
| `api/test/instance/main.go` | 48-54, 114 | Integration-only discovery origin wiring and fixture route setup. |

## 3. Key flows

### Authenticated read and cache

1. `GET /api/v1/discovery` enters `Handler.Discovery`; `beginCachedLibrarySession` validates the live Milo session and active account under database locks. This cached read does not call the SIMKL identity endpoint or decrypt stored provider credentials ([`discovery.go:93-101`](../internal/auth/discovery.go:93), [`library.go:419-495`](../internal/auth/library.go:203)).
2. The handler commits the read transaction before calling the feed, then writes the shared snapshot or `503 discovery_unavailable` ([`discovery.go:93-109`](../internal/auth/discovery.go:93)).
3. Under one mutex, `discoverySnapshot` serves a snapshot fetched within the last hour, otherwise observes the retry window or issues one conditional GET. The HTTP client has a five-second timeout, requires TLS 1.2+, disables proxies and redirects, and sends `Accept` plus a Milo user agent but no credentials ([`discovery.go:77-91`](../internal/auth/discovery.go:77), [`discovery.go:112-169`](../internal/auth/discovery.go:112)).
4. `200` requires a body no larger than 4 MiB, valid JSON, no section over 100 source rows, and a parseable `Last-Modified`. A `304` reuses the prior snapshot and resets its successful-fetch age. The response uses the source `Last-Modified` timestamp in UTC; `stale` is true only for a fallback snapshot ([`discovery.go:135-178`](../internal/auth/discovery.go:135)).

```text
app -> Milo session validation -> process cache / conditional HTTPS GET -> bounded normalized DTO
                                                        `-> stale DTO or 503 when no usable snapshot
```

### Upstream mapping and unavailable feed

`decodeDiscoveryFeed` rejects malformed or over-100-item source sections. Mapping preserves source order, skips invalid/duplicate entries, and stops after 12 accepted items per section. IDs must be positive canonical decimal integers; title is trimmed and limited to 512 bytes; item paths must be relative and match the media path plus ID. Poster paths are accepted only in the expected key form before Milo constructs the fixed SIMKL CDN URL ([`discovery.go:199-271`](../internal/auth/discovery.go:199)).

An upstream non-success HTTP response, transport error, oversized or malformed response, or missing/invalid `Last-Modified` sets a retry time. The default is 30 seconds; a positive integer `Retry-After` overrides it up to five minutes. If the last good snapshot is no more than 24 hours old, the API returns it with `stale=true`; otherwise it returns HTTP 503 `discovery_unavailable`. During the retry window, it returns a usable stale snapshot without another provider request, or 503 if it has no snapshot ([`discovery.go:117-124`](../internal/auth/discovery.go:117), [`discovery.go:137-198`](../internal/auth/discovery.go:137)).

## 4. Key types

| Type | Fields | Meaning |
|---|---|---|
| `discoveryResponse` | `source`, `updated_at`, `stale`, `sections` | API envelope; source is `SIMKL`, timestamp is UTC `Last-Modified`, and stale indicates fallback. |
| `discoverySection` | `type`, `items` | One normalized media group: `movie`, `show`, or `anime`. |
| `discoveryItem` | `id`, `type`, `title`, `year`, `poster`, `url` | Public catalog identity and display metadata; year/poster may be null. |
| `discoveryState` | client, feed URL, sections, source/fetch/retry times, snapshot flag | One in-memory shared cache and conditional request state. |
| `discoveryFeed` / `discoveryFeedItem` | upstream section arrays and raw SIMKL fields | Decode-only shape, normalized before returning to the app. |

## 5. Function reference

### `api/internal/auth/discovery.go`

| Function | Signature | What it does | Errors | Called by |
|---|---|---|---|---|
| `newDiscoveryState` | `() discoveryState` | Creates the fixed-timeout HTTPS client and official feed URL. | None. | `NewHandler` in `handler.go:55-57` |
| `(*Handler).Discovery` | `(w http.ResponseWriter, r *http.Request)` | Authenticates the local Milo session and active membership under account/session locks, commits the read transaction, loads the public shared snapshot, and writes JSON. It does not revalidate the SIMKL grant for this cached GET. | Session errors; `503 discovery_unavailable` if no usable feed exists or the transaction cannot commit. | `api/cmd/api.go:69` |
| `(*Handler).discoverySnapshot` | `(ctx context.Context) (discoveryResponse, error)` | Serializes cache access, serves fresh state, performs conditional GET, validates response bounds, updates cache, or returns stale state. | Transport, status, body, timestamp, and decode failures when no stale snapshot is eligible. | `Discovery` |
| `(*discoveryState).response` | `(stale bool) discoveryResponse` | Returns copied section/item slices with the cache source timestamp in UTC. | None. | `discoverySnapshot`, `staleOrError` |
| `(*discoveryState).staleOrError` | `(now time.Time, cause error) (discoveryResponse, error)` | Uses the last successful snapshot through its 24-hour stale horizon or passes through the cause. | Original cause after stale horizon/no snapshot. | `discoverySnapshot` |
| `(*discoveryState).noteRetry` | `(header string, now time.Time)` | Sets default 30-second failure suppression or positive integer `Retry-After` clamped to five minutes. | None. | Upstream failure paths in `discoverySnapshot` |
| `decodeDiscoveryFeed` | `(body []byte) ([]discoverySection, error)` | Decodes and caps source arrays, then returns the fixed movie/show/anime sections. | Malformed JSON or any source array over 100. | `discoverySnapshot` |
| `mapDiscoveryItems` | `(mediaType, pathType string, rows []discoveryFeedItem) []discoveryItem` | Validates, deduplicates, maps and caps one section at 12 accepted items. | Invalid rows are skipped. | `decodeDiscoveryFeed` |
| `parseDiscoveryID` | `(raw json.RawMessage) (string, bool)` | Accepts a positive canonical decimal SIMKL ID. | Invalid IDs return `false`. | `mapDiscoveryItems` |
| `validDiscoveryURL` | `(raw, pathType, id string) bool` | Checks the relative SIMKL path matches the expected type and exact ID. | Invalid paths return `false`. | `mapDiscoveryItems` |

### Test-only fixture wiring

`ConfigureDiscoveryForTest(h *Handler, origin string) error` is compiled only with the `integration` build tag. It changes the feed origin to a validated bare HTTPS fixture host and reuses the fixture's trusted TLS client; it is not production configuration ([`test_provider.go:59-73`](../internal/auth/test_provider.go:59)).

## 6. Dependencies

- Internal: the local cached-session lock helper and JSON/error response helpers in `internal/auth`; `api/cmd/api.go` route registration.
- External: standard-library HTTP, JSON, TLS, URL, regex and time packages only.
- Persistence: none. The feed cache is in process memory; it is cleared on process restart.
- Upstream: SIMKL public trending JSON and SIMKL poster CDN URLs constructed from validated relative poster keys. No user library, token, or SIMKL API key is sent with discovery requests.

## 7. Gotchas & design decisions

- **Global candidate feed.** The same process cache is shared by all accounts. `/api/v1/discovery` returns SIMKL trending order; the separate recommendations route ranks these bounded candidates in memory using only the authenticated account's library snapshot. The shared feed itself contains no library data.
- **Local session check.** A live Milo session and active membership are checked and locked on every cached GET. The endpoint remains usable when SIMKL identity validation is unavailable; the explicit session-validation route and upstream-dependent operations retain provider checks. Member revocation and logout immediately fence later cached reads ([`library.go:419-495`](../internal/auth/library.go:203), [`handler.go:834-852`](../internal/auth/handler.go:834)).
- **Attribution and recency.** The app's visible heading is “Trending on SIMKL”; the update time and stale banner are shown from the API response ([`discovery_screen.dart:66-82`](../../app/lib/features/discovery/presentation/discovery_screen.dart:66)). The detail screen is an internal path to the existing title and Watchlist actions ([`discovery_screen.dart:96-117`](../../app/lib/features/discovery/presentation/discovery_screen.dart:96)).
- **Bounded upstream work.** One mutex prevents concurrent cache misses from fanning out. A fixed client timeout, no redirects/proxy, 4 MiB body cap, 100-row per-section source cap, and 12 accepted cards per section bound the work ([`discovery.go:20-25`](../internal/auth/discovery.go:20), [`discovery.go:77-91`](../internal/auth/discovery.go:77), [`discovery.go:112-160`](../internal/auth/discovery.go:112)).
- **Conditional refresh.** The API sends the last source `Last-Modified` as `If-Modified-Since`; a valid `304` refreshes the local fetch age without changing the displayed source timestamp ([`discovery.go:131-141`](../internal/auth/discovery.go:131)).
- **Failure does not block the screen when stale data is usable.** The app shows “Showing the last available SIMKL charts.” for a stale response and offers “Try again” when the initial request is unavailable. Retry explicitly invalidates the local request; it does not cause a polling loop ([`discovery_screen.dart:31-58`](../../app/lib/features/discovery/presentation/discovery_screen.dart:31), [`discovery_screen.dart:78-82`](../../app/lib/features/discovery/presentation/discovery_screen.dart:78)).
- **No persistent cache or knobs.** Cache entries disappear when the API process restarts. Freshness, stale horizon, timeout, and bounds are source constants; no environment variables configure them.

## 8. Tests

- `TestDecodeDiscoveryFeedBoundsAndMapsSections` checks ordering, the 12-item cap, normalized identities, and optional artwork handling ([`discovery_test.go:10-30`](../internal/auth/discovery_test.go:10)).
- `TestDecodeDiscoveryFeedRejectsOversizedOrMalformedShape` checks missing/null media arrays and malformed JSON. The decoder also rejects source arrays over 100 rows ([`discovery_test.go:36-50`](../internal/auth/discovery_test.go:36), [`discovery.go:201-216`](../internal/auth/discovery.go:201)).
- `TestDiscoveryFetchBoundsBodyAndRejectsRedirect` checks the upstream body cap and redirect rejection ([`discovery_test.go:53-78`](../internal/auth/discovery_test.go:53)).
- `TestDiscoveryPostgresCacheAndStaleFallback` checks authentication-bound successful reads, no credential leakage, cache hit, conditional 304, stale response, and cooldown request suppression ([`discovery_integration_test.go:16-79`](../internal/auth/discovery_integration_test.go:16)).
- `TestDiscoveryPostgresInitialUnavailableAndAuth` checks unauthorized access and 503 when no successful snapshot exists ([`discovery_integration_test.go:81-100`](../internal/auth/discovery_integration_test.go:81)).
- Run unit tests from `api/` with `go test ./internal/auth`; run PostgreSQL cases with `MILO_TEST_DATABASE_URL=<disposable PostgreSQL URL> go test -tags=integration ./internal/auth -run Discovery -count=1`.
- The local simulator self-check is `python3 -m unittest discover -s test/fixtures/simkl -p 'test_*.py'`. The Android fixture journey can enable `MILO_TEST_DISCOVERY=true` in its private Dart-defines file; it checks the source heading, timestamp, section, title-details path, and existing Watchlist write, using a fresh simulator and disposable PostgreSQL database per run ([`simkl_sign_in_test.dart:34-43`](../../app/integration_test/simkl_sign_in_test.dart:34), [`simkl_sign_in_test.dart:649-674`](../../app/integration_test/simkl_sign_in_test.dart:649), [`app/README.md`](../../app/README.md)).

Local fixtures verify the modeled feed and failure behaviors. They do not establish live SIMKL feed availability or production CDN compatibility.
