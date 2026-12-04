# Recommendation catalog source decision

**Decision date:** 2026-12-05
**Plan:** 01, slice 2.1
**Decision:** Keep production recommendations on the existing SIMKL Trending feed. Do not persist or display newly enriched catalog metadata. Exercise catalog behavior with synthetic fixtures only until a source, typed SIMKL identity mapping, field rights, cache rights, attribution, and operational limits are verified for this project.

This is the plan's fixture-only fallback. It does not assert that SIMKL or another provider prohibits every use. The available evidence does not establish the rights and mappings required for a shared durable catalog.

## Current production facts

The existing SIMKL Trending feed supplies typed SIMKL IDs, title, optional year and poster, and a SIMKL URL. The feed is bounded and cached in process by the existing discovery client. Keep using those fields under the current integration. They are not approval to persist additional provider metadata.

The authenticated SIMKL catalog client can parse details such as overview, genres, runtime, episode counts, and ratings for exact typed SIMKL identities. Its current process-local detail cache is not evidence of a right to store those fields in PostgreSQL or redistribute them to users. No external metadata provider key or configuration is present in the active API configuration.

## Source review

### SIMKL

SIMKL documents a public CDN Trending endpoint and separate movie, show, and anime categories. Its rate-limit page describes 10 GET requests per second, plan-based daily authenticated quotas, and an exemption for CDN-cached endpoints. These facts support the current bounded Trending feed use. They do not specify a durable shared-cache grant for catalog detail fields.

SIMKL's API terms discuss third-party intellectual property and restrictions on modifying or distributing content absent specific permission. The reviewed terms do not clearly establish whether this project's proposed field-level durable catalog cache is permitted. Treat that permission as unresolved and do not infer it from the existing short-lived in-process cache.

Sources: [SIMKL endpoint index](https://api.simkl.org/all-endpoints), [SIMKL rate limits](https://api.simkl.org/resources/rate-limits), [SIMKL API terms](https://simkl.com/about/policies/terms/api/).

### TMDB

TMDB documents movie and television metadata fields and lookup by supported external identifiers. The reviewed documentation does not establish a reliable, complete typed crosswalk from this application's SIMKL IDs to TMDB IDs, particularly for anime. The FAQ describes free use for non-commercial projects with attribution and a separate commercial licensing path. Attribution requirements include a logo and prescribed disclaimer. The published rate guidance is approximate and may change. The reviewed materials do not verify durable caching rights for the proposed Milo catalog or the project's licensing status.

Sources: [TMDB finding data](https://developer.themoviedb.org/docs/finding-data), [TMDB FAQ and attribution](https://developer.themoviedb.org/docs/faq), [TMDB rate limiting](https://developer.themoviedb.org/docs/rate-limiting).

### TVDB

TVDB describes API access under commercial or user-supported key models and requires attribution linking to TVDB. Its terms distinguish API access from rights to images and limit use of API data to authorized purposes. The applicable project license, cache rights, exact quota, and dependable typed SIMKL crosswalk have not been verified. No TVDB key or configuration exists in the active API setup.

Sources: [TVDB API information](https://thetvdb.com/api-information), [TVDB terms](https://www.thetvdb.com/tos).

## Fixture-only contract

Production requests continue to use only the fields already returned by SIMKL Trending. Do not add a production metadata fetch, catalog migration, durable metadata row, or enriched factual claim under this decision. Synthetic fixtures may model catalog records and field provenance so later work can test null handling and typed identity without provider data.

If a source is approved in a later decision, every stored field must retain its provider, provider identifier, fetch/update time, and field-level availability. Identity must map unambiguously to `(media_type, simkl_id)` for `movie`, `show`, or `anime`. Unknown values stay null and cannot support a ranking claim. The source decision must state permitted storage duration, refresh behavior, attribution placement, request quotas, cost or license, and outage handling before production integration.

## Slice 2.2 fixture evidence

The fixture at [`catalog_fixture_v1.json`](../api/internal/auth/testdata/catalog_fixture_v1.json) contains three synthetic records. Each has `source: synthetic-v1`, a typed SIMKL identity, a `source_id`, and an ISO-8601 `fetched_at`; movie and show deliberately share numeric ID `101`, while absent movie runtime and genres remain null. The unit test validates these required provenance fields, typed collision, and null handling ([`recommendation_catalog_fixture_test.go:25-50`](../api/internal/auth/recommendation_catalog_fixture_test.go:25), [`catalog_fixture_v1.json:1-6`](../api/internal/auth/testdata/catalog_fixture_v1.json:1)).

The tagged PostgreSQL test creates a session-scoped TEMP table, not a migration or durable catalog. It checks `(media_type, simkl_id)` as the key, inserts and updates a fixture while retaining `source_id` and `fetched_at`, preserves null metadata, and limits a read. Its fallback case simulates a source failure by skipping the next upsert, then confirms the prior row remains readable; it does not exercise a network failure, apply a production freshness threshold, or prove that serving stale metadata is permitted ([`recommendation_catalog_fixture_integration_test.go:11-64`](../api/internal/auth/recommendation_catalog_fixture_integration_test.go:11)).

Reproduce from `api/`:

```sh
go test ./internal/auth -run '^TestRecommendationCatalogFixtureTypedIdentity$' -count=1
MILO_TEST_DATABASE_URL="$DISPOSABLE_POSTGRES_URL" go test -tags=integration ./internal/auth -run '^TestRecommendationCatalogFixturePostgres$' -count=1
```

Set `DISPOSABLE_POSTGRES_URL` to a PostgreSQL cluster reserved for tests. `flowDatabase` provisions the test database from that cluster; the recommendation-catalog test's own table is temporary. These checks prove only fixture validation and PostgreSQL behavior for the modeled schema. They make no claim about provider metadata, field rights, real source availability, persistent production storage, or production refresh and stale-serving policy. The application fallback remains the existing SIMKL Trending feed until the evidence in this decision permits a production catalog.

## Evidence required to change this decision

Reopen source selection only with current official evidence that applies to Milo's actual account and use. It must establish:

- permitted use and durable cache or storage rights for each proposed field, including derived fields and artwork;
- a stable, reliable mapping to typed SIMKL identity across movie, show, and anime, with measured coverage;
- required attribution in API responses and app surfaces;
- quotas, retry limits, cost or license, and a bounded refresh policy;
- the project's commercial status and any provider approval or account configuration required.

Until those items are verified, later catalog work should remain synthetic and production recommendations should retain the existing Trending fallback. This decision records unresolved rights as unknown; it is not a legal conclusion that a provider categorically forbids caching.
