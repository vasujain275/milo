# Recommendations — bounded, account-aware ranking of SIMKL Trending

> `GET /api/v1/recommendations` uses the shared SIMKL Trending feed and authenticated account snapshot. `RECOMMENDATION_RANKER_ENABLED` defaults off: GET and chat preserve their prior 12-candidate inputs. When enabled, both paths can rank from up to 100 cached candidates per type using runtime, genre and year facts already present in that feed. Discovery's public response remains capped at 12 and omits runtime/genres. Library evidence remains consent-gated in chat, score/evidence stay internal, and no ranker metadata is persisted.
> Status: active authenticated route registered in `api/cmd/api.go`.

## 1. Overview

Recommendations reuse the public candidate set and process-local cache described in [discovery.md](./discovery.md). The GET handler reads the current account's PostgreSQL library projection and sync timestamps together, derives library freshness from that snapshot, commits the read transaction, then obtains the shared discovery snapshot. It does not reread the sync row. This keeps account-specific signals private while avoiding a separate provider request or recommendation cache ([`recommendations.go:27-50`](../internal/auth/recommendations.go:27), [`library.go:435-458`](../internal/auth/library.go:435), [`discovery.go:112-180`](../internal/auth/discovery.go:112)).

The pure `rankCandidates` function accepts candidates, exact typed exclusions, media-type counts, request-local hard constraints, verified facts, and optional taste signals. It filters media type and any requested runtime, genre, or release-year constraints before applying a bounded floating-point score: library counts contribute at most `0.25`, optional genre taste at most `0.60`. A missing fact fails a corresponding hard constraint; non-finite, non-positive, and unsupported taste signals add no score. Stable sorting preserves candidate order for ties, and typed IDs are deduplicated. The enabled GET and chat adapters derive verified runtime, genre, and year facts from the existing SIMKL feed, and pass library counts; neither currently supplies request-local constraints or durable taste-profile signals. No external metadata fetch or persistence is added. GET excludes every typed library ID, while chat applies consent-dependent watched filtering during candidate assembly. Score and evidence remain internal and are not part of either public response DTO ([`ranking.go:18-105`](../internal/auth/ranking.go:18), [`recommendations.go:152`](../internal/auth/recommendations.go:152), [`conversation.go:228`](../internal/auth/conversation.go:228)).

With no positive counts, the ranker interleaves available media types in their first-seen input order. GET sets `cold_start` and explains each candidate as “A trending pick to get you started.” when no positive count evidence exists. When some counts exist, candidates from types without a positive count say “A trending SIMKL pick.” These explanations describe the feed and the evidence Milo has, not an inferred personal preference. Chat does not read the library without consent. Its search results use “A SIMKL search result for your request.” and candidates without ranking evidence use “A title from the available results.” ([`ranking.go:63-69`](../internal/auth/ranking.go:63), [`ranking.go:88-107`](../internal/auth/ranking.go:88), [`recommendations.go:68-85`](../internal/auth/recommendations.go:68), [`conversation.go:207-210`](../internal/auth/conversation.go:207), [`conversation.go:293-314`](../internal/auth/conversation.go:293), [`conversation.go:51-73`](../internal/auth/conversation.go:51)).

## 2. Files

| File | Lines | Purpose |
|---|---:|---|
| `api/internal/auth/recommendations.go` | See linked functions below | Authenticated account snapshot read, freshness calculation, verified discovery-fact mapping, ranking and response DTO. |
| `api/internal/auth/ranking.go` | 204 | Pure typed-ID filtering, verified-fact hard constraints, bounded library/taste scoring, internal evidence/reasons and cold-start ordering. |
| `api/internal/auth/recommendations_test.go` | 236 | Deterministic ranking, typed-ID exclusion, cold-start mix, constraints, optional taste and score-bound checks. |
| `api/internal/auth/recommendations_integration_test.go` | 152 | PostgreSQL account isolation, freshness, cold-start, empty-candidate and cache-use checks. |
| `api/internal/auth/recommendation_eval_test.go` | 248 | Historical synthetic v1 comparison against trending, including first-12 feasibility and deterministic ranking. |
| `api/internal/auth/recommendation_eval_v2_test.go` | 366 | Versioned v2 synthetic evaluation of raw/filtered trending and ranking, cold-start, abstention and violation rates. |
| `api/internal/auth/testdata/recommendation_eval_v1.json` | 2581 | Historical authored synthetic v1 evaluation corpus. |
| `api/internal/auth/testdata/recommendation_eval_v2.json` | 3781 | Independently authored synthetic v2 corpus with frozen relevance judgments and candidate facts. |
| `api/internal/auth/testdata/recommendation_eval_v3.json` | 5452 | Fresh synthetic holdout with independently authored relevance judgments and candidate facts. |
| `api/internal/auth/testdata/catalog_fixture_v1.json` | 7 | Synthetic-only catalog examples with typed SIMKL IDs, source IDs, UTC fetch timestamps and nullable metadata. |
| `api/internal/auth/recommendation_catalog_fixture_test.go` | 51 | Validates fixture provenance, required identity fields, a cross-type ID collision and null metadata. |
| `api/internal/auth/recommendation_catalog_fixture_integration_test.go` | 65 | Exercises a temporary PostgreSQL table for typed identity, upsert, source ID/freshness retention, nulls and bounded reads. |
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

When the flag is enabled, the GET caller reduces the library to counts and exact typed IDs, then passes these separately to the pure ranker. Discovery candidates are flattened in section order. Stable score sorting preserves that order for ties; cold start interleaves media types in their first-seen order. The GET DTO keeps its existing shape and includes `reason`, but does not expose the ranker's `Score` or `Evidence` fields ([`recommendations.go:56-85`](../internal/auth/recommendations.go:56), [`ranking.go:63-105`](../internal/auth/ranking.go:63), [`ranking.go:164-197`](../internal/auth/ranking.go:164), [`discovery.go:201-271`](../internal/auth/discovery.go:201)).

Chat assembles SIMKL search and discovery candidates, applies its own typed deduplication and consent-dependent watched-title handling, then—only when `RECOMMENDATION_RANKER_ENABLED=true`—reorders non-action candidates with the shared ranker. The default-off path retains the original assembled order. Server-owned action offers stay ahead of discovery candidates in either mode. Library projection reads and count derivation happen only when `library_consent=true`; the account transaction is committed before discovery or model work. Without consent, chat does not read library data or derive watched filtering from it, and no response may claim personal library evidence. With consent, filtering and enabled-ranker signals are based only on the authenticated account projection ([`conversation.go:51-73`](../internal/auth/conversation.go:51), [`conversation.go:112-153`](../internal/auth/conversation.go:112), [`conversation.go:220-237`](../internal/auth/conversation.go:220), [`conversation.go:293-312`](../internal/auth/conversation.go:293), [`config.go:26`](../internal/auth/config.go:26)).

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
| `rankRecommendationsWithCounts` | `(discovery discoveryResponse, excluded map[string]struct{}, counts map[string]int, libraryUpdatedAt *time.Time, libraryStale bool) recommendationsResponse` | Flattens the cached candidate pool, maps runtime/genres/year to typed verified facts, delegates ranking to `rankCandidates`, and maps results into the unchanged response DTO. | None. | `rankRecommendations`, `Handler.runConversation` |
| `discoveryFacts` | `(candidates []discoveryItem) map[string]verifiedCandidateFacts` | Maps private Discovery metadata to facts keyed by exact `type:id`. | None. | `rankRecommendationsWithCounts` |
| `recommendationReason` | `(mediaType string, count int) string` | Produces an explanation naming the number of completed/currently-watching titles for a positive count. | None. | `rankCandidates` in `ranking.go` |

### `api/internal/auth/ranking.go`

| Function / type | Signature / fields | What it does | Errors | Called by |
|---|---|---|---|---|
| `rankingRequest` | `Candidates []discoveryItem`, `Excluded map[string]struct{}`, `TypeCounts map[string]int`, `Constraints rankingConstraints`, `Facts map[string]verifiedCandidateFacts`, `Taste []tasteSignal` | Supplies candidates, exact `type:id` exclusions, account type counts, request-local hard constraints, verified candidate facts and optional taste signals. | None. | GET and conversation callers |
| `rankingConstraints` | `MediaType`, `MaxRuntime`, `RequiredGenre`, `ReleaseFrom`, `ReleaseTo` | Holds transient session constraints independently from any durable taste. | None. | `rankCandidates` |
| `verifiedCandidateFacts` | `RuntimeMinutes`, `Genres`, `ReleaseYear` | Holds facts parsed from the existing SIMKL feed; nil means unknown. | None. | `rankCandidates`, `satisfiesHardConstraints`, `tasteMatchScore` |
| `tasteSignal` | `Kind`, `Value`, `Weight` | Optional request-local preference signal. The ranker currently accepts genre signals; it does not load or persist a taste profile. | None. | `rankCandidates` |
| `rankingEvidence` | `Kind string`, `Value int` | Internal evidence: `library_type_count` for a positive media-type count or `genre_preference_match` for a verified genre taste match. Production GET and conversation adapters currently pass counts only. Not serialized. | None. | `rankCandidates` |
| `rankedCandidate` | `Item discoveryItem`, `Score float64`, `Evidence []rankingEvidence`, `Reason string` | Internal ranked result; not serialized as an API object. | None. | GET and conversation callers |
| `rankCandidates` | `(req rankingRequest) []rankedCandidate` | Deduplicates typed IDs, filters exclusions and hard constraints, adds bounded library-type and optional taste scores, preserves stable ties, and uses round-robin ordering at cold start. | None. | `rankRecommendationsWithCounts`, `rankConversationCandidates` |
| `satisfiesHardConstraints` | `(facts verifiedCandidateFacts, constraints rankingConstraints) bool` | Rejects candidates that violate a requested media type, runtime, genre or release-year range. A missing required fact fails the constraint. Genre comparison trims whitespace and ignores case. | None. | `rankCandidates` |
| `tasteMatchScore` | `(facts verifiedCandidateFacts, signals []tasteSignal) float64` | Adds a bounded soft score for matching genre signals. Invalid, non-finite, non-positive, or unsupported signals are ignored. | None. | `rankCandidates` |
| `roundRobinCandidates` | `(candidates []discoveryItem, excluded map[string]struct{}) []discoveryItem` | Deduplicates and interleaves the candidate media types by their first appearance. | None. | `rankCandidates` |

## 6. Ranking signals and limits

- Request-local ranking inputs support hard media type, maximum runtime, required genre and release-year bounds. The ranker checks hard constraints before scoring. A requested runtime, genre or release-year fact that is absent is unknown and fails that constraint; no metadata value is inferred ([`ranking.go:17-41`](../internal/auth/ranking.go:17), [`ranking.go:104-144`](../internal/auth/ranking.go:104)).
- Score bounds are centralized: completed/currently-watching counts contribute at most `0.25` (`0.025` per count, capped at ten); optional taste contributes at most `0.60`; therefore the internal total is at most `0.85`. Stable candidate input order breaks equal scores ([`ranking.go:9-16`](../internal/auth/ranking.go:9), [`ranking.go:78-102`](../internal/auth/ranking.go:78)).
- Optional taste currently supports genre matches from verified candidate genre facts. A signal weight must be finite and positive; each weight is capped at `1.0`, matching signals accumulate to `1.0`, and the resulting taste contribution is capped at `0.60`. NaN, positive/negative infinity, non-positive weights, and unsupported signal kinds contribute zero ([`ranking.go:107-128`](../internal/auth/ranking.go:107)). The pure ranker accepts these signals, but no production taste-profile adapter exists in this slice.
- When enabled, the shared ranker receives counts of `completed` and `watching` rows for each of `movie`, `show`, and `anime`; GET's default-off legacy path also uses these counts for its original type-count ordering ([`recommendations.go:59-68`](../internal/auth/recommendations.go:59), [`conversation.go:51-73`](../internal/auth/conversation.go:51)). Chat reads account library data only when `library_consent=true`; without consent, the library is not loaded and the ranker is not given library counts. Optional taste signals are not a substitute for that consent.
- Eligibility: any exact typed SIMKL ID already in the library is excluded, including rows in other statuses. The type is part of identity, so the same numeric ID in a different media category is not treated as a collision ([`recommendations.go:61-64`](../internal/auth/recommendations.go:61), [`recommendations.go:79-88`](../internal/auth/recommendations.go:79)).
- Candidate pool and ordering: the shared Discovery cache keeps up to 100 valid candidates per media type. With the flag enabled, GET/chat rank from that pool and return at most 12 results, allowing exclusion of watched titles among the additional candidates. With the flag off, both use the historical 12-per-type input. Enabled ordering is descending internal score with stable SIMKL chart order for ties; current production calls provide library counts but no taste signals or hard constraints, so scores are still driven by counts. Runtime/genre/year facts are available to the pure ranker's constraints, but no user-provided constraint adapter exists in this slice ([`discovery.go:225`](../internal/auth/discovery.go:225), [`recommendations.go:152`](../internal/auth/recommendations.go:152), [`recommendations.go:53`](../internal/auth/recommendations.go:53)).
- Explanation: GET retains its legacy-compatible `reason` field. A positive type count is named in the reason; zero-count candidates say “A trending SIMKL pick.” When all counts are zero, every item says “A trending pick to get you started.” Chat cards use a reason attached by the server from the candidate source or selected ranking evidence. The model-authored reason is ignored, and candidates with no evidence receive a generic available-results explanation. Library counts are used only after `library_consent=true`; no private title or preference text appears in the reason. Internal score and evidence are not returned by either DTO ([`ranking.go:88-107`](../internal/auth/ranking.go:88), [`recommendations.go:75-85`](../internal/auth/recommendations.go:75), [`conversation.go:207-210`](../internal/auth/conversation.go:207), [`conversation.go:293-314`](../internal/auth/conversation.go:293), [`service.go:279-295`](../internal/conversation/service.go:279)).
- Cold start: zero total counts triggers round-robin ordering across media types in first-seen candidate order. GET excludes every exact typed library ID before ordering in either mode ([`ranking.go:63-69`](../internal/auth/ranking.go:63), [`ranking.go:164-197`](../internal/auth/ranking.go:164), [`recommendations.go:56-65`](../internal/auth/recommendations.go:56), [`recommendations.go:64-88`](../internal/auth/recommendations.go:64)).

Production candidate discovery still uses only the existing SIMKL Trending request. The feed's runtime, genres and year are validated into private facts in the process-local cache; no detail endpoint, external provider, migration, or durable metadata storage is added. Unsupported runtime values stay unknown, and the feed does not establish episode-specific runtime semantics for shows/anime. No user constraint or taste-profile adapter uses these facts yet, so current ordering remains driven by library counts and the larger candidate pool. Ratings, title similarity, custom lists, persistent taste memory and external model processing are not used. `RECOMMENDATION_RANKER_ENABLED` defaults to false and controls whether the wider-pool ranker is used. Keep it disabled in release configuration until the evaluation report's gate passes: at least 0.80 all-scenario top-1 relevance, at least 0.10 absolute lift over raw trending, zero hard-constraint violations, deterministic output, and evidence-backed reasons. The authored synthetic v3 first-12 holdout remains below the absolute relevance threshold; the separately labeled one-snapshot live-feed diagnostic is not an end-to-end or human-quality gate ([evaluation report](../../docs/RECOMMENDATION_EVALUATION.md)).

## 7. Privacy and dependencies

- The GET handler reads only that account's `simkl_library_items` and `simkl_library_sync` rows through the locally validated, account-locked session path; it does not need provider tokens for cached reads. Chat uses the library only when the request includes `library_consent=true`; that read derives coarse completed/currently-watching type counts and is committed before external calls ([`recommendations.go:27-50`](../internal/auth/recommendations.go:27), [`conversation.go:49-73`](../internal/auth/conversation.go:49)).
- The account transaction is committed before Discovery is loaded or conversation runs. Discovery cache contains shared chart data, while exclusions/counts are request-local and are not persisted ([`recommendations.go:45-55`](../internal/auth/recommendations.go:45), [`conversation.go:65-73`](../internal/auth/conversation.go:65), [`discovery.go:51-59`](../internal/auth/discovery.go:51)).
- Discovery calls the public feed without account credentials. Recommendation ranking makes no additional SIMKL request and sends no library details to an external provider ([`discovery.go:127-140`](../internal/auth/discovery.go:127), [`recommendations.go:49-56`](../internal/auth/recommendations.go:49)).
- Internal dependencies: session/library helpers and the Discovery snapshot in `internal/auth`; route registration in `api/cmd/api.go`. There is no new schema or migration.

## 8. App behavior and limits

The Library's Discovery screen defaults to **Trending** and offers a separate **Recommendations** tab. **Based on SIMKL charts** opens chart and library timestamps, and the feed shows stale-source and stale-library messages when applicable. Cold start explains that SIMKL picks are shown until enough viewing history is available. Empty and unavailable states are explicit, with **Try again** available after a failed request. Recommendation cards show the title and media type. Tap a card to open its preview and read the ranking reason, then choose **Title details** for the exact typed title and its Watchlist actions. [`discovery_screen.dart`](../../app/lib/features/discovery/presentation/discovery_screen.dart:253), [`discovery_card.dart`](../../app/lib/features/discovery/presentation/discovery_card.dart:32), [`catalog_preview.dart`](../../app/lib/features/catalog/presentation/catalog_preview.dart:143).

`RECOMMENDATION_RANKER_ENABLED` controls whether production adapters use the shared ranker. Its default is off, preserving the prior GET type-count sort (or cold-start round-robin when there are no completed/watching counts) and prior chat candidate order. When enabled, GET and chat share the ranker, with library signals used only from the authenticated account; chat library reads and watched-title filtering still require `library_consent=true`. Startup reports only the boolean mode. The switch adds no schema, does not alter readiness, and uses the existing Discovery and catalog caches. Keep it off until the release gate passes: at least 0.80 all-scenario top-1 relevance, at least 0.10 lift over raw trending, zero hard-constraint violations, deterministic output, and evidence-backed reasons. The v3 first-12 relevance ceiling is currently 0.571, so that holdout cannot pass the 0.80 threshold. The ranker can miss interests absent from bounded charts, and category counts do not establish that any individual title is a good match. Synthetic evaluation cannot establish recommendation quality for real people or live SIMKL data. See [the evaluation report](../../docs/RECOMMENDATION_EVALUATION.md) for measured results and limits.

Production recommendations may use runtime, genres and year already present in the existing SIMKL Trending feed for internal ranking facts. The public response does not expose runtime/genres, and this decision does not authorize a new detail fetch or durable catalog storage. See the [catalog source decision](../../docs/RECOMMENDATION_CATALOG.md) for the bounded source decision and evidence required for any broader catalog integration.

## 9. Tests

- `TestRankRecommendationsColdStartBalancesTypesAndExcludesTypedIDs` checks cold-start round-robin output, exact typed-ID behavior, stale flags and fallback explanation ([`recommendations_test.go:10-28`](../internal/auth/recommendations_test.go:10)).
- `TestRankConversationCandidatesUsesConsentSignalsAndKeepsActionFirst` checks conversation ordering from consented counts and preserves action-offer priority ([`recommendations_test.go:31-41`](../internal/auth/recommendations_test.go:31)).
- `TestRankRecommendationsUsesPositiveTypeCountsAndStableTies` checks completed/watching counts and stable ties; `TestRankCandidatesUsesTypedExclusionsAndEvidence` checks typed filtering and internal score evidence ([`recommendations_test.go:43-99`](../internal/auth/recommendations_test.go:43)).
- `TestRankerUsesWiderCandidatePoolOnlyWhenEnabled` verifies the opt-in ranker can reach the 13th candidate after excluding the first 12 library IDs, while rollback remains capped to the prior 12. `TestDiscoveryFactsKeepTypedIdentityAndVerifiedMetadata` checks exact typed fact mapping and that missing facts fail hard constraints ([`recommendations_test.go:78-125`](../internal/auth/recommendations_test.go:78)).
- `TestRecommendationsPostgresAccountScopedRankingAndColdStart` checks separate show-heavy, anime-heavy and empty accounts, stale sync metadata, typed-ID behavior, empty candidates, no library refresh calls, reuse of the shared feed cache, and 503 when there is no usable feed ([`recommendations_integration_test.go:15-119`](../internal/auth/recommendations_integration_test.go:15)). `TestRecommendationsPostgresRankerFlagModes` checks the legacy baseline and opt-in shared ranker on the GET handler; `TestConversationPostgresRankerFlagOrderingAndLibraryConsent` checks the chat baseline, opt-in ordering, and consent boundary ([`recommendations_integration_test.go:114-144`](../internal/auth/recommendations_integration_test.go:114), [`conversation_integration_test.go:127-203`](../internal/auth/conversation_integration_test.go:127)).
- `TestRecommendationCatalogFixtureTypedIdentity` checks that all rows are synthetic, carry a typed identity, source ID and fetch time, and preserve nullable fields; its fixture deliberately reuses numeric ID `101` across movie and show ([`recommendation_catalog_fixture_test.go:25-50`](../internal/auth/recommendation_catalog_fixture_test.go:25), [`catalog_fixture_v1.json:1-6`](../internal/auth/testdata/catalog_fixture_v1.json:1)).
- `TestRecommendationCatalogFixturePostgres` creates only a session-scoped TEMP table, then checks composite typed identity, upserted `source_id` and `fetched_at`, null metadata, the last row remaining readable when a simulated source failure skips an update, and a bounded read ([`recommendation_catalog_fixture_integration_test.go:11-64`](../internal/auth/recommendation_catalog_fixture_integration_test.go:11)). It does not create a migration or persistent production table.
- `TestRecommendationEvaluationCorpus` preserves the historical v1 baseline and reports top-1, NDCG@5, first-12 feasibility, and hard-constraint violation counts for the shared ranker ([`recommendation_eval_test.go:43-195`](../internal/auth/recommendation_eval_test.go:43)). Its original corpus remains unchanged.
- `TestRecommendationEvaluationCorpusV2` and `TestRecommendationEvaluationCorpusV3` compare raw trending, filtered trending, and ranking on identical bounded candidate sets. They check deterministic output, relevance, cold-start, abstention and hard-constraint violations. The active synthetic corpus, label protocol, measured result and gate status are maintained in the [recommendation evaluation report](../../docs/RECOMMENDATION_EVALUATION.md); synthetic results do not measure live provider behavior or real user outcomes ([`recommendation_eval_v2_test.go:65-73`](../internal/auth/recommendation_eval_v2_test.go:65)).
- Reproduce the offline evaluation from `api/` with `go test ./internal/auth -run '^TestRecommendationEvaluationCorpus' -count=1 -v`. It exercises a synthetic fixture only.
- Reproduce the fixture checks from `api/` with `go test ./internal/auth -run '^TestRecommendationCatalogFixtureTypedIdentity$' -count=1` and `MILO_TEST_DATABASE_URL="$DISPOSABLE_POSTGRES_URL" go test -tags=integration ./internal/auth -run '^TestRecommendationCatalogFixturePostgres$' -count=1`. The URL must target a disposable PostgreSQL cluster; the test uses `flowDatabase` and its temporary table is not a production schema check.
- This evidence validates synthetic contract handling only. No provider metadata was fetched, no live source was contacted, and no production storage rights, source mapping coverage, refresh policy, or real outage behavior were established. Production recommendations continue to use the existing SIMKL Trending fields until the requirements in the [catalog source decision](../../docs/RECOMMENDATION_CATALOG.md) are verified.
- Run focused unit tests from `api/` with `go test ./internal/auth -run 'Rank|Recommendations' -count=1`.
- The API worker reports `task test`, `task lint`, `task sqlc:generate`, and `MILO_TEST_DATABASE_URL=<disposable PostgreSQL URL> go test -tags=integration ./... -count=1` passed. These tests use local fixtures and verify deterministic behavior and account isolation, not real-world usefulness or live SIMKL compatibility.

The app worker reports `flutter analyze` and `flutter test` passed. The widget test checks unavailable, cold-start, stale-source/library, explanation and title-detail states ([`widget_test.dart:154-249`](../../app/test/widget_test.dart:154)). The opt-in Android fixture journey (`MILO_TEST_RECOMMENDATIONS`) passed on emulator-5564 using a fresh local SIMKL simulator and disposable PostgreSQL database; it checked a cold account, a member-specific reason, and title-detail handoff ([`simkl_sign_in_test.dart:318-330`](../../app/integration_test/simkl_sign_in_test.dart:318), [`simkl_sign_in_test.dart:585-610`](../../app/integration_test/simkl_sign_in_test.dart:585)). The log is `/var/tmp/milo-app13-integration-r2.log`. This is local fixture evidence only; it does not verify live SIMKL or physical-device behavior.

Live SIMKL compatibility and real-world suggestion usefulness are not established by deterministic local ranking tests. The versioned synthetic fixtures do not constitute a representative user study or live relevance benchmark.
