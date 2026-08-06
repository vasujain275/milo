# anilist — AniList GraphQL client with a three-tier provider cache

> `internal/anilist` is the Milo backend's read-only client for the [AniList GraphQL API](https://graphql.anilist.co). It is two layers: a raw `Client` that speaks HTTP/GraphQL with retries and rate-limit cooldowns, and a `CachedClient` that wraps every call in the shared `providercache` (Redis → Postgres → live fetch, with stale-while-revalidate). The cached client is the only one wired into the app (`cmd/main.go:195-196`); consumers are the metadata, entities, onboarding, discover, and agent-tool services, plus a startup cache warmer.
> Status note: actively used. The anime-specific helpers (`GetAnimeByID`, `SearchAnime`, `GetPopularAnime`, `GetSeasonalAnime`, `GetTrendingAnime`) are the workhorses; the broader read methods (`SearchMedia`, `GetMedia`, `BrowseMedia`, character/staff/studio, `GetPublicUserList`) are consumed by the agent tools and are ready for API routes.

## 1. Overview

`internal/anilist` exists to give the rest of the API metadata about anime, characters, staff, and studios from AniList, without hammering AniList's public API. AniList is the canonical source for anime metadata (`docs/ARCHITECTURE.md:294`): search, browse (popular/trending/seasonal/top-rated/upcoming), single-media detail, and public user list snapshots. All queries are *public* — the module never authenticates. AniList has no server-side key requirement for these queries, so the `Client` sends only a `User-Agent` header (`client.go:92`). User OAuth tokens (obtained and stored by `internal/providers`) are *not* used here; they are used by `internal/providers/anilist.go` for the connect flow and the authenticated `Viewer` profile query against the same endpoint (`providers/anilist.go:120`).

The module is deliberately thin: `Client` normalizes parameters, builds GraphQL variables, executes the request with a bounded retry/cooldown policy, and unmarshals into typed models (`models.go`). `CachedClient` adds a caching shim: each method computes a canonical request hash and delegates to `providercache.Service.GetOrFetch` (`providercache/service.go:137`), which serves from Redis, then Postgres (fresh), then Postgres (stale, with a background refresh), and only then hits the network. The cache key space and TTL policy are defined in `cache_keys.go`. Because stale responses can be served for up to a week past expiry, TTLs are kept short (2–26 hours) so that refreshed data arrives reasonably often (`cache_keys.go:12-13`).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/anilist/client.go` | 516 | Raw HTTP/GraphQL client: request execution, retry/backoff, 429 cooldown integration, parameter normalization, the 15 public methods |
| `internal/anilist/cached_client.go` | 490 | `CachedClient` wrapper: mirrors the `AniListClient` interface, converts requests into `providercache.Request` values (operation name, hashed params, TTLs) |
| `internal/anilist/cache_keys.go` | 124 | TTL constants, stale-TTL constant, Redis key helper functions (both the legacy hand-built keys and the canonical hashed keys) |
| `internal/anilist/interface.go` | 25 | `AniListClient` interface — the contract both clients implement and all consumers depend on |
| `internal/anilist/models.go` | 256 | GraphQL response envelope (`GraphQLResponse`, `Data`, `Page`) and all domain models (`Media`, `Character`, `Staff`, `Studio`, `MediaList`, …) plus enum-ish string constants |
| `internal/anilist/queries.go` | 479 | Raw GraphQL query strings: reusable selection fragments (`mediaCompactSelection`, `mediaDetailSelection`) and 10 full queries |
| `internal/anilist/requests.go` | 88 | Input request structs (`MediaSearchRequest`, `MediaRequest`, `BrowseRequest`, `*SearchRequest`, `*Request`, `PublicUserListRequest`) with JSON tags used for cache hashing |
| `internal/anilist/client_test.go` | 178 | Raw-client tests against `httptest` servers: query shape, variable presence/omission |
| `internal/anilist/cached_client_test.go` | 440 | Cached-client tests with a fake cache: verifies operation name, JSON params, TTL, and stale TTL per method |
| `internal/anilist/cache_keys_test.go` | 75 | Verifies key helpers produce the same strings as `providercache.RequestHash` + `RedisKey` |

## 3. Key flows

### 3.1 Cached request lifecycle (the main path)

Every production call goes through `CachedClient`, which delegates to `providercache`. Sequence for e.g. `GetAnimeByID`:

```
Service (metadata / discover / onboarding / agent tool)
  │  e.g. internal/metadata/service.go:152, internal/entities/resolver.go:82
  ▼
CachedClient.GetAnimeByID (cached_client.go:150)
  │  builds providercache.Request{Provider:"anilist", Operation:"anime.detail",
  │    Params: animeDetailRequestParams{ID}, TTL, StaleTTL}   (cached_client.go:152-157)
  ▼
cc.cached → providercache.Service.GetOrFetch (service.go:137)
  │  hash = sha256(canonical JSON of {version:1, provider, operation, params})   (service.go:303, 317)
  │  key  = "provider_api:v1:anilist:anime.detail:<hash>"                        (service.go:313)
  │
  ├─ 1. Redis GET key (service.go:145)
  │      hit → return raw JSON immediately ("provider cache fresh hit")
  │      miss/soft-error → continue
  │
  ├─ 2. Postgres GetFreshProviderAPICache (service.go:153) — expires_at > NOW()
  │      hit → re-SET Redis with req.TTL (service.go:160), return
  │
  ├─ 3. Postgres GetStaleProviderAPICache (service.go:164) — stale_until > NOW()
  │      hit → cacheStaleResponse (Redis SET until stale_until, service.go:255-260)
  │           + startRefresh in a goroutine (service.go:172): fetch live, persist
  │           → return STALE data to caller immediately
  │
  └─ 4. No cache: fetch live → Client.doQuery → POST https://graphql.anilist.co
           persistFetchedValue (service.go:264):
             UpsertProviderAPICache (expires_at = now+TTL, stale_until = +7d) (service.go:275-295)
             Redis SET with TTL (service.go:299) — Postgres write is best-effort (service.go:296)
           → return fresh JSON
  ▼
cc.cached json.Unmarshal(raw, &media) (cached_client.go:141-148) → *Media, error
```

Errors propagate as-is: if the live fetch fails and no stale copy exists, `GetOrFetch` returns the fetch error (`service.go:184-194`), which surfaces out of `CachedClient` unmodified.

### 3.2 Rate limiting, cooldowns, and retries (`doQuery`)

`doQuery` (`client.go:69`) is the single choke point for all upstream traffic:

```
doQuery: marshal {query, variables} once (client.go:70-77)
  loop attempt = 0..3 (maxRetries = 3, client.go:20 → 4 attempts max)
  │
  ├─ waitForCooldown (client.go:159) — blocks while the in-process AniList
  │     cooldown from a previous 429 is active (providers/cooldown.go:19)
  │
  ├─ POST with User-Agent "Milo/1.0 (+https://github.com/vasujain275/milo)" (client.go:92)
  │
  ├─ 429 Too Many Requests (client.go:105):
  │     providerstate.SetCooldown(ProviderAniList, rateLimitDelay) (client.go:108)
  │     delay = Retry-After seconds → HTTP-date → X-RateLimit-Reset → backoff (client.go:186-208)
  │     wait for delay, retry; after 4 attempts, fail with "rate limited"
  │
  ├─ 5xx (client.go:120): exponential backoff (attempt+1)*500ms (client.go:182-184),
  │     retry; after 4 attempts fail with "status N"
  │
  ├─ other non-200 (client.go:134): fail immediately, no retry
  │
  └─ 200: unmarshal GraphQLResponse; if data.errors non-empty → fail with
           first GraphQL error message (client.go:144-145); else return data
```

Rate-limit header values (`X-RateLimit-Limit/Remaining/Reset`, `Retry-After`) are included in log messages and error strings via `rateLimitInfo` (`client.go:171-180`) so debugging a 429 shows exactly where the limit stood. The cooldown is process-local state (a `sync.Mutex`-guarded map in `providers/cooldown.go:9-16`) — it is *not* shared across replicas.

### 3.3 Cache key construction

Two key schemes coexist in `cache_keys.go`:

- **Legacy, hand-built (unused today):** `KeyAnimeByID` → `anilist:anime:42` (`cache_keys.go:37-39`) and `KeySearchAnime` → `anilist:search:hero:page:1:perpage:20` (`cache_keys.go:41-43`). No callers remain in the codebase.
- **Canonical, hashed (used by `CachedClient`):** `providerCacheKey(operation, params)` (`cache_keys.go:114-123`) calls `providercache.RequestHash` (`providercache/service.go:303`) — sha256 of the JSON-marshalled payload `{version:1, provider:"anilist", operation, params}` (`service.go:317-331`) — then `RedisKey` formats `provider_api:v1:anilist:<operation>:<hash>` (`service.go:313-315`). The same hash is stored in `provider_api_cache.request_hash` in Postgres, so Redis keys and DB rows are derived from identical input.

Because params are part of the hash, cache hits are exact-match only: `SearchAnime("hero", 1, 20)` and `SearchAnime("hero", 2, 20)` are different keys, and a caller-visible normalization pass runs *before* hashing (`normalizePageParams` at `client.go:226-233`, applied again in `CachedClient` at e.g. `cached_client.go:166`). `cache_keys_test.go` unit-tests 3 of the 13 hashed key helpers — the three cache-warmer keys — against `RedisKey(ProviderAniList, op, RequestHash(...))` (`cache_keys_test.go:11-68`).

### 3.4 Query construction

GraphQL strings live in `queries.go` as constants. Two shared selection fragments avoid duplication: `mediaCompactSelection` (list context: core fields + `nextAiringEpisode`, `queries.go:3`) and `mediaDetailSelection` (single-media context: adds `rankings`, `trailer`, `externalLinks`, `streamingEpisodes`, `relations`, `recommendations`, `characters`, `staff`, `studios`, `startDate`, `endDate` — `queries.go:46`). Detail queries nest the compact fragment for related media (e.g. `relations { nodes { …mediaCompactSelection } }`, `queries.go:106-109`), so a single detail response can carry several full media objects.

The raw client assembles the `variables` map per method and lets `addEnumVar` (`client.go:250-254`) skip empty enum values (format/status/season) — verified by `TestClient_MediaRequestsOmitEmptyEnumVars` (`client_test.go:74-171`). Non-enum keys (e.g. `seasonYear`, `genres`) are always present, even when zero-valued. The `type` variable is always required by the GraphQL schema and is defaulted to `ANIME` by `normalizeMediaType` (`client.go:236-241`).

## 4. Key types

### 4.1 `AniListClient` interface (`interface.go:6-25`)

The contract implemented by both `*Client` and `*CachedClient` (`client.go:32`, `cached_client.go:24`). 15 methods: 5 anime-specific helpers plus 10 broader read methods. Consumers depend on this interface, not on the concrete types — `internal/metadata/service.go:27`, `internal/entities/resolver.go:25`, `internal/onboarding/service.go:31`, `internal/discover/service.go:132`, `internal/agent/read_only_tools.go:61` all hold `anilist.AniListClient` fields.

### 4.2 `Client` (`client.go:25-30`) and `CachedClient` (`cached_client.go:17-22`)

`Client{endpoint, httpClient, logger}` — created by `NewClient(logger)` (`client.go:35-42`) with the production endpoint `https://graphql.anilist.co` and a 30s HTTP timeout (`client.go:18-19`). Tests construct it directly with an `httptest` URL (e.g. `client_test.go:35`).

`CachedClient{raw *Client, cache providerCache, logger}` — created by `NewCachedClient(client, cache, logger)` (`cached_client.go:27-31`), which also calls the package-global `providercache.SetLogger(logger)` (`cached_client.go:28`) as a side effect. `raw` is always a `*Client` (not the interface), so the wrapper composes the concrete raw client. `providerCache` is the local interface `GetOrFetch(ctx, providercache.Request, fetch) (json.RawMessage, error)` (`cached_client.go:12-15`); in production it is `*providercache.Service` (`cmd/main.go:184`, `cmd/main.go:196`).

### 4.3 Response envelope and models (`models.go`)

- `GraphQLResponse{Data, Errors}` (`models.go:4-7`) — the wire envelope; `GraphQLError{Message}` (`models.go:9-11`).
- `Data` (`models.go:13-19`) — top-level result holders: `Media`, `Page`, `Character`, `Staff`, `Studio`.
- `Page` (`models.go:21-29`) — paginated result: `Media`, `Characters`, `Staff`, `Studios`, `MediaList` slices + `PageInfo` (`models.go:33-39`: `total`, `currentPage`, `lastPage`, `hasNextPage`, `perPage`). `MediaPage` is a type alias, unused (`models.go:31`).
- `Media` (`models.go:41-75`) — the richest model: titles, description, cover/banner images, genres/tags, episodes/duration, status/season/format/source, scores, popularity/favourites, rankings, trailer, external links, streaming episodes, and embedded connections (`Relations`, `Recommendations`, `Characters`, `Staff`, `Studios` — `models.go:68-72`), plus `NextAiringEpisode` (`models.go:214-218`) and `FuzzyDate` (`models.go:220-224`) for start/end dates. Note `Studios` is a bare `{Nodes []Studio}` (not a `*Connection` type) — `models.go:192-194`.
- `Character` (`models.go:151-163`), `Staff` (`models.go:165-181`), `Studio` (`models.go:183-190`), `MediaList` (user-list row: `id`, `status`, `score`, `progress`, `updatedAt`, embedded `Media` — `models.go:196-203`), `Name` (five name fields incl. `userPreferred` — `models.go:205-212`).
- String constants: media types `ANIME`/`MANGA` (`models.go:228-229`), browse kinds `TRENDING`/`POPULAR`/`SEASONAL`/`TOP_RATED`/`UPCOMING` (`models.go:234-238`), seasons `WINTER`/`SPRING`/`SUMMER`/`FALL` (`models.go:243-246`), statuses `FINISHED`/`RELEASING`/`NOT_YET_RELEASED`/`CANCELLED`/`HIATUS` (`models.go:251-255`).

### 4.4 Request structs (`requests.go`)

All JSON-tagged because they double as cache-hash params. `MediaSearchRequest` (`requests.go:4-19`) and `BrowseRequest` (`requests.go:29-44`) carry the full filter set: type, query/kind, page/perPage, format/status/season/seasonYear, genres/excludedGenres/tags, sort, plus `AdultPolicy` (used only as a cache-key discriminator — see Gotchas). `MediaRequest` (`requests.go:21-27`) is `{Type, ID *int, IDMal *int, AdultPolicy}`. Search/detail pairs for character, staff, studio (`requests.go:46-80`), and `PublicUserListRequest` (`requests.go:82-88`: `Username`/`UserID`, `Type`, `Status`, `Limit`). The unexported mirror structs in `cached_client.go` (`animeDetailRequestParams` at `cached_client.go:32` through `publicUserListRequestParams` at `cached_client.go:126`) are what actually get hashed — they pin the param JSON shape per operation (asserted byte-for-byte in `cached_client_test.go`, e.g. `{"id":42}` for `anime.detail`).

### 4.5 TTL constants (`cache_keys.go:14-31`)

| Constant | Value | Used by |
|----------|-------|---------|
| `TTLAnimeMetadata` | 24h | `anime.detail` (`cached_client.go:156`) |
| `TTLMediaDetail` | 24h | `media.detail` (`cached_client.go:297`) |
| `TTLSearchResults` / `TTLMediaSearch` | 2h | `anime.search` (`cached_client.go:177`) / `media.search` (`cached_client.go:275`) |
| `TTLCharacterSearch` / `TTLStaffSearch` / `TTLStudioSearch` | 2h | `character.search` / `staff.search` / `studio.search` |
| `TTLPopularAnime` / `TTLSeasonalAnime` / `TTLTrendingAnime` / `TTLMediaBrowse` | 26h | browse list operations |
| `TTLCharacterDetail` / `TTLStaffDetail` / `TTLStudioDetail` | 7d | detail operations (stable entities) |
| `TTLUserMediaList` | 1h | `user.media_list` (`cached_client.go:469`) — most volatile (a user's list changes often) |
| `anilistCacheStaleTTL` | 7d | `StaleTTL` on every cached request (`cached_client.go:157`, …) — see Gotchas |

## 5. Function reference

### 5.1 `client.go` — raw client

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewClient` | `func NewClient(logger *logging.Logger) *Client` (`client.go:35`) | Builds the production client: endpoint `https://graphql.anilist.co`, `http.Client` with 30s timeout | logger used for all warn/error/info logs | — | `cmd/main.go:195` |
| `doQuery` | `func (c *Client) doQuery(ctx context.Context, query string, variables map[string]interface{}) (*GraphQLResponse, error)` (`client.go:69`) | POSTs a GraphQL query with up to 4 attempts: waits out the shared AniList cooldown, honors `Retry-After`/`X-RateLimit-Reset` on 429 (and sets a provider cooldown), backs off on 5xx, fails fast on other statuses, surfaces the first GraphQL error | variables map per query | wrapped marshal/read errors; `"AniList API rate limited…"`; `"AniList API status N…"`; `"AniList API returned status N…"`; `"GraphQL error: <msg>"`; `"failed to execute request after retries: %w"` | every public method below |
| `waitForCooldown` | `func (c *Client) waitForCooldown(ctx context.Context) error` (`client.go:159`) | Blocks until the process-local AniList cooldown (set by a previous 429) elapses; logs the wait if ≥10ms | — | `ctx.Err()` if cancelled while waiting (`providers/cooldown.go:44-47`) | `doQuery` (`client.go:82`) |
| `rateLimitInfo` | `func rateLimitInfo(resp *http.Response) string` (`client.go:171`) | Formats `X-RateLimit-*` + `Retry-After` headers for logs/errors; empty string if all absent; `-` for missing values | response | — | `doQuery` (`client.go:104`, `client.go:121`, `client.go:134`) |
| `retryDelay` | `func retryDelay(attempt int) time.Duration` (`client.go:182`) | Linear backoff `(attempt+1) * 500ms` | 0-based attempt | — | `doQuery` (`client.go:151`), `rateLimitDelay` fallback (`client.go:207`) |
| `rateLimitDelay` | `func rateLimitDelay(resp *http.Response, attempt int) time.Duration` (`client.go:186`) | Chooses 429 wait: `Retry-After` seconds → HTTP-date → `X-RateLimit-Reset` unix → `retryDelay` fallback | response, attempt | — | `doQuery` (`client.go:107`) |
| `waitForRetry` | `func waitForRetry(ctx context.Context, delay time.Duration) error` (`client.go:210`) | Sleeps `delay` or returns on context cancellation | — | `ctx.Err()` | `doQuery` (`client.go:130`, `client.go:151`) |
| `valueOrDash` | `func valueOrDash(v string) string` (`client.go:219`) | `""` → `"-"` for header display | — | — | `rateLimitInfo` (`client.go:179`) |
| `normalizePageParams` | `func normalizePageParams(page, perPage int) (int, int)` (`client.go:226`) | Clamps `page` to ≥1; `perPage` to [1,50] default 20 | — | — | `SearchMedia`/`BrowseMedia`/`Search*` (`client.go:284`), all `CachedClient` methods, `KeyPopularAnime` (`cache_keys.go:46`) |
| `normalizeMediaType` | `func normalizeMediaType(mediaType string) string` (`client.go:236`) | Empty type defaults to `ANIME` | — | — | `SearchMedia` (`client.go:285`), `GetMedia` (`client.go:317`), `BrowseMedia` (`client.go:339`), `GetPublicUserList` (`client.go:502`) |
| `normalizeBrowseKind` | `func normalizeBrowseKind(kind string) string` (`client.go:243`) | Empty kind defaults to `POPULAR` | — | — | `BrowseMedia` (`client.go:340`) |
| `addEnumVar` | `func addEnumVar(vars map[string]interface{}, key, value string)` (`client.go:250`) | Adds `key→value` to variables only when value non-empty (omits empty enums from the wire) | — | — | `SearchMedia` (`client.go:300-302`), `BrowseMedia` (`client.go:367-369`), `GetPublicUserList` (`client.go:506`) |
| `decodeGraphQLValue` | `func decodeGraphQLValue[T any](value any) (*T, error)` (`client.go:51`) | Marshals then unmarshals an arbitrary value into `T` | — | wrapped marshal/unmarshal errors | **unused** — dead code, kept for potential nested-value decoding |
| `GetAnimeByID` | `func (c *Client) GetAnimeByID(ctx context.Context, id int) (*Media, error)` (`client.go:257`) | Convenience: `GetMedia` with `Type: ANIME, ID: &id` | — | from `GetMedia` | `CachedClient.GetAnimeByID` (`cached_client.go:159`), tests |
| `SearchAnime` | `func (c *Client) SearchAnime(ctx context.Context, query string, page, perPage int) (*Page, error)` (`client.go:262`) | Convenience: `SearchMedia` with `Type: ANIME`, `Sort: [POPULARITY_DESC]` | — | from `SearchMedia` | `CachedClient.SearchAnime` (`cached_client.go:180`) |
| `GetPopularAnime` | `func (c *Client) GetPopularAnime(ctx context.Context, page, perPage int) (*Page, error)` (`client.go:267`) | Convenience: `BrowseMedia` with `Kind: POPULAR`, sort `POPULARITY_DESC` | — | from `BrowseMedia` | `CachedClient.GetPopularAnime` (`cached_client.go:200`) |
| `GetSeasonalAnime` | `func (c *Client) GetSeasonalAnime(ctx context.Context, year int, season string, page, perPage int) (*Page, error)` (`client.go:272`) | Convenience: `BrowseMedia` with `Kind: SEASONAL`, `SeasonYear`, `Season`, sort `POPULARITY_DESC` | — | from `BrowseMedia` | `CachedClient.GetSeasonalAnime` (`cached_client.go:222`) |
| `GetTrendingAnime` | `func (c *Client) GetTrendingAnime(ctx context.Context, page, perPage int) (*Page, error)` (`client.go:277`) | Convenience: `BrowseMedia` with `Kind: TRENDING`, sort `TRENDING_DESC` | — | from `BrowseMedia` | `CachedClient.GetTrendingAnime` (`cached_client.go:242`) |
| `SearchMedia` | `func (c *Client) SearchMedia(ctx context.Context, req MediaSearchRequest) (*Page, error)` (`client.go:282`) | Normalizes page/type/sort (default `POPULARITY_DESC` at `client.go:285-286`), builds full variable map (always includes `seasonYear`, `genres`, `excludedGenres`, `tags`; enums via `addEnumVar`), runs `searchMediaQuery` | `MediaSearchRequest` | from `doQuery`; returns empty `&Page{}` (no error) when `data.Page` is null (`client.go:309-311`) | `CachedClient.SearchMedia` (`cached_client.go:278`), agent `search-anime` tool (`internal/agent/anilist_tools.go:119`) |
| `GetMedia` | `func (c *Client) GetMedia(ctx context.Context, req MediaRequest) (*Media, error)` (`client.go:316`) | Requires `id` or `idMal` (`client.go:318-320`); runs `mediaDetailQuery` with type/id/idMal; nil `data.Media` → `"media not found"` (`client.go:331-333`) | `MediaRequest` | `"media request requires id or idMal"` (`client.go:319`); `"media not found"` (`client.go:332`) | `CachedClient.GetMedia` (`cached_client.go:300`), agent `anime-detail` tool (`internal/agent/anilist_tools.go:168`) |
| `BrowseMedia` | `func (c *Client) BrowseMedia(ctx context.Context, req BrowseRequest) (*Page, error)` (`client.go:338`) | Normalizes page/type/kind; default sort per kind — `TRENDING_DESC` / `SCORE_DESC` / `POPULARITY_DESC` (`client.go:343-351`); `UPCOMING` forces `Status: NOT_YET_RELEASED` if unset (`client.go:354`); runs `browseMediaQuery` | `BrowseRequest` | from `doQuery`; empty `&Page{}` when `data.Page` null (`client.go:376-378`) | `CachedClient.BrowseMedia` (`cached_client.go:344`), agent `browse-anime` tool (`internal/agent/anilist_tools.go:223`) |
| `SearchCharacters` | `func (c *Client) SearchCharacters(ctx context.Context, req CharacterSearchRequest) (*Page, error)` (`client.go:383`) | Normalizes page params; runs `searchCharactersQuery` (sort `SEARCH_MATCH`) | — | from `doQuery`; empty `&Page{}` (`client.go:394-396`) | `CachedClient.SearchCharacters` (`cached_client.go:364`), agent tool (`internal/agent/anilist_tools.go:259`) |
| `GetCharacter` | `func (c *Client) GetCharacter(ctx context.Context, req CharacterRequest) (*Character, error)` (`client.go:401`) | Requires `ID > 0` (`client.go:402-404`); runs `characterDetailQuery`; nil `data.Character` → `"character not found"` (`client.go:412-414`) | — | `"character id is required"` (`client.go:403`); `"character not found"` (`client.go:413`) | `CachedClient.GetCharacter` (`cached_client.go:379`), agent tool (`internal/agent/anilist_tools.go:281`) |
| `SearchStaff` | `func (c *Client) SearchStaff(ctx context.Context, req StaffSearchRequest) (*Page, error)` (`client.go:419`) | Runs `searchStaffQuery` (sort `SEARCH_MATCH`) | — | from `doQuery`; empty `&Page{}` (`client.go:430-432`) | `CachedClient.SearchStaff` (`cached_client.go:399`), agent tool (`internal/agent/anilist_tools.go:304`) |
| `GetStaff` | `func (c *Client) GetStaff(ctx context.Context, req StaffRequest) (*Staff, error)` (`client.go:437`) | Requires `ID > 0` (`client.go:438-440`); runs `staffDetailQuery`; nil → `"staff not found"` (`client.go:448-450`) | — | `"staff id is required"` (`client.go:439`); `"staff not found"` (`client.go:449`) | `CachedClient.GetStaff` (`cached_client.go:414`), agent tool (`internal/agent/anilist_tools.go:326`) |
| `SearchStudios` | `func (c *Client) SearchStudios(ctx context.Context, req StudioSearchRequest) (*Page, error)` (`client.go:455`) | Runs `searchStudiosQuery` (sort `SEARCH_MATCH`) | — | from `doQuery`; empty `&Page{}` (`client.go:466-468`) | `CachedClient.SearchStudios` (`cached_client.go:434`), agent tool (`internal/agent/anilist_tools.go:349`) |
| `GetStudio` | `func (c *Client) GetStudio(ctx context.Context, req StudioRequest) (*Studio, error)` (`client.go:473`) | Requires `ID > 0` (`client.go:474-476`); runs `studioDetailQuery`; nil → `"studio not found"` (`client.go:484-486`) | — | `"studio id is required"` (`client.go:475`); `"studio not found"` (`client.go:485`) | `CachedClient.GetStudio` (`cached_client.go:449`), agent tool (`internal/agent/anilist_tools.go:371`) |
| `GetPublicUserList` | `func (c *Client) GetPublicUserList(ctx context.Context, req PublicUserListRequest) (*Page, error)` (`client.go:491`) | Requires username or userId (`client.go:492-493`); clamps `Limit` to [1,50] default 20 (`client.go:495-496`); hardcodes `page: 1`, `perPage: Limit` (`client.go:503-504`); runs `publicUserListQuery` (sort `UPDATED_TIME_DESC` — `queries.go:467`) | — | `"public user list requires username or userId"` (`client.go:493`); from `doQuery`; empty `&Page{}` (`client.go:512-514`) | `CachedClient.GetPublicUserList` (`cached_client.go:472`), agent tool (`internal/agent/anilist_tools.go:409`) |

### 5.2 `cached_client.go` — cache wrapper

Every `CachedClient` method follows the same pattern: normalize → build `providercache.Request` → `cc.cached(...)` → return typed result. The table lists the operation name, params struct, and TTL for each; the fetch closure always delegates to the corresponding raw method.

| Function | Signature | Operation / params / TTL | Called by |
|----------|-----------|--------------------------|-----------|
| `NewCachedClient` | `func NewCachedClient(client *Client, cache providerCache, logger *logging.Logger) *CachedClient` (`cached_client.go:27`) | wires `raw`, `cache`, `logger`; side effect: `providercache.SetLogger(logger)` (`cached_client.go:28`) | `cmd/main.go:196` |
| `cached` | `func (cc *CachedClient) cached(ctx context.Context, req providercache.Request, fetch func(context.Context) (any, error), target any) error` (`cached_client.go:141`) | `GetOrFetch` then `json.Unmarshal(raw, target)` | every `CachedClient` method |
| `GetAnimeByID` | `func (cc *CachedClient) GetAnimeByID(ctx context.Context, id int) (*Media, error)` (`cached_client.go:150`) | `anime.detail` / `animeDetailRequestParams{ID}` / `TTLAnimeMetadata` (`cached_client.go:154-156`) | `internal/metadata/service.go:152`, `internal/entities/resolver.go:82` |
| `SearchAnime` | `func (cc *CachedClient) SearchAnime(ctx context.Context, query string, page, perPage int) (*Page, error)` (`cached_client.go:165`) | `anime.search` / `animeSearchRequestParams{Query, Page, PerPage, AdultPolicy:"allow"}` / `TTLSearchResults` (`cached_client.go:170-179`) | not currently called outside tests (API search route not wired) |
| `GetPopularAnime` | `func (cc *CachedClient) GetPopularAnime(ctx context.Context, page, perPage int) (*Page, error)` (`cached_client.go:186`) | `anime.popular` / `animeListRequestParams{Page, PerPage, AdultPolicy:"allow"}` / `TTLPopularAnime` (`cached_client.go:191-200`) | `internal/onboarding/service.go:470`, `internal/discover/service.go:748`, cache warmer `cmd/main.go:283` |
| `GetSeasonalAnime` | `func (cc *CachedClient) GetSeasonalAnime(ctx context.Context, year int, season string, page, perPage int) (*Page, error)` (`cached_client.go:206`) | `anime.seasonal` / `animeSeasonalRequestParams{Year, Season, Page, PerPage, AdultPolicy:"allow"}` / `TTLSeasonalAnime` (`cached_client.go:211-221`) | `internal/onboarding/service.go:478`, `internal/discover/service.go:754`, cache warmer `cmd/main.go:303` |
| `GetTrendingAnime` | `func (cc *CachedClient) GetTrendingAnime(ctx context.Context, page, perPage int) (*Page, error)` (`cached_client.go:228`) | `anime.trending` / `animeListRequestParams{…}` / `TTLTrendingAnime` (`cached_client.go:233-242`) | `internal/onboarding/service.go:294`, `internal/onboarding/service.go:463`, `internal/discover/service.go:743`, cache warmer `cmd/main.go:291` |
| `SearchMedia` | `func (cc *CachedClient) SearchMedia(ctx context.Context, req MediaSearchRequest) (*Page, error)` (`cached_client.go:248`) | `media.search` / `mediaSearchRequestParams{…}` / `TTLMediaSearch` (`cached_client.go:254-275`); mirrors raw defaults (type, sort) then forces `AdultPolicy:"allow"` (`cached_client.go:250-253`) | agent `search-anime` tool (`internal/agent/anilist_tools.go:119`) |
| `GetMedia` | `func (cc *CachedClient) GetMedia(ctx context.Context, req MediaRequest) (*Media, error)` (`cached_client.go:284`) | `media.detail` / `mediaRequestParams{Type, ID, IDMal, AdultPolicy:"allow"}` / `TTLMediaDetail` (`cached_client.go:290-299`) | agent `anime-detail` tool (`internal/agent/anilist_tools.go:168`) |
| `BrowseMedia` | `func (cc *CachedClient) BrowseMedia(ctx context.Context, req BrowseRequest) (*Page, error)` (`cached_client.go:306`) | `media.browse` / `browseRequestParams{…}` / `TTLMediaBrowse` (`cached_client.go:312-343`) | agent `browse-anime` tool (`internal/agent/anilist_tools.go:223`) |
| `SearchCharacters` | `func (cc *CachedClient) SearchCharacters(ctx context.Context, req CharacterSearchRequest) (*Page, error)` (`cached_client.go:350`) | `character.search` / `characterSearchRequestParams{Query, Page, PerPage}` / `TTLCharacterSearch` (`cached_client.go:355-364`) | agent tool (`internal/agent/anilist_tools.go:259`) |
| `GetCharacter` | `func (cc *CachedClient) GetCharacter(ctx context.Context, req CharacterRequest) (*Character, error)` (`cached_client.go:370`) | `character.detail` / `characterRequestParams{ID}` / `TTLCharacterDetail` (`cached_client.go:375-381`) | agent tool (`internal/agent/anilist_tools.go:281`) |
| `SearchStaff` | `func (cc *CachedClient) SearchStaff(ctx context.Context, req StaffSearchRequest) (*Page, error)` (`cached_client.go:385`) | `staff.search` / `staffSearchRequestParams{…}` / `TTLStaffSearch` (`cached_client.go:390-403`) | agent tool (`internal/agent/anilist_tools.go:304`) |
| `GetStaff` | `func (cc *CachedClient) GetStaff(ctx context.Context, req StaffRequest) (*Staff, error)` (`cached_client.go:405`) | `staff.detail` / `staffRequestParams{ID}` / `TTLStaffDetail` (`cached_client.go:410-418`) | agent tool (`internal/agent/anilist_tools.go:326`) |
| `SearchStudios` | `func (cc *CachedClient) SearchStudios(ctx context.Context, req StudioSearchRequest) (*Page, error)` (`cached_client.go:420`) | `studio.search` / `studioSearchRequestParams{…}` / `TTLStudioSearch` (`cached_client.go:425-438`) | agent tool (`internal/agent/anilist_tools.go:349`) |
| `GetStudio` | `func (cc *CachedClient) GetStudio(ctx context.Context, req StudioRequest) (*Studio, error)` (`cached_client.go:440`) | `studio.detail` / `studioRequestParams{ID}` / `TTLStudioDetail` (`cached_client.go:445-453`) | agent tool (`internal/agent/anilist_tools.go:371`) |
| `GetPublicUserList` | `func (cc *CachedClient) GetPublicUserList(ctx context.Context, req PublicUserListRequest) (*Page, error)` (`cached_client.go:455`) | `user.media_list` / `publicUserListRequestParams{…}` / `TTLUserMediaList` (`cached_client.go:461-471`) | agent tool (`internal/agent/anilist_tools.go:409`) |
| `CurrentSeason` | `func CurrentSeason() (int, string)` (`cached_client.go:477`) | UTC month → `(year, WINTER|SPRING|SUMMER|FALL)`; note fall-through covers months 10-12 (`cached_client.go:478-487`) | cache warmer `cmd/main.go:298`, `cmd/main.go:302` |
| `normalizeLimit` | `func normalizeLimit(limit int) int` (`cached_client.go:134`) | clamps to [1,50] default 20 — duplicates `GetPublicUserList`'s inline clamp (`client.go:495-496`) | `GetPublicUserList` (`cached_client.go:457`) |

### 5.3 `cache_keys.go` — key helpers and TTL constants

| Function | Signature | What it does | Called by |
|----------|-----------|--------------|-----------|
| `KeyAnimeByID` | `func KeyAnimeByID(id int) string` (`cache_keys.go:37`) | Legacy key `anilist:anime:%d` | **no callers** (dead) |
| `KeySearchAnime` | `func KeySearchAnime(query string, page, perPage int) string` (`cache_keys.go:41`) | Legacy key `anilist:search:%s:page:%d:perpage:%d` | **no callers** (dead) |
| `KeyPopularAnime` | `func KeyPopularAnime(page, perPage int) string` (`cache_keys.go:45`) | Normalizes then hashes `anime.popular` params → canonical Redis key | cache warmer `cmd/main.go:281` |
| `KeySeasonalAnime` | `func KeySeasonalAnime(year int, season string, page, perPage int) string` (`cache_keys.go:54`) | Hashes `anime.seasonal` params | cache warmer `cmd/main.go:299` |
| `KeyTrendingAnime` | `func KeyTrendingAnime(page, perPage int) string` (`cache_keys.go:65`) | Hashes `anime.trending` params | cache warmer `cmd/main.go:289` |
| `KeyMediaSearch` / `KeyMediaDetail` / `KeyMediaBrowse` / `KeyCharacterSearch` / `KeyCharacterDetail` / `KeyStaffSearch` / `KeyStaffDetail` / `KeyStudioSearch` / `KeyStudioDetail` / `KeyPublicUserList` | `func Key…(req …Request) string` (`cache_keys.go:74-112`) | Hash the given request struct under the matching operation name | **no current callers** — consistency helpers for tests/ops (only the three warmer keys are validated in `cache_keys_test.go`) |
| `providerCacheKey` | `func providerCacheKey(operation string, params any) string` (`cache_keys.go:114`) | `RequestHash` → `RedisKey`; **panics** on hash failure (`cache_keys.go:120-121`) | all key helpers above |

## 6. Dependencies

**Internal packages**
- `internal/providercache` — the cache service: `GetOrFetch` (`providercache/service.go:137`), `RequestHash` (`service.go:303`), `RedisKey` (`service.go:313`). Constructed in `cmd/main.go:184` with a `GoRedisCache` (Redis client, `service.go:45-59`) and the postgres `queries` as the store.
- `internal/providers` — *cooldown state only*: `providerstate.SetCooldown` / `WaitForCooldown` (`providers/cooldown.go:25`, `providers/cooldown.go:19`) with `ProviderAniList = "anilist"` (`providers/types.go:13`). The OAuth/token code (`providers/anilist.go`) is *not* used by this module — it's the connect-flow sibling that talks to the same API with `Authorization: Bearer` (`providers/anilist.go:120`).
- `internal/logging` — structured logger injected via `NewClient`/`NewCachedClient`.

**External libraries** — only the Go stdlib (`net/http`, `encoding/json`, `time`, …) inside this module. Redis and pgx enter through `providercache`.

**DB table** — `provider_api_cache` (migration `00003_provider_api_cache.sql`): unique `(provider, operation, request_hash)`, `provider IN ('tmdb','anilist')`; the sqlc-generated accessors (`GetFreshProviderAPICache`, `GetStaleProviderAPICache`, `UpsertProviderAPICache`, `DeleteExpiredProviderAPICache` — SQL in `internal/adapters/postgres/queries/provider_api_cache.sql`) are consumed via the `Store` interface (`providercache/service.go:61-66`). Generated code is produced by sqlc from that SQL — do not edit by hand.

**Redis keys** — `provider_api:v1:anilist:<operation>:<sha256-hash>` (`providercache/service.go:313-315`); also the legacy-but-unused `anilist:anime:<id>` / `anilist:search:…` patterns (`cache_keys.go:38`, `cache_keys.go:42`).

**External API** — `https://graphql.anilist.co` (`client.go:18`), unauthenticated GraphQL POSTs.

## 7. Gotchas & design decisions

1. **Two cache-key schemes; the legacy one is dead.** `KeyAnimeByID` and `KeySearchAnime` (`cache_keys.go:37-43`) build human-readable keys that are never used. All live traffic goes through `providerCacheKey` → hashed `provider_api:v1:` keys (`cache_keys.go:114-123`). `cache_keys_test.go` exists precisely to keep the active helpers honest against `providercache`'s hashing.

2. **Stale data can be served for ~8 days.** Fresh TTL (2–26h) plus `anilistCacheStaleTTL` of 7 days (`cache_keys.go:34`) means a popular list that AniList stops answering for could be served stale for up to a week past its 26h freshness. The comment at `cache_keys.go:12-13` explains the design: freshness windows are kept short *because* staleness windows are long. `GetOrFetch` also prefers stale data over failure on live-fetch error (`providercache/service.go:184-193`) — a soft-failover design, not a bug.

3. **`adult_policy:"allow"` is a cache-key discriminator, not a filter.** Every `CachedClient` media method stamps `AdultPolicy: "allow"` into the hashed params (`cached_client.go:175`, `cached_client.go:251`, …) and the raw client never filters adult content — `isAdult` is simply a returned field (`queries.go:29`). So adult titles reach consumers unfiltered; if product policy requires filtering, it must happen in consumers (nothing in metadata/entities/onboarding/discover currently filters on `isAdult`).

4. **Cooldowns are process-local.** 429s set a cooldown in a mutex-guarded in-memory map (`providers/cooldown.go:9-34`). With multiple API replicas, each instance learns its own cooldown — a thundering herd can still hit AniList once per replica. No Redis-backed cooldown exists. (`ponytail:` in-process cooldown; move to Redis if multi-replica 429 pressure appears.)

5. **`perPage` is capped at 50** (`client.go:230`), and `GetPublicUserList` silently clamps `Limit` to [1,50] default 20 (`client.go:495-496`) with `page` hardcoded to 1 (`client.go:503`) — the public-list snapshot is deliberately a single-page view.

6. **`UPCOMING` browse implies `NOT_YET_RELEASED`** (`client.go:354`) — AniList's `UPCOMING` season bucket alone would otherwise include currently-airing shows.

7. **Empty results are `&Page{}`, not errors.** All list methods return an empty `Page` when `data.Page` is null (`client.go:309-311`, `client.go:376-378`, …), while detail methods return explicit `"… not found"` errors (`client.go:332`, `client.go:413`, …). Callers must distinguish "no results" from "upstream failed".

8. **`NewCachedClient` has a global side effect** — it calls `providercache.SetLogger` (`cached_client.go:28`), mutating package-level logger state in `providercache` (`providercache/service.go:83`). Fine at startup (`cmd/main.go:196`), surprising if you construct two cached clients with different loggers.

9. **Postgres cache writes are best-effort.** `persistFetchedValue` ignores `UpsertProviderAPICache` errors and returns the fetched payload anyway (`providercache/service.go:296-300`) — a DB hiccup degrades caching but never fails a request.

10. **The retry loop is 4 attempts, not 3.** `maxRetries = 3` (`client.go:20`) but the loop is `attempt := 0; attempt <= maxRetries` (`client.go:81`), so there are 4 HTTP attempts per call. Backoff on 5xx is linear 500ms/1s/1.5s (`client.go:182-184`); 429s wait out the server-suggested delay (up to `Retry-After`/reset time, `client.go:186-208`).

11. **Dead code kept around:** `decodeGraphQLValue` (`client.go:51`) has no callers; `MediaPage` alias (`models.go:31`) is unused; the 10 `Key*` helpers other than the three warmer keys have no callers. Harmless, but they're the first candidates for deletion.

12. **No auth header, ever.** The raw client sets only `Content-Type`, `Accept`, and `User-Agent` (`client.go:90-92`). AniList tokens obtained via `internal/providers` are never attached here — this module is strictly the public read path. If authenticated queries (e.g. private list access) are ever needed, they belong in a separate client or a token-injecting variant.

## 8. Tests

Three test files, all in-package, no external test dependencies beyond `httptest`:

- **`client_test.go`** (178 lines) — spins up `httptest` servers that assert on the *wire request*: query contains the `isAdult` field (`client_test.go:22-24`), variable values (`client_test.go:25-28`), and — the interesting one — `TestClient_MediaRequestsOmitEmptyEnumVars` (`client_test.go:74-171`) which verifies empty `format`/`status`/`season` variables are omitted from the request body while non-empty ones are sent.
- **`cached_client_test.go`** (440 lines) — uses `fakeProviderCache` (records the last `providercache.Request`, counts fetch calls, `cached_client_test.go:16-36`) and `assertAniListCachedRequest` (`cached_client_test.go:51-80`) to assert, per method: exactly one fetch call, `ProviderAniList`, exact operation name, byte-exact JSON params (e.g. `{"id":42}`), exact TTL, and the 7-day stale TTL. `TestCachedClient_NewOperations` (`cached_client_test.go:214-435`) covers all ten broader methods table-driven.
- **`cache_keys_test.go`** (75 lines) — `TestAniListCacheKeyHelpersMatchProviderCacheRedisKeys` (`cache_keys_test.go:9-68`) recomputes the expected key via `RequestHash` + `RedisKey` and asserts the helpers agree; uses `t.Parallel()`.

Run with `cd api && go test ./internal/anilist/`. The raw-client retry/429 paths and `CurrentSeason` boundaries are *not* unit-tested (the retry loop is exercised only implicitly via the happy path).

## Related docs

- [schema.md](./schema.md) — `provider_api_cache` table (`schema.md:395-410`) backing the cache layer
- [providers.md](./providers.md) — AniList OAuth connect flow and token storage (the auth sibling of this read-only client)
- [tmdb.md](./tmdb.md) — the twin client for movie/TV metadata, sharing the same `providercache` machinery
