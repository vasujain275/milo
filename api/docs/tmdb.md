# TMDB — Western movie/TV metadata client with provider-cache lookups and 429 cooldowns

> `internal/tmdb/` is the API's read-only client for The Movie Database (TMDb). It has two layers: a raw HTTP `Client` that talks to `api.themoviedb.org/3` with retries and a process-wide rate-limit cooldown, and a `CachedClient` that wraps every call in the shared provider-cache service (Redis hot layer + Postgres `provider_api_cache` durable layer) so popular discover rows are served without hitting TMDb. The package also owns all TMDb domain types (`knowledge.go`), the `TMDBClient` interface, and the Redis key helpers used by the discover source refresher.
> Status note: actively used — the cached client is wired at startup in `cmd/main.go:191-192` and injected into metadata, entities, onboarding, discover, and the chat agent's read-only tool registry (`cmd/main.go:317, 321, 333, 339, 362`).

## 1. Overview

Milo treats TMDb as the canonical source for western (non-anime) movie and TV metadata (docs/ARCHITECTURE.md:238, 295). The tmdb package is the only code that talks to TMDb: everything else depends on the `TMDBClient` interface (`internal/tmdb/interface.go:7-22`), so tests substitute fakes (e.g. `internal/onboarding/service_test.go:16-61`).

The package is deliberately split into two clients. `Client` (`internal/tmdb/client.go:25-29`) is a thin, stateless HTTP wrapper: it builds a URL, performs up to 3 attempts with linear backoff, decodes JSON, and — critically — maintains a process-wide "cooldown" for the TMDb provider keyed on 429 responses (`internal/tmdb/client.go:416-432`, `internal/providers/cooldown.go:19-26`). `CachedClient` (`internal/tmdb/cached_client.go:16-20`) embeds a `*Client` and routes every public method through `providercache.Service.GetOrFetch` (`internal/providercache/service.go:137-199`), which implements a Redis → Postgres-fresh → Postgres-stale → upstream-fetch read path with single-flight deduplication and background stale-refresh. TTLs live in `internal/tmdb/cache_keys.go:13-27`: freshness windows are short (2h–30d depending on data type) because a stale copy can keep being served for up to a week after expiry.

`knowledge.go` is the data-model file: every request struct (search, title, person, find, watch providers, related, discover, reference), every response struct (including append-to-response payloads like credits, videos, images, external IDs), plus the validation/normalization helpers. This is the "knowledge" the chat agent's read-only TMDb tools consume (`internal/agent/read_only_tools.go:533-820`): search, title detail, person detail, external-ID resolution, watch providers, related titles, discover, and reference data. There is no genre *graph* here — genres are a flat list fetched via `genre/{movie|tv}/list` (`internal/tmdb/client.go:364-373`) — the "graph" flavor comes from the append_to_response and related-title links in `TitleDetails` (`internal/tmdb/knowledge.go:160-166`).

The package solves two problems for the rest of the API: (1) TMDb rate limits — the 429 cooldown serializes TMDB traffic process-wide and the cache absorbs repeated discover/detail calls (the discover refresher and onboarding poster feeds hammer the same handful of genre keys); (2) availability — cached or stale rows keep surfaces working when TMDb is down or rate-limited, because a stale row is served even when the upstream fetch fails (`internal/providercache/service.go:183-195`).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/tmdb/client.go` | 537 | Raw HTTP client: URL building, 3-attempt retry loop, 429 cooldown integration, legacy discover/detail methods plus the generic knowledge methods, `GetPosterURL` |
| `internal/tmdb/cached_client.go` | 287 | `CachedClient`: mirrors every `Client` method but goes through `providercache.GetOrFetch`; also `WarmCache` (unused, see §7) |
| `internal/tmdb/cache_keys.go` | 68 | TTL constants, the 7-day stale window, and Redis key helpers used by the discover source refresher |
| `internal/tmdb/interface.go` | 28 | `TMDBClient` interface (13 methods) + compile-time assertions that both clients implement it |
| `internal/tmdb/knowledge.go` | 378 | All request/response domain types and the validation/normalization helpers (no I/O) |
| `internal/tmdb/client_test.go` | 121 | httptest-based tests for Search / GetTitle / GetWatchProviders / GetReferenceData |
| `internal/tmdb/client_429_test.go` | 41 | 429 retry test with `Retry-After` header and timing assertion |
| `internal/tmdb/cached_client_test.go` | 214 | `fakeProviderCache` + `newTestClient` harness; asserts request params/TTLs for the 5 legacy cached methods |
| `internal/tmdb/cached_client_new_test.go` | 167 | Same harness, 8 subtests covering the 8 knowledge methods |
| `internal/providercache/service.go` | 338 | **Dependency, not part of this module** — the cache service (Redis + Postgres) `CachedClient` delegates to; documented in §6 |
| `internal/adapters/postgres/queries/provider_api_cache.sql` | 44 | **Dependency** — the four SQL queries backing the durable cache layer |

## 3. Key flows

### Flow 1 — Request lifecycle through the cached client (cache hit/miss/stale)

Every `CachedClient` method funnels through the unexported `cached` helper (`internal/tmdb/cached_client.go:36-42`): it builds a `providercache.Request` (provider `tmdb`, an operation string like `movie.detail`, the JSON-marshalable params, a TTL, and the shared 7-day `StaleTTL` pointer — e.g. `internal/tmdb/cached_client.go:47-52`), calls `cache.GetOrFetch`, then `json.Unmarshal`s the returned raw bytes into the caller's typed target.

Inside `GetOrFetch` (`internal/providercache/service.go:137-199`) the lookup ladder is:

```
CachedClient.Search(...)                          (cached_client.go:120-134)
  └─ providercache.GetOrFetch(ctx, req, fetch)    (internal/providercache/service.go:137)
       ├─ 1. Redis GET provider_api:v1:tmdb:search:<sha256>   (internal/providercache/service.go:145-150)
       │     hit  → return raw bytes
       │     miss/error → continue (Redis errors are soft, internal/providercache/service.go:148-150)
       ├─ 2. Postgres fresh row (expires_at > NOW())           (internal/providercache/service.go:152-162)
       │     hit  → backfill Redis with req.TTL, return        (internal/providercache/service.go:160)
       ├─ 3. Postgres stale row (stale_until > NOW())          (internal/providercache/service.go:164-181)
       │     hit  → cache remaining stale window in Redis      (internal/providercache/service.go:171, 255-262)
       │            return stale bytes NOW, and fire a goroutine
       │            that re-fetches upstream and persists       (internal/providercache/service.go:172-179, 226-253)
       ├─ 4. miss → call upstream fetch(ctx)                   (internal/providercache/service.go:183)
       │     error → if a stale row exists, serve it           (internal/providercache/service.go:185-193)
       │             else return the error
       └─ 5. success → UpsertProviderAPICache (best-effort) +
                      Redis SET with req.TTL → return          (internal/providercache/service.go:197, 264-301)
```

Concurrent callers with the same key are single-flighted: the first caller executes the ladder, the rest block on `inflightCall.done` and share its result (`internal/providercache/service.go:201-224`). The cache key is `provider_api:v1:<provider>:<operation>:<hex sha256>` (`internal/providercache/service.go:313-315`) where the hash covers a versioned JSON payload of provider+operation+params (`internal/providercache/service.go:317-328`, `requestHashVersion = 1` at `internal/providercache/service.go:20`). Params must therefore be canonical — which is why the cached client normalizes language/page/slices before hashing (e.g. `internal/tmdb/cached_client.go:120-122, 219-225`; sorting at `internal/tmdb/knowledge.go:324-340`).

### Flow 2 — 429 handling and the process-wide cooldown

`Client.makeRequest` (`internal/tmdb/client.go:383-456`) is the single HTTP funnel (legacy methods call it directly; knowledge methods reach it via `getJSON` → `buildURL` → `makeRequest`, `client.go:505-529`). Up to `maxRetries` = 3 attempts (`client.go:20, 387`), with linear backoff `retryDelay * attempt` (1s, then 2s; `client.go:21, 395`).

On HTTP 429 (`client.go:416-432`):

```
resp.StatusCode == 429
  ├─ delay = rateLimitDelay(resp, attempt)          (client.go:418; resolver at 481-503)
  │    1. Retry-After as integer seconds            (client.go:482-485)
  │    2. Retry-After as HTTP-date                  (client.go:487-491)
  │    3. X-RateLimit-Reset as Unix timestamp       (client.go:494-500)
  │    4. fallback: retryDelay * (attempt+1)        (client.go:502)
  ├─ providerstate.SetCooldown("tmdb", delay)       (client.go:419) — affects ALL tmdb traffic
  ├─ lastErr = "TMDB API rate limited"
  ├─ if last attempt → break → wrapped error        (client.go:424-425, 455)
  └─ skipBackoff = true; waitForRetry(ctx, delay)   (client.go:427-430)
       then loop (next attempt skips the normal backoff, client.go:389-391)
```

Every attempt — including the first — begins with `waitForCooldown(ctx, "tmdb")` (`client.go:400-402, 458-468`), which blocks until the cooldown stored in `internal/providers/cooldown.go` (`providerCooldowns`, an in-memory `until map[string]time.Time`, `internal/providers/cooldown.go:9-16`) has elapsed; `SetCooldown` only extends, keeping the latest deadline (`internal/providers/cooldown.go:52-63`), and `WaitForCooldown` honors context cancellation (`internal/providers/cooldown.go:44-49`). Net effect: after a 429, *every* TMDb request in the process waits out the cooldown before its next attempt, so the API backs off as a whole. Cooldown waits ≥10ms are logged (`client.go:464-466`). Non-429 4xx errors return immediately (`client.go:434-443`); 5xx retry with backoff (`client.go:437-441`); network errors retry too (`client.go:410-413`).

### Flow 3 — Cache warming and the discover source refresher

Startup pre-populates the cache for the fixed genre set via `discover.NewSourceCacheRefresher` (`cmd/main.go:198`): 10 TMDb specs map display names to cache keys and refresh functions — `tmdb_movie_action|comedy|drama|horror|scifi` → `KeyDiscoverMovie(28|35|18|27|878)` (`cmd/main.go:201-233`), `tmdb_tv_action|comedy|drama|mystery` → `KeyDiscoverTV(10759|35|18|9648)` (`cmd/main.go:241-265`), and `tmdb_anime` → `KeyDiscoverAnime()` (`cmd/main.go:273`). Each spec's `Refresh` calls the matching `CachedClient` method (`cmd/main.go:202-204` etc.), which both warms the cache and keeps the Redis key fresh. At boot, `sourceRefresher.WarmMissing(warmCtx)` runs under a 60s timeout (`cmd/main.go:310-313`) and then `go sourceRefresher.Start(ctx)` runs the periodic loop (`cmd/main.go:314`). The key helpers (`internal/tmdb/cache_keys.go:30-40`) rebuild the exact Redis key the cached client will look up, because they use the same `RequestHash` + `RedisKey` primitives (`cache_keys.go:58-68`) with identical params (e.g. `genreRequestParams{GenreID: genreID}`, `cache_keys.go:31` vs `cached_client.go:50`).

### Flow 4 — Who consumes what (knowledge usage map)

- **metadata** (`internal/metadata/service.go:26, 34`): `GetMovieByID`/`GetTVShowByID` when resolving a TMDB title (`metadata/service.go:165, 171`), mapped via `MapTMDBMovieDetailsToMetadata`/`MapTMDBTVShowDetailsToMetadata` (`internal/metadata/mapper.go:131, 188`).
- **entities** (`internal/entities/service.go:41-44`): same two detail methods for title resolution/backdrops (`entities/service.go:358, 365`) and `tmdb.GetPosterURL` for poster/backdrop URLs (`entities/service.go:362, 369`; `internal/entities/resolver.go:174, 193`).
- **onboarding** (`internal/onboarding/service.go:30, 36`): `GetPopularMoviesByGenre`/`GetPopularTVShowsByGenre` to build movie/TV show content options (`onboarding/service.go:265, 516`) and poster feeds (`onboarding/service.go:540`), with `GetPosterURL` (`onboarding/service.go:255, 284, 521, 545`).
- **discover** (`internal/discover/service.go:131, 188`): genre discover for refresh candidates (`discover/service.go:789, 794`).
- **agent tools** (`cmd/main.go:362` wires `cachedTMDBClient` in): `tmdb_search` → `Search` (line 555), `tmdb_get_title` → `GetTitle` (line 596), `tmdb_get_person` → `GetPerson` (line 633), `tmdb_find_external_id` → `FindExternalID` (line 679), `tmdb_get_watch_providers` → `GetWatchProviders` (line 701+), `tmdb_get_related_titles` → `GetRelatedTitles`, `tmdb_discover_titles` → `DiscoverTitles`, `tmdb_get_reference_data` → `GetReferenceData` (line 813). Tool outputs are trimmed to YAML summaries before reaching the model (`read_only_tools.go:566, 688`).

## 4. Key types

| Type | Where | Meaning |
|------|-------|---------|
| `Client` | `client.go:25-29` | Raw client: `apiKey` string, `httpClient` (30s timeout, `client.go:103-105`), `logger`. Constructed once in `cmd/main.go:191`. |
| `CachedClient` | `cached_client.go:16-20` | `raw *Client`, `cache providerCache`, `logger`. Constructed in `cmd/main.go:192`; this is what services and the agent actually receive (as `TMDBClient`). |
| `providerCache` | `cached_client.go:11-13` | The narrow interface `CachedClient` needs: `GetOrFetch(ctx, providercache.Request, fetch) (json.RawMessage, error)`. Satisfied by `*providercache.Service`. |
| `TMDBClient` | `interface.go:7-22` | The 13-method interface every consumer depends on; compile-time checks that both clients satisfy it (`interface.go:26-27`). |
| `Movie`, `TVShow`, `Genre` | `client.go:32-51` | Legacy lightweight discover rows (id, title/name, poster path, date). `Genre{ID,Name}` is reused everywhere. |
| `MovieDetails`, `TVShowDetails` | `client.go:54-83` | Legacy detail payloads for the two `ByID` methods. |
| `SearchRequest` / `SearchResponse` / `SearchResult` | `knowledge.go:31-64` | Search domain: `MediaType` can be movie/tv/multi/person; results carry both `Title` and `Name` (union shape). |
| `TitleRequest` / `TitleDetails` | `knowledge.go:67-73, 136-167` | The union movie/TV detail type. `Include` becomes `append_to_response` (comma-joined, `client.go:237-239`); optional sub-payloads are pointers: `Credits`, `Videos`, `Images`, `ExternalIDs`, `WatchProviders` (JSON tag `"watch/providers"`, `knowledge.go:164`), `Recommendations`, `Similar`. |
| `PersonRequest` / `PersonDetails` | `knowledge.go:76-80, 170-189` | Person detail with credits/images/external-ids appends. |
| `FindResults` | `knowledge.go:192-196` | `/find` payload: `MovieResults`/`TVResults`/`PersonResults`. |
| `WatchProviderResults` / `WatchProviderCountry` / `WatchProvider` | `knowledge.go:199-218` | Availability keyed by region code (`map[string]WatchProviderCountry`), split into `flatrate`/`buy`/`rent`. |
| `RelatedRequest` / `TitlePage` | `knowledge.go:98-104, 128-133` | `Relation` ∈ {recommendations, similar}; paged `SearchResult` lists. |
| `DiscoverRequest` | `knowledge.go:107-118` | Discover filters incl. `WithGenres`/`WithPeople`/`WithKeywords` int lists, sent comma-joined (`client.go:344-346`, `knowledge.go:369-378`). |
| `ReferenceRequest` / `ReferenceData` | `knowledge.go:121-125, 221-236` | `Kind` ∈ {genres, configuration}; genre list or image config (`ConfigurationImages`). |
| `providercache.Request` | `providercache/service.go:31-38` | `Provider` (`"tmdb"`, `internal/providercache/service.go:27`), `Operation`, `Params any`, `TTL`, `StaleTTL *time.Duration`, `StatusCode *int`. |

## 5. Function reference

### `internal/tmdb/client.go` — raw client

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewClient` | `NewClient(apiKey string, logger *logging.Logger) *Client` | Constructs a `Client` with a 30s-timeout `http.Client` (`client.go:103-105`) | — | — | `cmd/main.go:191` |
| `GetPopularMoviesByGenre` | `(c *Client) GetPopularMoviesByGenre(ctx context.Context, genreID int) ([]Movie, error)` | GET `/discover/movie?with_genres=<id>&sort_by=popularity.desc&page=1` (`client.go:116-117`) | `genreID`; returns whatever TMDB page 1 contains (`resp.Results`, `client.go:125`) | api-key-missing (`client.go:112-114`); wrapped upstream errors | `CachedClient.GetPopularMoviesByGenre` (`cached_client.go:54`), `onboarding` (`onboarding/service.go:265, 516`), `discover` (`discover/service.go:789`) |
| `GetPopularTVShowsByGenre` | `(c *Client) GetPopularTVShowsByGenre(ctx context.Context, genreID int) ([]TVShow, error)` | GET `/discover/tv?with_genres=<id>&sort_by=popularity.desc&page=1` (`client.go:134-135`) | same shape as above | api-key-missing; wrapped upstream errors | `cached_client.go:69`; `onboarding/service.go:540`; `discover/service.go:794` |
| `GetPopularAnime` | `(c *Client) GetPopularAnime(ctx context.Context) ([]TVShow, error)` | GET `/discover/tv?with_genres=16&with_keywords=210024&sort_by=popularity.desc&page=1` — genre 16 = Animation, keyword 210024 = Anime (`client.go:152-154`) | — | api-key-missing; wrapped upstream errors | `cached_client.go:84`; source-refresher spec `cmd/main.go:273-277` |
| `GetMovieByID` | `(c *Client) GetMovieByID(ctx context.Context, id int) (*MovieDetails, error)` | GET `/movie/<id>` (`client.go:171`) | `id` (TMDB movie id) | api-key-missing; wrapped upstream errors | `cached_client.go:99`; `metadata/service.go:165`; `entities/service.go:358` |
| `GetTVShowByID` | `(c *Client) GetTVShowByID(ctx context.Context, id int) (*TVShowDetails, error)` | GET `/tv/<id>` (`client.go:188`) | `id` (TMDB TV id) | api-key-missing; wrapped upstream errors | `cached_client.go:114`; `metadata/service.go:171`; `entities/service.go:365` |
| `Search` | `(c *Client) Search(ctx context.Context, req SearchRequest) (*SearchResponse, error)` | GET `/search/<media_type>` (`client.go:218`); always sends `include_adult` explicitly (`client.go:209-213`), optional `year` (`client.go:214-216`) | `req` — MediaType validated to movie/tv/multi/person (`client.go:201-203`) | `validateMediaType`; wrapped upstream errors | `cached_client.go:131`; agent tool `read_only_tools.go:555` |
| `GetTitle` | `(c *Client) GetTitle(ctx context.Context, req TitleRequest) (*TitleDetails, error)` | GET `/<media_type>/<id>` with `language`, optional `region`, and `append_to_response` join (`client.go:232-239, 242`) | `req` — MediaType movie/tv (`client.go:228-230`) | `validateMediaType`; wrapped upstream errors | `cached_client.go:148`; agent tool `read_only_tools.go:596` |
| `GetPerson` | `(c *Client) GetPerson(ctx context.Context, req PersonRequest) (*PersonDetails, error)` | GET `/person/<id>` with optional `append_to_response` (`client.go:251-257`) | `req` | wrapped upstream errors | `cached_client.go:165`; agent tool `read_only_tools.go:633` |
| `FindExternalID` | `(c *Client) FindExternalID(ctx context.Context, req ExternalIDRequest) (*FindResults, error)` | GET `/find/<external_id>?external_source=<src>` (`client.go:272-279`) | `req` — `ExternalID` and `ExternalSource` are required (`client.go:265-270`) | "external id is required" / "external source is required"; wrapped upstream errors | `cached_client.go:181`; agent tool `read_only_tools.go:679` |
| `GetWatchProviders` | `(c *Client) GetWatchProviders(ctx context.Context, req WatchProviderRequest) (*WatchProviderResults, error)` | GET `/<media_type>/<id>/watch/providers` with optional `region` (`client.go:291-297`) | `req` — MediaType movie/tv (`client.go:287-289`) | `validateMediaType`; wrapped upstream errors | `cached_client.go:196`; agent tool `read_only_tools.go:701+` |
| `GetRelatedTitles` | `(c *Client) GetRelatedTitles(ctx context.Context, req RelatedRequest) (*TitlePage, error)` | GET `/<media_type>/<id>/<relation>` (`client.go:317`) | `req` — relation ∈ recommendations/similar (`client.go:308-310`) | `validateMediaType`, `validateRelation`; wrapped upstream errors | `cached_client.go:213`; agent tool `read_only_tools.go:720+` |
| `DiscoverTitles` | `(c *Client) DiscoverTitles(ctx context.Context, req DiscoverRequest) (*TitlePage, error)` | GET `/discover/<media_type>` with sort, year, include_adult, and comma-joined genre/people/keyword lists (`client.go:329-346`) | `req` — MediaType movie/tv (`client.go:325-327`) | `validateMediaType`; wrapped upstream errors | `cached_client.go:234`; agent tool `read_only_tools.go:754+` |
| `GetReferenceData` | `(c *Client) GetReferenceData(ctx context.Context, req ReferenceRequest) (*ReferenceData, error)` | GET `/genre/<media_type>/list` or `/configuration` (`client.go:364-373`) | `req` — `Kind` ∈ genres/configuration (`client.go:357-359`); genres needs MediaType (`client.go:366-369`) | `validateReferenceKind`, `validateMediaType`; wrapped upstream errors | `cached_client.go:250`; agent tool `read_only_tools.go:813` |
| `makeRequest` | `(c *Client) makeRequest(ctx context.Context, url string, target interface{}) error` | The retry/backoff/cooldown loop (§3 Flow 2). Decodes JSON into `target` on success (`client.go:446-452`) | `target` any JSON-decoding pointer | ctx cancellation (`client.go:393-394, 428-429, 474-475`); "unexpected status code: %d" for non-200 4xx (`client.go:436, 443`); "TMDB API rate limited" after exhausted 429s; "request failed after 3 attempts: %w" (`client.go:455`); decode errors (`client.go:449`) | every `Client` method via `getJSON` or directly (`client.go:120, 138, 157, 174, 191, 220, 242, 257, 279, 297, 317, 349, 376, 510`) |
| `waitForCooldown` | `(c *Client) waitForCooldown(ctx context.Context) error` | Blocks on the shared "tmdb" cooldown; logs waits ≥10ms (`client.go:458-468`) | — | ctx error from `WaitForCooldown` (`client.go:460`) | `makeRequest` (`client.go:400`) |
| `waitForRetry` | `waitForRetry(ctx context.Context, delay time.Duration) error` | Sleeps `delay` or returns on ctx cancel (`client.go:472-479`) | — | `ctx.Err()` | `makeRequest` 429 path (`client.go:428`) |
| `rateLimitDelay` | `rateLimitDelay(resp *http.Response, attempt int) time.Duration` | Resolves the 429 wait: `Retry-After` seconds → `Retry-After` HTTP-date → `X-RateLimit-Reset` Unix → `retryDelay*(attempt+1)` fallback (`client.go:481-503`) | `resp` with headers, `attempt` | — | `makeRequest` (`client.go:418`) |
| `getJSON` | `(c *Client) getJSON(ctx context.Context, path string, query url.Values, target interface{}) error` | `buildURL` + `makeRequest` (`client.go:505-511`) | `path` relative to `/3`, query params | propagates both | the 8 knowledge methods |
| `buildURL` | `(c *Client) buildURL(path string, query url.Values) (string, error)` | Joins `path` onto `baseURL` and sets `api_key` (`client.go:513-529`) | — | "TMDB API key is not configured" (`client.go:514-516`) | `getJSON` (`client.go:506`) |
| `GetPosterURL` | `GetPosterURL(posterPath string) string` | Returns `https://image.tmdb.org/t/p/w342 + path`, or `""` for empty input (`client.go:532-537`) | `posterPath` like `/abc.jpg` | — | `entities/service.go:362, 369`; `entities/resolver.go:174, 193`; `onboarding/service.go:255, 284, 521, 545` |

### `internal/tmdb/cached_client.go` — cached client

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewCachedClient` | `NewCachedClient(client *Client, cache providerCache, logger *logging.Logger) *CachedClient` | Wraps a raw client + cache; **side effect**: sets the package-level providercache logger (`cached_client.go:23-26`) | — | — | `cmd/main.go:192` |
| `cached` | `(cc *CachedClient) cached(ctx context.Context, req providercache.Request, fetch func(context.Context) (any, error), target any) error` | Shared plumbing: `GetOrFetch` then unmarshal into `target` (`cached_client.go:36-42`) | `target` JSON-decoding pointer | propagates `GetOrFetch`/unmarshal errors | every public `CachedClient` method |
| `GetPopularMoviesByGenre` | `(cc *CachedClient) GetPopularMoviesByGenre(ctx context.Context, genreID int) ([]Movie, error)` | Cached `discover.movie.by_genre`, TTL `TTLDiscoverResults` (`cached_client.go:47-52`) | genreID | from `cached` | `cmd/main.go:202-204` (refresher), `onboarding/service.go:265, 516`, `discover/service.go:789`, `WarmCache` (`cached_client.go:263`) |
| `GetPopularTVShowsByGenre` | `(cc *CachedClient) GetPopularTVShowsByGenre(ctx context.Context, genreID int) ([]TVShow, error)` | Cached `discover.tv.by_genre`, TTL `TTLDiscoverResults` (`cached_client.go:62-67`) | genreID | from `cached` | `cmd/main.go:250-252` (refresher), `onboarding/service.go:540`, `discover/service.go:794`, `WarmCache` (`cached_client.go:269`) |
| `GetPopularAnime` | `(cc *CachedClient) GetPopularAnime(ctx context.Context) ([]TVShow, error)` | Cached `discover.tv.anime` with empty params `struct{}{}` (`cached_client.go:77-82`) | — | from `cached` | `cmd/main.go:275-277` (refresher), `WarmCache` (`cached_client.go:274`) |
| `GetMovieByID` | `(cc *CachedClient) GetMovieByID(ctx context.Context, id int) (*MovieDetails, error)` | Cached `movie.detail`, TTL `TTLTitleMetadata` (`cached_client.go:92-97`) | id | from `cached` | `metadata/service.go:165`, `entities/service.go:358` |
| `GetTVShowByID` | `(cc *CachedClient) GetTVShowByID(ctx context.Context, id int) (*TVShowDetails, error)` | Cached `tv.detail`, TTL `TTLTitleMetadata` (`cached_client.go:107-112`) | id | from `cached` | `metadata/service.go:171`, `entities/service.go:365` |
| `Search` | `(cc *CachedClient) Search(ctx context.Context, req SearchRequest) (*SearchResponse, error)` | Cached `search`, TTL `TTLSearchResults`; normalizes page/language first so the hash is canonical (`cached_client.go:120-129`) | req | from `cached` | agent tool `read_only_tools.go:555` |
| `GetTitle` | `(cc *CachedClient) GetTitle(ctx context.Context, req TitleRequest) (*TitleDetails, error)` | Cached `title.detail`, TTL `TTLTitleMetadata`; normalizes language + sorts `Include` (`cached_client.go:137-146`) | req | from `cached` | agent tool `read_only_tools.go:596` |
| `GetPerson` | `(cc *CachedClient) GetPerson(ctx context.Context, req PersonRequest) (*PersonDetails, error)` | Cached `person.detail`, TTL `TTLPersonMetadata` (`cached_client.go:154-163`) | req | from `cached` | agent tool `read_only_tools.go:633` |
| `FindExternalID` | `(cc *CachedClient) FindExternalID(ctx context.Context, req ExternalIDRequest) (*FindResults, error)` | Cached `find.external_id`, TTL `TTLExternalIDLookup` (`cached_client.go:171-179`) | req | from `cached` | agent tool `read_only_tools.go:679` |
| `GetWatchProviders` | `(cc *CachedClient) GetWatchProviders(ctx context.Context, req WatchProviderRequest) (*WatchProviderResults, error)` | Cached `watch_providers`, TTL `TTLWatchProviders` (`cached_client.go:187-194`) | req | from `cached` | agent tool `read_only_tools.go:701+` |
| `GetRelatedTitles` | `(cc *CachedClient) GetRelatedTitles(ctx context.Context, req RelatedRequest) (*TitlePage, error)` | Cached `related_titles`, TTL `TTLRelatedTitles` (`cached_client.go:202-211`) | req | from `cached` | agent tool `read_only_tools.go:720+` |
| `DiscoverTitles` | `(cc *CachedClient) DiscoverTitles(ctx context.Context, req DiscoverRequest) (*TitlePage, error)` | Cached `discover.titles`, TTL `TTLDiscoverTitles`; normalizes language/page/sort/ints (`cached_client.go:219-232`) | req | from `cached` | agent tool `read_only_tools.go:754+` |
| `GetReferenceData` | `(cc *CachedClient) GetReferenceData(ctx context.Context, req ReferenceRequest) (*ReferenceData, error)` | Cached `reference_data`, TTL `TTLReferenceData` (30 days) (`cached_client.go:240-248`) | req | from `cached` | agent tool `read_only_tools.go:813` |
| `WarmCache` | `(cc *CachedClient) WarmCache(ctx context.Context) error` | Pre-fetches 5 movie genres {28,35,18,27,878}, 4 TV genres {10759,35,18,9648}, and anime, logging (not failing) per-item errors (`cached_client.go:256-278`) | — | always `nil` unless the first call panics; individual failures only logged | **no callers** — dead code, see §7 |
| `normalizeDiscoverSortBy` | `normalizeDiscoverSortBy(sortBy string) string` | Empty → `defaultDiscoverSortBy` (`popularity.desc`) (`cached_client.go:280-285`) | — | — | `DiscoverTitles` (`cached_client.go:222`) |

### `internal/tmdb/cache_keys.go` — keys and TTLs

| Function / const | Signature | What it does | Used by |
|------------------|-----------|--------------|---------|
| TTL block | `TTLDiscoverResults = 26h`, `TTLTitleMetadata = 24h`, `TTLReferenceData = 30d`, `TTLSearchResults = 2h`, `TTLPersonMetadata = 7d`, `TTLExternalIDLookup = 7d`, `TTLWatchProviders = 12h`, `TTLRelatedTitles = 24h`, `TTLDiscoverTitles = 24h` (`cache_keys.go:13-24`) | Freshness windows stamped into `providercache.Request.TTL` by each `CachedClient` method and persisted to `provider_api_cache.expires_at` (`providercache/service.go:275`) | all `CachedClient` methods |
| `tmdbCacheStaleTTL` | `var tmdbCacheStaleTTL = 7 * 24 * time.Hour` (`cache_keys.go:27`) | How long after expiry a row remains serveable; `StaleUntil = expiresAt + StaleTTL` (`providercache/service.go:277-279`) | every `CachedClient` request (`StaleTTL: &tmdbCacheStaleTTL`) |
| `KeyDiscoverMovie` | `KeyDiscoverMovie(genreID int) string` | `provider_api:v1:tmdb:discover.movie.by_genre:<hash>` (`cache_keys.go:30-32`) | refresher specs `cmd/main.go:201-233` |
| `KeyDiscoverTV` | `KeyDiscoverTV(genreID int) string` | same pattern for `discover.tv.by_genre` (`cache_keys.go:34-36`) | refresher specs `cmd/main.go:241-265` |
| `KeyDiscoverAnime` | `KeyDiscoverAnime() string` | `discover.tv.anime` with `struct{}{}` params (`cache_keys.go:38-40`) | refresher spec `cmd/main.go:273` |
| `KeyTitleMovie` | `KeyTitleMovie(id int) string` | alias for `KeyMovieDetails(id)` (`cache_keys.go:42-44`) | **no external callers** |
| `KeyTitleTV` | `KeyTitleTV(id int) string` | alias for `KeyTVShowDetails(id)` (`cache_keys.go:46-48`) | **no external callers** |
| `KeyMovieDetails` | `KeyMovieDetails(id int) string` | `movie.detail` key (`cache_keys.go:50-52`) | **no external callers** |
| `KeyTVShowDetails` | `KeyTVShowDetails(id int) string` | `tv.detail` key (`cache_keys.go:54-56`) | **no external callers** |
| `providerCacheKey` | `providerCacheKey(operation string, params any) string` | Hashes provider+operation+params via `RequestHash`, then `RedisKey`; **panics** on hash error (`cache_keys.go:58-68`) | the key functions above |

### `internal/tmdb/knowledge.go` — types and helpers

All exported request/response structs are documented in §4 (they are pure data). The helpers:

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `normalizeLanguage` | `normalizeLanguage(language string) string` | Empty → `"en-US"` (`knowledge.go:310-315`) | — | raw `Client` methods (`client.go:208, 233, 251, 313, 331, 362`) and cached client |
| `normalizePage` | `normalizePage(page int) int` | `< 1` → `1` (`knowledge.go:317-322`) | — | `client.go:207, 314, 330`; `cached_client.go:121, 204, 221` |
| `normalizeSlice` | `normalizeSlice(values []string) []string` | nil for empty; **sorts a copy** so `append_to_response` order is canonical for hashing (`knowledge.go:324-331`) | — | `client.go:237, 252`; `cached_client.go:139, 156` |
| `normalizeInts` | `normalizeInts(values []int) []int` | nil for empty; sorts a copy (`knowledge.go:333-340`) | — | `cached_client.go:223-225` |
| `validateMediaType` | `validateMediaType(mt MediaType, allowed ...MediaType) error` | Passes iff `mt` ∈ `allowed` (`knowledge.go:342-349`) | `invalid media type %q` | all media-type-guarded `Client` methods (`client.go:201, 228, 287, 305, 325, 367`) |
| `validateRelation` | `validateRelation(relation string) error` | Accepts `recommendations`/`similar` only (`knowledge.go:351-358`) | `invalid relation %q` | `client.go:308` |
| `validateReferenceKind` | `validateReferenceKind(kind string) error` | Accepts `genres`/`configuration` only (`knowledge.go:360-367`) | `invalid reference kind %q` | `client.go:357` |
| `queryWithIntList` | `queryWithIntList(values url.Values, key string, list []int)` | Joins ints with commas into the query param; no-op for empty (`knowledge.go:369-378`) | — | `client.go:344-346` |

### `internal/tmdb/interface.go`

| Function | Signature | What it does | Called by |
|----------|-----------|--------------|-----------|
| `TMDBClient` | `interface { ... 13 methods ... }` (`interface.go:7-22`) | The consumer-facing contract; both `*Client` and `*CachedClient` satisfy it (asserted at `interface.go:26-27`) | `metadata/service.go:26`, `entities/service.go:41`, `onboarding/service.go:30`, `discover/service.go:131`, `agent/read_only_tools.go:60` (struct field) |

## 6. Dependencies

**Internal packages**
- `internal/providercache` — the cache service `CachedClient` delegates to. Takes `providercache.Request`/`ProviderTMDB`/`RequestHash`/`RedisKey`/`SetLogger` from it (`cached_client.go:8, 24, 48`; `cache_keys.go:6, 59-67`). Note the dependency is one-way: `providercache` does not import tmdb.
- `internal/providers` — process-wide rate-limit cooldown: `WaitForCooldown`/`SetCooldown` under the `"tmdb"` key (`client.go:14, 419, 460`; key constant at `client.go:470`; implementation `internal/providers/cooldown.go:19-26`).
- `internal/logging` — zap wrapper for all logs (`client.go:13, 28`).

**External libraries**
- Standard library only for HTTP/JSON (`net/http`, `encoding/json`, `net/url`). No third-party HTTP client.
- `github.com/redis/go-redis/v9` and `github.com/jackc/pgx/v5` (via `providercache`, `internal/providercache/service.go:13-14`).

**DB tables / queries**
- `provider_api_cache` table, accessed only through sqlc-generated code — generated by sqlc from `internal/adapters/postgres/queries/provider_api_cache.sql`, do not edit. The four queries: `GetFreshProviderAPICache` (fresh row, `provider_api_cache.sql:1-7`), `GetStaleProviderAPICache` (stale row, `:9-15`), `UpsertProviderAPICache` (upsert on `(provider, operation, request_hash)`, `:17-39`), `DeleteExpiredProviderAPICache` (`:41-44`).

**Redis keys**
- `provider_api:v1:tmdb:<operation>:<sha256hex>` (`providercache/service.go:313-315`), where the hash is sha256 of `{"version":1,"provider":"tmdb","operation":...,"params":...}` (`internal/providercache/service.go:20, 317-328`). Redis is only the hot layer — the durable copy lives in Postgres, and Redis errors are treated as soft misses (`internal/providercache/service.go:148-150`).

**External API**
- `https://api.themoviedb.org/3` (`client.go:18`) with the API key passed as `api_key` query param (`client.go:526`); images from `https://image.tmdb.org/t/p/w342` (`client.go:19`).

## 7. Gotchas & design decisions

- **Two layers, one interface.** All consumers see `TMDBClient`, but only `CachedClient` is injected (`cmd/main.go:192, 317, 321, 333, 339, 362`) — the raw `Client` exists to be wrapped and is otherwise unreachable in production. The `providerCache` interface in `cached_client.go:11-13` keeps the cache swappable for tests.
- **`include_adult` defaults differ by layer.** The raw `Client.Search` explicitly sends `include_adult=false` when unset (`client.go:209-213`), and `DiscoverTitles` formats the Go zero value (`client.go:340`). But the agent tool `tmdb_search` passes `normalizeTMDBBool(req.IncludeAdult, true)` — the *tool* defaults to `true` (`read_only_tools.go:560`, per the adult policy in docs/GO_AI_RUNTIME.md:170). So the same underlying client serves different adult defaults depending on the caller.
- **The cooldown is process-local, not distributed.** `providerCooldowns` is an in-memory map (`internal/providers/cooldown.go:9-16`); a multi-replica deployment each backs off independently, and a single process serializes *all* TMDb traffic after one 429. Also `SetCooldown` only ever extends the deadline (max semantics, `internal/providers/cooldown.go:60-62`) — a second 429 with a smaller delay doesn't shorten the first.
- **`WarmCache` is dead code.** It exists (`cached_client.go:256-278`) but nothing calls it — the real boot-time warming is `discover.NewSourceCacheRefresher` + `WarmMissing`/`Start` (`cmd/main.go:198-314`). Similarly `KeyTitleMovie`/`KeyTitleTV`/`KeyMovieDetails`/`KeyTVShowDetails` (`cache_keys.go:42-56`) have no callers outside the package; only the discover keys are used. Leftover from an earlier warming design.
- **Stale data can be served for ~8 days total.** Fresh TTL + 7-day stale window means a row fetched today can serve until TTL + 7d (`cache_keys.go:13-27`; `providercache/service.go:275-279`). The comment in `cache_keys.go:9-12` explains why TTLs are short: the stale window is the real serving horizon. Background refresh only triggers on a stale *hit* (`internal/providercache/service.go:172-179`); a row nobody requests stays stale until re-requested.
- **Cache write failures are swallowed by design.** Both the Postgres upsert and the Redis set are best-effort (`internal/providercache/service.go:295-299`) — the fetched payload is still returned. Redis misses/errors fall through to Postgres (`internal/providercache/service.go:148-150`). Cache problems degrade performance, never correctness.
- **Panic on hash failure.** `providerCacheKey` panics if `RequestHash` errors (`cache_keys.go:64-66`); params are always marshalable structs, so this is effectively unreachable — but it means a future non-marshalable param type fails loudly at boot rather than silently mismatching keys.
- **429 accounting is subtle.** On a 429 the request both sets the cooldown (`client.go:419`) *and* waits the same delay inline (`client.go:428`); the next attempt then skips the normal backoff via `skipBackoff` (`client.go:427, 389-391`). The final error after exhausted retries wraps `"TMDB API rate limited"` but the *delay actually waited* includes the last inline wait — there is no up-front budget check.
- **Anime is a query hack.** `GetPopularAnime` hardcodes `with_genres=16` (Animation) + `with_keywords=210024` (`client.go:152-154`), i.e. a keyword filter, not a real anime genre — a deliberately fuzzy definition of "anime" that can drift as TMDB keyword data changes.
- **Legacy vs generic methods coexist.** `Movie`/`TVShow`/`MovieDetails`/`TVShowDetails` (`client.go:32-83`) predate the generic knowledge types and are still used by onboarding/discover/entities; the generic `SearchResult`/`TitleDetails`/`TitlePage` (`knowledge.go:49-64, 128-167`) serve the agent tools. `TitleDetails` unions movie and TV fields (both `Title` and `Name`, both dates) — TMDB returns only the relevant half.
- **`GetPosterURL` is a fixed w342 thumbnail** (`client.go:19, 532-537`); there is no size negotiation with the `/configuration` payload that `GetReferenceData` can fetch. Poster paths are still stored/returned raw (e.g. `PosterPath` fields) — only display URLs go through `GetPosterURL`.
- **Normalization before hashing is load-bearing.** `Search`/`GetTitle`/`DiscoverTitles` etc. normalize language, page, and sort slices *before* building the cache request (`cached_client.go:120-122, 137-139, 219-225`) so that equivalent calls (e.g. `[]string{"videos","credits"}` vs `{"credits","videos"}`) hash to the same key — see `normalizeSlice` sorting (`knowledge.go:324-331`) and the exact-params assertions in `cached_client_new_test.go:13-38`.
- **`providercache.SetLogger` is a package-level side effect** of `NewCachedClient` (`cached_client.go:24`); constructing the client re-configures logging for the whole providercache package. Only one logger can win — harmless today because AniList's `NewCachedClient` does the same (`internal/anilist/cached_client.go:28`), but worth knowing when debugging cache log lines.

## 8. Tests

Run with `cd api && go test ./internal/tmdb/`.

- `client_test.go` — `TestClientSearchGetTitleWatchProvidersReferenceData` (line 9): one httptest server with path/query assertions (`/3/search/multi`, `/3/movie/42`, `/3/tv/77/watch/providers`, `/3/genre/movie/list`, `/3/configuration`) exercising `Search` (multi, page 2, year, adult flag), `GetTitle` with `append_to_response`/region, `GetWatchProviders` with region, and `GetReferenceData` for both kinds. Helper `intPtr` (line 121).
- `client_429_test.go` — `TestClientGetMovieByIDRetriesOn429` (line 10): first response is 429 with `Retry-After: 1`, asserts exactly 2 calls and ≥900ms elapsed — pins the retry-on-429 behavior end to end.
- `cached_client_test.go` — harness: `fakeProviderCache` records the last `providercache.Request` and executes the fetch (lines 15-35); `rewriteTransport` (lines 37-47) + `newTestClient` (line 49) point the real client at an httptest server so the HTTP layer is genuinely exercised; `assertCachedRequest` (line 69) asserts provider/operation/exact params JSON/TTL/staleTTL. Five tests cover the legacy cached methods (`TestCachedClientGetPopularMoviesByGenre` line 99, `...GetPopularTVShowsByGenre` 123, `...GetPopularAnime` 147, `...GetMovieByID` 174, `...GetTVShowByID` 195).
- `cached_client_new_test.go` — `assertCachedRequestExact` (line 13) with exact-TTL checks; `TestCachedClientNewMethods` (line 40) runs 8 subtests (search, title.detail, person.detail, find.external_id, watch_providers, related_titles, discover.titles, reference_data) asserting the precise canonicalized param JSON (e.g. sorted `include` arrays, `sort_by` defaulting to `popularity.desc`).

Notable pattern: the cached-client tests assert *what gets sent to the cache* (params JSON, TTLs) rather than what the upstream returned — the contract that keeps cache keys stable. There is no test for `WarmCache`, `rateLimitDelay`'s header fallbacks, or the cooldown interaction beyond the 429 test; cooldown itself is covered in `internal/providers/cooldown_test.go`.

---

Related: [schema.md](./schema.md) (provider_api_cache table and queries), [providers.md](./providers.md) (cooldown + provider state), [plumbing.md](./plumbing.md) (logging).
