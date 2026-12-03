# Recommendations — bounded, account-aware ranking of SIMKL Trending

> `GET /api/v1/recommendations` ranks candidates from the shared SIMKL Trending feed against the authenticated account's existing library snapshot. It returns a short explanation and explicit source/library freshness fields. It does not call a recommendation provider, use an LLM, or retain a taste profile.
> Status: active authenticated route registered in `api/cmd/api.go`.

## 1. Overview

Recommendations reuse the public candidate set and process-local cache described in [discovery.md](./discovery.md). The request reads the current account's PostgreSQL library projection and sync timestamps together, derives library freshness from that snapshot, commits the read transaction, then obtains the shared discovery snapshot. It does not reread the sync row. This keeps account-specific signals private while avoiding a separate provider request or recommendation cache ([`recommendations.go:27-50`](../internal/auth/recommendations.go:27), [`library.go:435-458`](../internal/auth/library.go:435), [`discovery.go:112-180`](../internal/auth/discovery.go:112)).

The initial ranker is intentionally simple and deterministic. For each media type it counts library rows whose status is `completed` or `watching`; candidates of types with larger counts sort first, while equal scores retain SIMKL chart order. Candidates already present in the user's library are excluded by the exact type and SIMKL ID, regardless of status. The response explains the count behind each positive score ([`recommendations.go:59-103`](../internal/auth/recommendations.go:59)).

When there are no `completed` or `watching` rows, `cold_start` is true. The API cycles through the chart sections in their original order to keep movie, show, and anime candidates mixed, excludes titles already in the library, and labels each result as a trending pick to get started ([`recommendations.go:68-71`](../internal/auth/recommendations.go:68), [`recommendations.go:105-141`](../internal/auth/recommendations.go:105)). This is a transparent chart-based fallback, not a claim that Milo has inferred a person's taste.

## 2. Files

| File | Lines | Purpose |
|---|---:|---|
| `api/internal/auth/recommendations.go` | 157 | Authenticated account snapshot read, freshness calculation, ranking and response DTO. |
| `api/internal/auth/recommendations_test.go` | 72 | Deterministic ranking, typed-ID exclusion, cold-start mix and explanation checks. |
| `api/internal/auth/recommendations_integration_test.go` | 120 | PostgreSQL account isolation, freshness, cold-start, empty-candidate and cache-use checks. |
| `api/cmd/api.go` | 95 | Registers `GET /api/v1/recommendations` alongside discovery. |

## 3. Key flows

### Authenticated recommendation request

```text
app -> GET /api/v1/recommendations + Milo session
    -> beginCachedLibrarySession validates the Milo session and active account under locks
    -> read this account's library rows and sync timestamps; derive freshness
    -> commit account read transaction
    -> shared discoverySnapshot (fresh cache / conditional fetch / stale fallback)
    -> rank at most the bounded chart candidates and return JSON
```

The handler returns the existing session/auth error for an invalid, expired, or revoked local session. It does not call SIMKL identity validation or decrypt provider credentials for this cached read. A library read/commit failure or unavailable discovery feed returns `503 recommendations_unavailable`. It does not return a partially personalized response when it cannot read the account snapshot or obtain any usable chart snapshot ([`recommendations.go:27-50`](../internal/auth/recommendations.go:27), [`library.go:419-495`](../internal/auth/library.go:203)).

### Ranking and explanation

The library is reduced to three counts and a set of exact typed IDs. Candidates are already bounded and normalized by Discovery (at most 12 per media section); ranking keeps at most 12 total. Stable sorting means equal category scores preserve upstream section/item order. Reasons are generated from the same counts used for ranking ([`recommendations.go:59-103`](../internal/auth/recommendations.go:59), [`discovery.go:201-271`](../internal/auth/discovery.go:201)).

## 4. Key types and response

`recommendationsResponse` contains `source`, UTC `updated_at`, chart `stale`, nullable UTC `library_updated_at`, `library_stale`, `cold_start`, and `items`. Each item has the Discovery title fields (`id`, `type`, `title`, optional `year` and `poster`, `url`) plus a nonempty `reason` ([`recommendations.go:13-26`](../internal/auth/recommendations.go:13)).

Example:

```json
{
  "source": "SIMKL",
  "updated_at": "2026-12-01T09:00:00Z",
  "stale": false,
  "library_updated_at": "2026-12-01T08:45:00Z",
  "library_stale": false,
  "cold_start": false,
  "items": [
    {
      "id": "12345",
      "type": "anime",
      "title": "Example",
      "year": 2025,
      "poster": null,
      "url": "https://simkl.com/anime/12345/example",
      "reason": "Based on 4 completed or currently watching anime titles."
    }
  ]
}
```

`library_updated_at` is the last successful library sync time, or `null` if none exists. `library_stale` is true when there has been no successful sync, a newer sync attempt failed, or the library retry deadline is still in the future. It is not an age-based expiry: an old successful snapshot with no newer failure is reported as not stale. `stale` independently marks use of the Discovery cache's stale fallback ([`recommendations.go:40-55`](../internal/auth/recommendations.go:40), [`discovery.go:117-187`](../internal/auth/discovery.go:117)).

| Type | Fields | Meaning |
|---|---|---|
| `recommendationsResponse` | `Source`, `UpdatedAt`, `Stale`, `LibraryUpdatedAt`, `LibraryStale`, `ColdStart`, `Items` | JSON envelope combining chart freshness, account-library freshness, cold-start state and ranked candidates. |
| `recommendationItem` | embedded `discoveryItem`, `Reason` | One public chart title and the deterministic reason shown to the user. |

## 5. Function reference

| Function | Signature | What it does | Errors | Called by |
|---|---|---|---|---|
| `(*Handler).Recommendations` | `(w http.ResponseWriter, r *http.Request)` | Authenticates the local Milo session and active membership under account/session locks, reads the account library and sync metadata, derives freshness from that snapshot, commits the read transaction, loads the shared feed, and writes the response. It does not revalidate the SIMKL grant for this cached GET or reread sync metadata. | Existing session errors; HTTP 503 `recommendations_unavailable` for database or unusable-feed failures. | `api/cmd/api.go:70` |
| `rankRecommendations` | `(discovery discoveryResponse, library []libraryItem, libraryUpdatedAt *time.Time, libraryStale bool) recommendationsResponse` | Builds the typed exclusion set and media-type counts, ranks regular candidates or applies cold-start interleaving, and returns the response. | None. | `(*Handler).Recommendations` |
| `coldStartRecommendations` | `(sections []discoverySection, excluded map[string]struct{}) []recommendationItem` | Interleaves eligible chart rows by source section until the response limit is reached. | None. | `rankRecommendations` |
| `recommendationReason` | `(mediaType string, count int) string` | Produces the positive-count explanation with singular `title` for a count of one, or the generic trending reason when the count is zero. | None. | `rankRecommendations` |

## 6. Ranking signals and limits

- Signals used: counts of `completed` and `watching` library rows for each of `movie`, `show`, and `anime` ([`recommendations.go:59-68`](../internal/auth/recommendations.go:59)).
- Eligibility: any exact typed SIMKL ID already in the library is excluded, including rows in other statuses. The type is part of identity, so the same numeric ID in a different media category is not treated as a collision ([`recommendations.go:61-64`](../internal/auth/recommendations.go:61), [`recommendations.go:79-88`](../internal/auth/recommendations.go:79)).
- Ordering: descending count by candidate media type; stable SIMKL chart order for ties. The API returns at most 12 items from the bounded Discovery snapshot ([`recommendations.go:11`](../internal/auth/recommendations.go:11), [`recommendations.go:77-96`](../internal/auth/recommendations.go:77)).
- Explanation: positive counts are repeated in the reason string, with singular `title` for a count of one and plural `titles` otherwise. A candidate from a category with no positive count says “A trending SIMKL pick.” Cold-start entries say “A trending pick to get you started” ([`recommendations.go:141-161`](../internal/auth/recommendations.go:141)).
- Cold start: zero total positive counts triggers round-robin chart ordering across the available media sections. Existing library entries are still excluded ([`recommendations.go:105-141`](../internal/auth/recommendations.go:105)).

Ratings, genres, title similarity, custom lists, long-term taste memory and external model processing are not used. There is no recommendation-specific environment setting, database table, or provider call.

## 7. Privacy and dependencies

- The Milo session identifies one SIMKL account. The handler reads only that account's `simkl_library_items` and `simkl_library_sync` rows through the locally validated, account-locked session path; it does not need provider tokens for cached reads ([`recommendations.go:28-45`](../internal/auth/recommendations.go:28), [`library.go:419-495`](../internal/auth/library.go:203)).
- The account transaction is committed before Discovery is loaded. The Discovery cache is shared process-local chart data and contains no library data; recommendations and taste counts are computed in the request and are not persisted ([`recommendations.go:45-55`](../internal/auth/recommendations.go:45), [`discovery.go:51-59`](../internal/auth/discovery.go:51)).
- Discovery calls the public feed without account credentials. Recommendation ranking makes no additional SIMKL request and sends no library details to an external provider ([`discovery.go:127-140`](../internal/auth/discovery.go:127), [`recommendations.go:49-56`](../internal/auth/recommendations.go:49)).
- Internal dependencies: session/library helpers and the Discovery snapshot in `internal/auth`; route registration in `api/cmd/api.go`. There is no new schema or migration.

## 8. App behavior and limits

The Library's Discovery screen defaults to **Trending** and offers a separate **Recommendations** tab. **Based on SIMKL charts** opens chart and library timestamps, and the feed shows stale-source and stale-library messages when applicable. Cold start explains that SIMKL picks are shown until enough viewing history is available. Empty and unavailable states are explicit, with **Try again** available after a failed request. Recommendation cards show the title and media type. Tap a card to open its preview and read the ranking reason, then choose **Title details** for the exact typed title and its Watchlist actions. [`discovery_screen.dart`](../../app/lib/features/discovery/presentation/discovery_screen.dart:253), [`discovery_card.dart`](../../app/lib/features/discovery/presentation/discovery_card.dart:32), [`catalog_preview.dart`](../../app/lib/features/catalog/presentation/catalog_preview.dart:143).

This first ranker uses media-type counts as a weak taste signal and SIMKL Trending as its only candidate source. It can miss interests that do not appear in the bounded charts, and category counts do not establish that any individual title is a good match. Local fixture evaluation can verify deterministic behavior and explanations against the seeded inputs; it cannot establish recommendation quality for real people or live SIMKL data.

## 9. Tests

- `TestRankRecommendationsColdStartBalancesTypesAndExcludesTypedIDs` checks cold-start round-robin output, exact typed-ID behavior, stale flags and fallback explanation ([`recommendations_test.go:8-27`](../internal/auth/recommendations_test.go:8)).
- `TestRankRecommendationsUsesPositiveTypeCountsAndStableTies` checks completed/watching counts, stable ties, exclusion across statuses and generated explanations ([`recommendations_test.go:29-60`](../internal/auth/recommendations_test.go:29)).
- `TestRecommendationsPostgresAccountScopedRankingAndColdStart` checks separate show-heavy, anime-heavy and empty accounts, stale sync metadata, typed-ID behavior, empty candidates, no library refresh calls, reuse of the shared feed cache, and 503 when there is no usable feed ([`recommendations_integration_test.go:14-119`](../internal/auth/recommendations_integration_test.go:14)).
- Run focused unit tests from `api/` with `go test ./internal/auth -run Recommendations -count=1`.
- The API worker reports `task test`, `task lint`, `task sqlc:generate`, and `MILO_TEST_DATABASE_URL=<disposable PostgreSQL URL> go test -tags=integration ./... -count=1` passed. These tests use local fixtures and verify deterministic behavior and account isolation, not real-world usefulness or live SIMKL compatibility.

The app worker reports `flutter analyze` and `flutter test` passed. The widget test checks unavailable, cold-start, stale-source/library, explanation and title-detail states ([`widget_test.dart:154-249`](../../app/test/widget_test.dart:154)). The opt-in Android fixture journey (`MILO_TEST_RECOMMENDATIONS`) passed on emulator-5564 using a fresh local SIMKL simulator and disposable PostgreSQL database; it checked a cold account, a member-specific reason, and title-detail handoff ([`simkl_sign_in_test.dart:318-330`](../../app/integration_test/simkl_sign_in_test.dart:318), [`simkl_sign_in_test.dart:585-610`](../../app/integration_test/simkl_sign_in_test.dart:585)). The log is `/var/tmp/milo-app13-integration-r2.log`. This is local fixture evidence only; it does not verify live SIMKL or physical-device behavior.

Live SIMKL compatibility and real-world suggestion usefulness are not established by deterministic local ranking tests. The fixture set covers a few deliberately distinct profiles, not a representative user study or relevance benchmark.
