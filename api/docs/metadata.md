# metadata — provider-backed title metadata enrichment with a three-tier cache and background refresh

> `internal/metadata/` is the module that turns raw TMDB/AniList responses into a single unified `TitleMetadata` shape (the "normalized title projection" layered on top of provider responses, docs/ARCHITECTURE.md:301) and serves it through a three-tier cache: Redis → Postgres `title_metadata_cache` → live provider fetch. A background `Refresher` keeps airing/upcoming entries current on an hourly sweep using staleness rules that live in SQL. The module is a cache-and-map layer only — it holds no canonical title identity (that is `internal/entities`' job) and never talks to TMDB/AniList directly; it goes through the cached clients, so provider traffic is additionally absorbed by the `provider_api_cache` layer.
> Status note: actively used — wired in `cmd/main.go:317-318` (service + handler) and `cmd/main.go:386-387` (refresher), routed at `cmd/api.go:189-192` (`GET /api/v1/metadata/{provider}/{id}`, auth required), consumed in-process by entities (backdrop resolution, `entities/service.go:330`) and discover (candidate warming, `discover/service.go:688`).

## 1. Overview

Milo pulls title data from two providers — TMDb for western movies/TV and AniList for anime (docs/ARCHITECTURE.md:294-295) — each with its own response shapes, ID spaces, and status vocabularies. The metadata module exists so every other surface (entities detail pages, discover, the agent's title tools) can ask for "the metadata of this title" once and get a uniform `TitleMetadata` struct (`models.go:8-43`) with normalized `status`, a 0–10 `rating`, poster/backdrop URLs, genres, and airing info — regardless of provider. It is the implementation of the design note that `title_metadata_cache` is "the normalized title projection/cache layered on top of provider responses" (docs/ARCHITECTURE.md:301) and that the cache identity is type-aware (docs/API_IMPLEMENTATION.md:120).

The core service (`service.go`) implements a strict three-tier read ladder: Redis (hot, 24h TTL, `cache_keys.go:10`), then the `title_metadata_cache` Postgres table, then the provider itself. On a full miss it fetches from the provider, persists the row (upsert, `metadata_cache.sql:5-17`), and warms Redis *synchronously* before returning — so a caller that receives metadata can rely on both caches already being warm (a behavior the tests pin down, `service_test.go:45`, `service_test.go:97`). The HTTP surface is one authenticated endpoint, `GET /api/v1/metadata/{provider}/{id}?title_type=`, which also supports TMDB lookups without a type by trying `movie` first, then `tv` (`service.go:99-111`) — the compatibility behavior documented in docs/API_IMPLEMENTATION.md:122.

On top of the read path sits the `Refresher` (`refresher.go`): a background goroutine started at boot (`cmd/main.go:386-387`) that every hour asks Postgres for up to 50 stale airing/upcoming rows (`metadata_cache.sql:19-27`) and re-fetches them from the providers with 5-way concurrency, then rewrites both Postgres and Redis. This is what keeps `next_airing_at` and episode counts fresh for currently-airing content without any request having to block on a provider call. The mapper file (`mapper.go`) contains all the provider→unified conversion logic, including the status-vocabulary translations that make "currently airing" mean the same thing for an AniList `RELEASING` show and a TMDB `Returning Series`.

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/metadata/service.go` | 241 | `Service` — the three-tier cache ladder (`GetMetadata`), provider dispatch (`fetchFromProvider`), Postgres/Redis persistence, title-type normalization, sentinel errors |
| `internal/metadata/mapper.go` | 248 | Provider→`TitleMetadata` converters: AniList Media, TMDB movie/TV details, plus two unused list-row mappers |
| `internal/metadata/refresher.go` | 161 | `Refresher` — hourly background sweep of stale airing/upcoming rows with a concurrency-bounded refresh; also a dead `shouldRefresh` helper |
| `internal/metadata/handler.go` | 50 | `Handler` — one HTTP handler for `GET /metadata/{provider}/{id}` and an unused `RegisterRoutes` |
| `internal/metadata/models.go` | 58 | `TitleMetadata` (the unified shape), plus two unused structs `MetadataKey` and `DiscoverFilters` |
| `internal/metadata/cache_keys.go` | 16 | `MetadataTTL` (24h) and the `metadata:<provider>:<id>:<type>` Redis key builder |
| `internal/metadata/service_test.go` | 153 | miniredis + stub-querier tests pinning synchronous Redis warming on both the provider-fetch and Postgres-hit paths |

## 3. Key flows

### Flow 1 — HTTP request through the three-tier ladder

```
GET /api/v1/metadata/{provider}/{id}?title_type=movie      (cmd/api.go:191, auth at :190)
  └─ Handler.GetMetadata (handler.go:26)
       ├─ provider/id from URL params, title_type from query (handler.go:27-30)
       └─ Service.GetMetadata (service.go:48)
            ├─ tmdb + no title_type?  → getTMDBMetadataWithoutType (service.go:49-51)
            ├─ normalizeTitleType (service.go:53)   e.g. "series"/"tv_show" → "tv" (service.go:233-234)
            └─ getMetadataForTitleType (service.go:58)
                 1. Redis GET metadata:tmdb:42:movie (service.go:63-71)
                    │  hit → unmarshal, return (service.go:66-68)
                    │  non-Nil error → warn, continue to PG (service.go:69-71)
                 2. Postgres GetCachedMetadata (service.go:74-79, query metadata_cache.sql:1-3)
                    │  hit → warm Redis synchronously, return (service.go:76-78)
                 3. fetchFromProvider (service.go:83-86)
                    │  anilist → GetAnimeByID (service.go:152) → MapAniListToMetadata
                    │  tmdb movie → GetMovieByID (service.go:165) → MapTMDBMovieDetailsToMetadata
                    │  tmdb tv    → GetTVShowByID (service.go:171) → MapTMDBTVShowDetailsToMetadata
                    └─ storeInPostgres (service.go:89-91, upsert metadata_cache.sql:5-17)
                       warmRedis (service.go:94, TTL 24h cache_keys.go:10)
                 4. return *TitleMetadata
  └─ JSON encode (handler.go:43-44)
```

Error paths: `ErrInvalidProvider`/`ErrInvalidTitleType` (both possible from `normalizeTitleType`, `service.go:222-240`, or the tmdb-type switch at `service.go:177, 180`) → HTTP 400 (`handler.go:34-36`). Everything else — provider fetch failures, invalid numeric IDs (`service.go:148-150, 158-160`), PG/Redis errors, and even `ErrNotFound` when a type-less TMDB lookup misses both movie and tv — → HTTP 500 (`handler.go:38-40`).

### Flow 2 — Type-less TMDB lookup (compatibility fallback)

When `title_type` is omitted for `tmdb`, `GetMetadata` routes to `getTMDBMetadataWithoutType` (`service.go:49-51, 99-111`): it runs the full three-tier ladder for `movie` first, then `tv` (`service.go:102`), returning the first success. If both miss, it returns the last ladder error — for an unknown TMDB id that is the wrapped provider error (`service.go:85`), not `ErrNotFound`; the `ErrNotFound` seed at `service.go:100` is effectively unreachable because the ladder itself never returns it. Either way the handler maps the failure to HTTP 500 (see §7). AniList requests never need a type: `normalizeTitleType` maps empty/`anime` to `anime` (`service.go:225-226`).

### Flow 3 — Background refresh of stale airing/upcoming content

```
cmd/main.go:387  go metadataRefresher.Start(ctx)      (NewRefresher at main.go:386)
  └─ Refresher.Start (refresher.go:38)
       ├─ one immediate refreshStaleContent at boot (refresher.go:42)
       └─ hourly ticker (refreshInterval = 1h, refresher.go:13, 44-56)
            └─ refreshStaleContent (refresher.go:68)
                 ├─ GetStaleAiringMetadata(ctx, 50)     (refresher.go:72; SQL metadata_cache.sql:19-27)
                 │    rows where status IN ('airing','upcoming') AND
                 │      next_airing_at < NOW()                       (metadata_cache.sql:23)
                 │      OR airing, no next_airing, fetched > 24h ago (metadata_cache.sql:24)
                 │      OR upcoming, no next_airing, fetched > 7d ago (metadata_cache.sql:25)
                 ├─ no rows → done (refresher.go:78-81)
                 └─ fan out with a 5-slot semaphore (refreshConcurrency, refresher.go:15, 86-99)
                      └─ refreshItem (refresher.go:106)
                           ├─ fetchFromProvider (bypasses the metadata module's own caches) (refresher.go:112)
                           ├─ storeInPostgres → upsert bumps fetched_at/updated_at (refresher.go:122; metadata_cache.sql:11-16)
                           └─ warmRedis (refresher.go:128-129)
```

Notes: the sweep only ever sees rows that already exist (a row is created on first successful request, Flow 1), and it only re-fetches *airing/upcoming* rows — completed/released rows are never touched by the refresher because the SQL `WHERE` excludes them (`metadata_cache.sql:21`). `Stop` (`refresher.go:62-65`) closes `stopCh` and waits on `wg`, but the goroutine launched at `cmd/main.go:387` never calls it — in practice shutdown relies on ctx cancellation (`refresher.go:49-51`).

### Flow 4 — In-process consumers (entities backdrop, discover warming)

Two services call `GetMetadata` directly instead of going through the HTTP route:

- **entities** — `resolveBackdropURL` (`entities/service.go:318-338`) needs a backdrop for a canonical title: it iterates the title's `tmdb` provider mappings (`entities/service.go:325-328`) and asks the metadata service for cached metadata, using the non-empty `BackdropURL` when present (`entities/service.go:329-334`), before falling back to a direct TMDB fetch. The dependency is the narrow `MetadataFetcher` interface (`entities/service.go:21-23`), satisfied by `metadata.Service` (via `NewService` wiring at `cmd/main.go:321`).
- **discover** — `refreshCandidates` (`discover/service.go:688`) calls `GetMetadata` for each refresh candidate purely as a cache warmer: the return value is discarded; only errors are recorded. Backed by the `metadataWarmer` interface (`discover/service.go:95-97`).

## 4. Key types

| Type | Where | Meaning |
|------|-------|---------|
| `TitleMetadata` | `models.go:8-43` | The unified shape every consumer sees. `ProviderID`/`Provider`/`TitleType` form the cache identity triple; `Status` is the normalized vocabulary (`released`, `completed`, `airing`, `upcoming`, `cancelled`, `hiatus`, `unknown` — matching the DB check, 00001_initial_schema.sql:249); `NextAiring` powers the stale sweep; `FetchedAt` is stamped at mapping time. **`ID` (`models.go:10`) is never set by any mapper** — the JSON `id` field is always `""` (see §7). |
| `Service` | `service.go:23-29` | `redis *redis.Client`, `db postgres.Querier`, `tmdb tmdb.TMDBClient`, `anilist anilist.AniListClient`, `logger *logging.Logger`. Constructed once in `cmd/main.go:317` with the cached TMDB/AniList clients (`cmd/main.go:192, 196`). |
| `Refresher` | `refresher.go:19-26` | `service *Service`, `db postgres.Querier`, `logger`, plus `stopCh chan struct{}` and a `wg sync.WaitGroup`. Constructed at `cmd/main.go:386`. |
| `Handler` | `handler.go:13-16` | `service *Service`, `logger`. Constructed at `cmd/main.go:318`. |
| `MetadataKey` | `models.go:46-50` | `{Provider, ProviderID, TitleType}` — **dead code**, no callers; the live identity triple is expressed inline via `postgres.GetCachedMetadataParams`/`RedisKey`. |
| `DiscoverFilters` | `models.go:53-58` | **Dead code** — no callers; discover has its own filter types. |
| `MetadataTTL` | `cache_keys.go:10` | `24 * time.Hour` — Redis TTL for title metadata. |
| `ErrNotFound` / `ErrInvalidProvider` / `ErrInvalidTitleType` | `service.go:19, 20, 21` | Package sentinel errors; the latter two map to HTTP 400 (`handler.go:34-36`), `ErrNotFound` does not (→ 500). |

## 5. Function reference

### `internal/metadata/service.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewService` | `NewService(redisClient *redis.Client, db postgres.Querier, tmdbClient tmdb.TMDBClient, anilistClient anilist.AniListClient, logger *logging.Logger) *Service` (`service.go:31-45`) | Stores the five collaborators on the `Service` | — | — | `cmd/main.go:317` |
| `GetMetadata` | `(s *Service) GetMetadata(ctx context.Context, provider, providerID, titleType string) (*TitleMetadata, error)` (`service.go:47-59`) | Entry point. TMDB without a type → movie-then-tv fallback (`service.go:49-51`); otherwise normalizes the type and runs the three-tier ladder | provider ∈ `tmdb`/`anilist`; `titleType` may be `""`/`anime` for anilist, `movie`/`tv`/`series`/`tv_show` for tmdb | `ErrInvalidProvider`, `ErrInvalidTitleType` (from `normalizeTitleType`), `ErrNotFound`, wrapped provider errors | handler (`handler.go:32`), entities (`entities/service.go:330`), discover (`discover/service.go:688`) |
| `getMetadataForTitleType` | `(s *Service) getMetadataForTitleType(ctx context.Context, provider, providerID, titleType string) (*TitleMetadata, error)` (`service.go:61-97`) | The ladder: Redis (`service.go:66-71`) → Postgres (`service.go:74-79`) → provider fetch + `storeInPostgres` + `warmRedis` (`service.go:83-94`). **Side effects:** PG upsert and Redis write on every provider miss; Redis write on every PG hit | — | propagates Redis/PG/provider errors; wraps provider errors with `"failed to fetch from provider: %w"` (`service.go:85`) | `GetMetadata` (`service.go:58`), `getTMDBMetadataWithoutType` (`service.go:103`) |
| `getTMDBMetadataWithoutType` | `(s *Service) getTMDBMetadataWithoutType(ctx context.Context, providerID string) (*TitleMetadata, error)` (`service.go:99-111`) | Runs the ladder for `"movie"` then `"tv"`, returns first success | providerID (TMDB numeric id as string) | last error, seeded `ErrNotFound` (`service.go:100`) | `GetMetadata` (`service.go:50`) |
| `getFromRedis` | `(s *Service) getFromRedis(ctx context.Context, key string) (*TitleMetadata, error)` (`service.go:113-125`) | `GET` + `json.Unmarshal` into `TitleMetadata` | key from `RedisKey` | raw Redis errors incl. `redis.Nil` on miss | `getMetadataForTitleType` (`service.go:66`) |
| `getFromPostgres` | `(s *Service) getFromPostgres(ctx context.Context, provider, providerID, titleType string) (*TitleMetadata, error)` (`service.go:127-143`) | `GetCachedMetadata` on the lookup triple, then unmarshal `Payload` (`service.go:128, 138`) | — | PG errors (`pgx.ErrNoRows` on miss) and JSON errors | `getMetadataForTitleType` (`service.go:74`) |
| `fetchFromProvider` | `(s *Service) fetchFromProvider(ctx context.Context, provider, providerID, titleType string) (*TitleMetadata, error)` (`service.go:145-182`) | Dispatches to the providers: anilist → `GetAnimeByID` + `MapAniListToMetadata` (`service.go:152, 156`); tmdb movie/tv → `GetMovieByID`/`GetTVShowByID` + the Details mappers (`service.go:165, 169, 171, 175`). Parses `providerID` with `strconv.Atoi` first (`service.go:148, 158`) | — | `"invalid AniList ID: %w"`/`"invalid TMDB ID: %w"` (`service.go:150, 160`), `ErrInvalidTitleType` (`service.go:177`), `ErrInvalidProvider` (`service.go:180`), provider errors | `getMetadataForTitleType` (`service.go:83`), `Refresher.refreshItem` (`refresher.go:112`) |
| `storeInPostgres` | `(s *Service) storeInPostgres(ctx context.Context, metadata *TitleMetadata) error` (`service.go:184-208`) | Marshals the payload, converts `NextAiring` to `pgtype.Timestamptz` (`service.go:191-197`), runs `UpsertCachedMetadata` (`service.go:199-206`) — the SQL also sets `fetched_at = NOW()` and `updated_at = NOW()` on conflict (`metadata_cache.sql:15-16`) | — | marshal errors; PG errors | `getMetadataForTitleType` (`service.go:89`), `Refresher.refreshItem` (`refresher.go:122`) |
| `warmRedis` | `(s *Service) warmRedis(ctx context.Context, key string, metadata *TitleMetadata)` (`service.go:210-220`) | `SET key payload EX 24h`; failures are only logged (`service.go:213-214, 217-218`) — no error return | key, metadata | none (logs) | `getMetadataForTitleType` (`service.go:77, 94`), `Refresher.refreshItem` (`refresher.go:129`) |
| `normalizeTitleType` | `normalizeTitleType(provider, titleType string) (string, error)` (`service.go:222-240`) | anilist: `""`/`anime` → `anime` (`service.go:225-226`); tmdb: `movie` → `movie`, `tv`/`series`/`tv_show` → `tv` (`service.go:231-234`) | — | `ErrInvalidTitleType`, `ErrInvalidProvider` | `GetMetadata` (`service.go:53`) |

### `internal/metadata/mapper.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `MapAniListToMetadata` | `MapAniListToMetadata(al *anilist.Media) *TitleMetadata` (`mapper.go:12-55`) | AniList Media → unified. Title: English, falling back to Romaji (`mapper.go:13-16`); `NextAiringEpisode.AiringAt` (unix) → `NextAiring` (`mapper.go:19-22`); year from `SeasonYear` else `StartDate.Year` (`mapper.go:24-29`); `AverageScore` ÷ 10 → 0–10 rating (`mapper.go:31-34`); status via `mapAniListStatus` (`mapper.go:47`); `OriginalTitle` = Native title, `BackdropURL` = banner image (`mapper.go:40, 44`) | `*anilist.Media` | — (never errors) | `fetchFromProvider` (`service.go:156`) |
| `mapAniListStatus` | `mapAniListStatus(status string) string` (`mapper.go:57-72`) | AniList vocab → unified: `FINISHED`→`completed`, `RELEASING`→`airing`, `NOT_YET_RELEASED`→`upcoming`, `CANCELLED`→`cancelled`, `HIATUS`→`hiatus`, else `unknown` (`mapper.go:59-68`) | — | — | `MapAniListToMetadata` (`mapper.go:47`) |
| `MapTMDBMovieToMetadata` | `MapTMDBMovieToMetadata(movie *tmdb.Movie) *TitleMetadata` (`mapper.go:75-100`) | Maps a lightweight discover-list `Movie` (no synopsis, hardcoded `status: "released"`, `mapper.go:93, 97`); poster via `tmdb.GetPosterURL` (`mapper.go:86`) | `*tmdb.Movie` | — | **no callers** — dead code (see §7) |
| `MapTMDBTVShowToMetadata` | `MapTMDBTVShowToMetadata(show *tmdb.TVShow) *TitleMetadata` (`mapper.go:103-128`) | Same shape for the TV list row; year from `FirstAirDate` (`mapper.go:106-109`) | `*tmdb.TVShow` | — | **no callers** — dead code (see §7) |
| `MapTMDBMovieDetailsToMetadata` | `MapTMDBMovieDetailsToMetadata(movie *tmdb.MovieDetails) *TitleMetadata` (`mapper.go:131-185`) | Full movie detail: year from `ReleaseDate` prefix (`mapper.go:132-137`), poster **and backdrop** via `GetPosterURL` (`mapper.go:139-147`), genre names (`mapper.go:149-152`), status mapping `Released`→`released`, `Post Production`/`In Production`→`upcoming`, else `unknown` (`mapper.go:154-164`), `Runtime` pointer, `Popularity` truncated to int (`mapper.go:166-167`) | `*tmdb.MovieDetails` | — | `fetchFromProvider` (`service.go:169`) |
| `MapTMDBTVShowDetailsToMetadata` | `MapTMDBTVShowDetailsToMetadata(show *tmdb.TVShowDetails) *TitleMetadata` (`mapper.go:188-248`) | Full TV detail: runtime = **first** `EpisodeRunTime` entry, defaulting 0 (`mapper.go:211-214`); status `Ended`→`completed`, `Canceled`→`cancelled`, `Returning Series`→`airing`, else `unknown` (`mapper.go:216-226`); `EpisodeCount` from `NumberOfEpisodes` (`mapper.go:228`); genre names + both image URLs | `*tmdb.TVShowDetails` | — | `fetchFromProvider` (`service.go:175`) |

### `internal/metadata/refresher.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewRefresher` | `NewRefresher(service *Service, db postgres.Querier, logger *logging.Logger) *Refresher` (`refresher.go:28-35`) | Builds the refresher with a fresh `stopCh` | — | — | `cmd/main.go:386` |
| `Start` | `(r *Refresher) Start(ctx context.Context)` (`refresher.go:38-59`) | Runs one sweep immediately (`refresher.go:42`), then every `refreshInterval` (1h, `refresher.go:13`); exits on `ctx.Done()` or `stopCh` (`refresher.go:49-56`) | — | — (logs) | `cmd/main.go:387` (`go metadataRefresher.Start(ctx)`) |
| `Stop` | `(r *Refresher) Stop()` (`refresher.go:62-65`) | Closes `stopCh`, waits for in-flight sweeps via `wg` | — | — | **no callers** — shutdown relies on ctx cancellation |
| `refreshStaleContent` | `(r *Refresher) refreshStaleContent(ctx context.Context)` (`refresher.go:68-103`) | Fetches up to `batchSize` (50, `refresher.go:14`) stale rows via `GetStaleAiringMetadata` (`refresher.go:72`), then fans each row out to `refreshItem` under a `refreshConcurrency` (5, `refresher.go:15`) semaphore (`refresher.go:86-99`); waits for all (`refresher.go:101`) | — | PG error → logged, sweep aborted (`refresher.go:73-76`) | `Start` (`refresher.go:42, 56`) |
| `refreshItem` | `(r *Refresher) refreshItem(ctx context.Context, cached postgres.TitleMetadataCache)` (`refresher.go:106-135`) | Re-fetches one row straight from the provider via `fetchFromProvider` (bypasses the module's own caches, `refresher.go:112`), upserts to Postgres (`refresher.go:122`), warms Redis (`refresher.go:128-129`) | `cached` row from the stale sweep | provider/PG errors → logged, item skipped (`refresher.go:113-119, 122-125`) | `refreshStaleContent` (`refresher.go:97`) |
| `shouldRefresh` | `shouldRefresh(cached *TitleMetadata) bool` (`refresher.go:139-161`) | In-Go staleness decision: completed/released never (`refresher.go:141-143`); airing with past `NextAiring` yes (`refresher.go:146-148`); upcoming >7d (`refresher.go:151-153`); airing without next-airing >24h (`refresher.go:156-158`) | — | — | **no callers** — dead code; the live staleness rules are the SQL ones (see §7) |

### `internal/metadata/handler.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewHandler` | `NewHandler(service *Service, logger *logging.Logger) *Handler` (`handler.go:18-23`) | Constructs the handler | — | — | `cmd/main.go:318` |
| `GetMetadata` | `(h *Handler) GetMetadata(w http.ResponseWriter, r *http.Request)` (`handler.go:26-45`) | Reads `provider`/`id` URL params + `title_type` query (`handler.go:27-30`), calls `service.GetMetadata`, encodes the result as JSON (`handler.go:43-44`) | — | 400 for `ErrInvalidProvider`/`ErrInvalidTitleType` (`handler.go:34-36`); 500 `"Failed to get metadata"` otherwise (`handler.go:38-40`) | route `cmd/api.go:191` |
| `RegisterRoutes` | `(h *Handler) RegisterRoutes(r chi.Router)` (`handler.go:48-50`) | Registers `GET /metadata/{provider}/{id}` | — | — | **no callers** — routes are wired directly in `cmd/api.go:189-192` (see §7) |

### `internal/metadata/cache_keys.go`

| Function / const | Signature | What it does | Used by |
|------------------|-----------|--------------|---------|
| `MetadataTTL` | `const MetadataTTL = 24 * time.Hour` (`cache_keys.go:10`) | Redis TTL for title-metadata entries | `warmRedis` (`service.go:217`) |
| `RedisKey` | `RedisKey(provider, providerID, titleType string) string` (`cache_keys.go:14-16`) | `metadata:<provider>:<providerID>:<titleType>` | `getMetadataForTitleType` (`service.go:63`), `refreshItem` (`refresher.go:128`), tests (`service_test.go:82, 140`) |

### Generated code

The DB access is generated by sqlc from `internal/adapters/postgres/queries/metadata_cache.sql`, do not edit: `GetCachedMetadata` (`metadata_cache.sql:1-3`), `UpsertCachedMetadata` (upsert on the `(provider, provider_id, title_type)` unique key, `metadata_cache.sql:5-17`), `GetStaleAiringMetadata` (the stale sweep, `metadata_cache.sql:19-27`), and `DeleteCachedMetadata` (`metadata_cache.sql:29-31` — no Go caller; the generated functions live in `internal/adapters/postgres/*.sql.go`).

## 6. Dependencies

**Internal packages**
- `internal/adapters/postgres` — the sqlc `Querier` for `title_metadata_cache` reads/writes (`service.go:25, 128, 199`; `refresher.go:21, 72`).
- `internal/tmdb` — `TMDBClient` (`service.go:26`): `GetMovieByID`/`GetTVShowByID` (`service.go:165, 171`); `GetPosterURL` for image URLs in the mappers (`mapper.go:86, 114, 141, 146, 198, 203`). The injected client is the *cached* one (`cmd/main.go:192`), so TMDB traffic is also absorbed by `provider_api_cache` (see [tmdb.md](./tmdb.md)).
- `internal/anilist` — `AniListClient` (`service.go:27`): `GetAnimeByID` (`service.go:152`) and the `Media` model (`mapper.go:12`). Injected as the cached client (`cmd/main.go:196`, see [anilist.md](./anilist.md)).
- `internal/logging` — zap wrapper for all log lines (`service.go:28`).

**External libraries**
- `github.com/redis/go-redis/v9` — Redis hot layer (`service.go:114, 217`); `redis.Nil` is the miss signal (`service.go:69`).
- `github.com/jackc/pgx/v5` — `pgtype.Timestamptz` for `next_airing_at` (`service.go:191-196`).
- `github.com/go-chi/chi/v5` — URL params in the handler (`handler.go:8, 27-28`).
- stdlib `encoding/json`, `strconv`, `time`, `errors`, `net/http`, `sync`.

**DB tables / queries**
- `title_metadata_cache` (00001_initial_schema.sql:235-254): unique `(provider, provider_id, title_type)` (`00001_initial_schema.sql:246`), checks `provider IN ('tmdb','anilist')`, `title_type IN ('movie','tv','anime')`, `status IN ('released','completed','airing','upcoming','cancelled','hiatus','unknown')` (`00001_initial_schema.sql:247-249`), lookup index + partial indexes on `status` and `next_airing_at` (`00001_initial_schema.sql:252-254`). The `tv` vocabulary here is provider-native, deliberately different from `unified_titles.series` (docs/SCHEMA.md:95-98). Table docs: [schema.md](./schema.md).
- Queries: the four in `metadata_cache.sql` (§5, generated).

**Redis keys**
- `metadata:<provider>:<providerID>:<titleType>`, TTL 24h (`cache_keys.go:10, 14-16`). Distinct from the provider-cache keys (`provider_api:v1:...`) owned by `providercache` — this module's Redis holds only the normalized `TitleMetadata` JSON.

**External APIs**
- None directly. TMDB/AniList calls go through the cached clients, which own rate limiting and their own caches ([tmdb.md](./tmdb.md) §6, [anilist.md](./anilist.md)).

## 7. Gotchas & design decisions

- **`TitleMetadata.ID` is never populated.** The struct declares `ID` with the comment "Internal unified ID (UUID)" (`models.go:10`), but no mapper sets it — the JSON `id` field is always `""`. Nothing in the module reads it either. The module is a pure provider projection; canonical identity lives in `unified_titles`/`title_provider_ids` owned by [entities](./entities.md). If an `id` is ever needed in the response, that's entities' job, not this module's.
- **Three dead-but-harmless leftovers.** (1) `shouldRefresh` (`refresher.go:139-161`) duplicates the staleness rules that the SQL sweep already enforces (`metadata_cache.sql:23-25`) but has zero callers — the live staleness logic is entirely in `GetStaleAiringMetadata`. If you change staleness, change the SQL, not this function. (2) `Handler.RegisterRoutes` (`handler.go:48-50`) is never called — the route is registered inline in `cmd/api.go:189-192`, unlike some other modules. (3) `MapTMDBMovieToMetadata`/`MapTMDBTVShowToMetadata` (`mapper.go:75-128`) map the lightweight discover *list* rows, but `fetchFromProvider` only ever uses the Details mappers — these two are vestiges of an earlier discover-era design. `MetadataKey` and `DiscoverFilters` (`models.go:46-58`) are likewise unused.
- **A missing title returns HTTP 500, not 404 or 400.** `ErrNotFound` is declared (`service.go:19`) and seeds the type-less fallback (`service.go:100`), but no code path actually returns it — the ladder wraps provider errors (`service.go:85`), so an unknown TMDB id comes back as `failed to fetch from provider: ... unexpected status code: 404`. Neither that wrapped error nor `ErrNotFound` is in the handler's 400 set (`handler.go:34-36`), so both fall through to 500 (`handler.go:38-40`). Same for a non-numeric provider id: `strconv.Atoi` fails with `"invalid TMDB ID"`/`"invalid AniList ID"` (`service.go:148-150, 158-160`) → 500. Only the two `ErrInvalid*` sentinels get 400s.
- **"Bypass cache" in the refresher is only half true.** `refreshItem` calls `fetchFromProvider` to skip the module's own Redis/PG layers (`refresher.go:111-112`), but the injected tmdb/anilist clients are `CachedClient`s backed by `provider_api_cache` (`cmd/main.go:192, 196`) — so a refresh that arrives within the provider-cache freshness window gets served from that cache rather than hitting the provider. Provider calls are still rate-limited and deduplicated by `providercache` ([tmdb.md](./tmdb.md) §3 Flow 1).
- **Staleness rules live in SQL, not Go.** The sweep's three rules — past `next_airing_at`, airing-without-next-airing older than 24h, upcoming-without-next-airing older than 7d (`metadata_cache.sql:23-25`) — only ever trigger for rows with `status IN ('airing','upcoming')` (`metadata_cache.sql:21`). Completed/released titles are never refreshed, and there is no sweep for them: their metadata can go stale indefinitely (by design — status doesn't change). The partial index on `status` (`00001_initial_schema.sql:253`) exists to make this sweep cheap.
- **Refresher errors are silent-ish.** Provider or PG failures in a refresh are logged and skipped (`refresher.go:113-119, 122-125`); the stale row simply stays stale until the next hourly pass. `refreshStaleContent` aborts the whole cycle on a PG query error (`refresher.go:73-76`).
- **Cache writes are best-effort everywhere.** A failed PG upsert after a provider fetch is logged but the fresh metadata is still returned (`service.go:88-91`); a failed Redis write is logged and ignored (`service.go:210-220`). Redis read errors (other than `redis.Nil`) degrade to a PG lookup with a warning (`service.go:69-71`). This mirrors the provider-cache philosophy: caches are performance, never correctness.
- **Synchronous warming is a deliberate contract.** Both the PG-hit path (`service.go:76-78`) and the provider-miss path (`service.go:94`) warm Redis *before returning*, and the two tests assert the key exists immediately (`service_test.go:45, 97`). The comment at `service.go:76-77` explains why: callers (e.g. discover's warmer, `discover/service.go:688`) can rely on observable cache state after a call instead of racing a background writer.
- **Status vocabulary translation is lossy and asymmetric.** TMDB `"Post Production"`/`"In Production"` both collapse to `upcoming` (`mapper.go:158-161`) and any unrecognized TMDB movie status falls to `unknown` (`mapper.go:162-164`); the TV mapper defaults to `unknown` (the switch's `default` arm, `mapper.go:224-225`) and maps `"Canceled"` (US spelling) to `cancelled` (`mapper.go:216-226`). AniList's `HIATUS` maps to `hiatus` (`mapper.go:67-68`) — a status the DB check allows but that appears nowhere else in the unified vocab docs. Ratings: AniList `AverageScore` (0–100) is divided by 10 (`mapper.go:31-34`) while TMDB `VoteAverage` (0–10) is used as-is (`mapper.go:181, 244`) — both land on the same 0–10 scale.
- **Small mapping quirks worth knowing.** TV runtime uses only the *first* `EpisodeRunTime` entry (`mapper.go:211-214`); movie backdrop URLs are built with the same `GetPosterURL` w342 helper as posters (`mapper.go:144-147`) — a backdrop displayed at 342px width; `Popularity` floats are truncated to int (`mapper.go:167, 229`); AniList `BackdropURL` comes from `BannerImage` and poster from `CoverImage.ExtraLarge` (`mapper.go:43-44`), which are already absolute URLs (no `GetPosterURL` involved).
- **`normalizeTitleType` accepts more than the DB does.** `series` and `tv_show` are accepted as request aliases and normalized to `tv` (`service.go:233-234`), which is the only value the DB check allows (`00001_initial_schema.sql:248`). AniList requests with no type are normalized to `anime` (`service.go:225-226`). This keeps the public API forgiving while the storage layer stays strict.
- **The refresher's concurrency is bounded but not deduplicated.** 50 rows per hour, 5 concurrent fetches (`refresher.go:13-15, 86-99`) — if the same title is requested during a refresh, the request path (`Flow 1`) may read the pre-refresh row from Redis/PG; there is no single-flight across the two paths (unlike `providercache`, see [tmdb.md](./tmdb.md) §3 Flow 1). Acceptable because refreshes are hourly and rows are small.

## 8. Tests

Run with `cd api && go test ./internal/metadata/`.

- `service_test.go` (153 lines) — two tests, both using `miniredis` (`service_test.go:9`) and stub collaborators: `stubQuerier` overrides just `GetCachedMetadata`/`UpsertCachedMetadata` (`service_test.go:24-33`), `stubTMDBClient` counts `GetMovieByID` calls and returns a canned `MovieDetails` (`service_test.go:38-42`), `stubAniListClient` is empty (`service_test.go:43`).
  - `TestGetMetadataSyncWarmsRedisAfterProviderFetch` (`service_test.go:45`) — full-miss path: PG returns `redis.Nil` (`service_test.go:65`), asserts exactly one TMDB fetch (`service_test.go:78-79`) and that the Redis key exists with matching `ProviderID`/`Title` before `GetMetadata` returns (`service_test.go:82-94`).
  - `TestGetMetadataSyncWarmsRedisAfterPostgresHit` (`service_test.go:97`) — PG-hit path: asserts the upsert is *not* called (`service_test.go:124-126`) and that Redis holds the same title after return (`service_test.go:140-151`).

Notable gaps: no tests for the refresher (sweep, concurrency, staleness), the mapper functions, `normalizeTitleType`'s alias handling, the type-less TMDB fallback, or the handler's error mapping (400 vs 500). The refresher's SQL side is covered indirectly by [schema.md](./schema.md) documenting the `GetStaleAiringMetadata` rules; the mapper output shapes are exercised through the tmdb/anilist client tests only insofar as those clients produce the input structs.

---

Related: [tmdb.md](./tmdb.md) (the TMDB cached client the mappers consume), [anilist.md](./anilist.md) (the AniList client and `Media` model), [entities.md](./entities.md) (canonical title identity — the module this one deliberately does not touch; its `MetadataFetcher` consumes `GetMetadata` for backdrops), [schema.md](./schema.md) (`title_metadata_cache` table, `metadata_cache.sql` queries), [cmd.md](./cmd.md) (wiring in `cmd/main.go` and `cmd/api.go`).
