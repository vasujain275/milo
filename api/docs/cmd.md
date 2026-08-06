# cmd — Server entrypoint and application assembly

> `cmd/` is the only place that knows how the whole API fits together. `main.go` boots the process: loads env, connects Postgres and Redis, constructs every service/handler/store from the internal modules, starts background refreshers, and runs the HTTP server with graceful shutdown. `api.go` assembles the chi router: middleware stack, every route, and the health/ready endpoints. Nothing else in the API imports this package; it imports everything.
> Status note: actively used — this is the production entrypoint (`go build ./cmd`). The single public binary is the API edge.

## 1. Overview

`cmd/` is the composition root of the Milo Go API. It exists to do the one thing Go's dependency-injection-by-hand style requires: construct every object in the correct order and hand each object its collaborators, explicitly, at startup (`main.go`). The alternative — each package building its own dependencies — is deliberately avoided; the top-level docs call this out as "manually wired with explicit dependency injection" (docs/API_IMPLEMENTATION.md:181).

The package has two responsibilities split across two files:

1. **Process lifecycle (`main.go`)** — env loading via godotenv (`main.go:72`), a `migrate` CLI subcommand dispatched before anything else is initialized (`main.go:77-82`), logger creation (`main.go:86`), Postgres pool + ping (`main.go:98-108`), Redis client + ping (`main.go:111-122`), then a strictly ordered construction chain: sqlc queries → Google OAuth verifier → JWT manager → auth service/handler/middleware → provider-token encryptor → provider OAuth configs → provider service/handler → stream producer → provider cache → memory service → TMDB/AniList clients with cache wrappers → source-cache refresher → metadata/entities/watchhistory/watchlist/onboarding/profile/discover services and handlers → Tavily client → agent tool registry and chat service/handler. After wiring, it starts two background goroutines (source cache warmer/refresher `main.go:308-314`, metadata refresher `main.go:386-387`), builds the `http.Server` with the chi router (`main.go:394-401`), and blocks on SIGINT/SIGTERM before a 30-second graceful shutdown (`main.go:411-424`).

2. **HTTP surface (`api.go`)** — the `API` struct holding every handler plus the router (`api.go:27-44`), `NewAPI` (`api.go:46`), `setupRouter` which registers the global middleware stack (`api.go:92-104`) and every route group (`api.go:112-227`), and the two unauthenticated health handlers (`api.go:232-258`).

Because every internal module is wired here, `cmd/` is the map of the whole API: reading `main.go` in order tells you the dependency graph, and `api.go` tells you the public contract. The module docs (e.g. [auth.md](./auth.md), [chat.md](./chat.md), [discover.md](./discover.md)) describe each node; this doc describes the graph itself.

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `cmd/main.go` | 496 | Entrypoint. Env loading, `migrate` CLI, dependency construction for every module, background refresher goroutines, `http.Server` lifecycle, graceful shutdown. Also the local `entitiesAdapter` type bridging `entities.Service` → `watchhistory.EntitiesService`. |
| `cmd/api.go` | 261 | `API` struct, `NewAPI`, chi router assembly (middleware stack + all routes), `handleHealth`/`handleReady`. |
| `cmd/api_test.go` | 46 | One route-registration test: walks the router with `chi.Walk` and asserts the two watchlist routes exist. |

## 3. Key flows

### Flow 1 — Process boot (the full construction order)

Everything below happens in `main()`, in this exact order. Steps 1-3 happen before the logger exists (plain `log` is used).

```text
main() cmd/main.go:71
 │
 ├─ 1. godotenv.Load() — .env optional, falls back to real env (main.go:72-74)
 ├─ 2. CLI dispatch: os.Args[1]=="migrate" → runMigrations() and exit (main.go:77-82)
 ├─ 3. logger = logging.New(env ENV, default "development"); defer Sync (main.go:86-87)
 ├─ 4. Postgres: DATABASE_URL required (main.go:91-93)
 │     ├─ AUTO_MIGRATE=true → runStartupMigrations() via goose (main.go:95-96, 429)
 │     └─ pgxpool.New → Ping (main.go:98-108)
 ├─ 5. Redis: REDIS_URL default redis://localhost:6379 → Ping (main.go:111-122)
 ├─ 6. queries = postgres.New(dbPool) — sqlc generated (main.go:125)
 ├─ 7. Auth: GOOGLE_CLIENT_ID required → NewGoogleVerifier (main.go:128-135)
 │     JWT_SECRET required, ≥32 chars → NewJWTManager (main.go:139-143)
 │     authService = NewService(queries, jwtManager, verifier) (main.go:146)
 │     authHandler, authMiddleware (main.go:147-148)
 ├─ 8. TOKEN_ENCRYPT_KEY required, ≥32 chars → crypto.NewTokenEncryptor (main.go:151-155)
 ├─ 9. providerConfigs: AniList + Trakt from env (main.go:161-175)
 │     providerService = NewService(queries, encryptor, configs) (main.go:177)
 ├─10. streamProducer = stream.NewNoopProducer() — Redis Streams deferred (main.go:181)
 ├─11. providerCache = providercache.NewService(GoRedisCache(redis), queries) (main.go:184)
 ├─12. memoryService = memory.NewService(queries, dbPool, nil generator) (main.go:187)
 ├─13. TMDB: NewClient(TMDB_API_KEY) → NewCachedClient (main.go:190-192)
 │     AniList: NewClient → NewCachedClient (main.go:195-196)
 ├─14. sourceRefresher = discover.NewSourceCacheRefresher with 13 specs (main.go:198-306)
 │     └─ goroutine: WarmMissing (60s budget) then Start loop (main.go:308-314)
 ├─15. metadata service/handler (main.go:317-318)
 ├─16. entities service/handler (main.go:321-322)
 ├─17. watchhistory: entitiesAdapter bridge → NewService(queries, adapter, producer) (main.go:325-327)
 ├─18. watchlist service/handler (main.go:329-330)
 ├─19. onboarding service/handler (main.go:333-334)
 ├─20. profile service/handler (main.go:336-337)
 ├─21. discover service/handler — gets entities+metadata+cached clients (main.go:339-340)
 ├─22. TAVILY_API_KEY optional → websearch.NewTavilyClient (main.go:342-346)
 ├─23. Chat: OPENAI_API_KEY optional (main.go:349-351)
 │     toolRegistry = agent.NewReadOnlyRegistry(11 tool deps) (main.go:353-367)
 │     chatModel = GOAI_MODEL, default "gpt-5.4-mini" (main.go:369)
 │     if key set: agent.NewRuntime → SetRegistry/SetLogger (main.go:371-375)
 │     chatService = NewService(model, key, discoverService) + 5 setters (main.go:377-382)
 │     chatHandler (main.go:383)
 ├─24. metadataRefresher = metadata.NewRefresher → go Start (main.go:386-387)
 ├─25. api = NewAPI(14 args) (main.go:390)
 ├─26. server = http.Server{Addr:":"+PORT, Handler: api.Router(), ReadTimeout:15s,
 │     WriteTimeout:0 (SSE), IdleTimeout:60s} (main.go:393-401)
 ├─27. go ListenAndServe (main.go:404-408)
 ├─28. signal.Notify(SIGINT, SIGTERM); block (main.go:411-413)
 └─29. server.Shutdown with 30s context (main.go:416-424)
```

Error paths: any required-env failure or connectivity failure calls `logger.Fatal` (e.g. `main.go:93`, `main.go:130`, `main.go:141`, `main.go:153`), which exits the process. Missing optional keys are tolerated with warnings: `TAVILY_API_KEY` (`main.go:342-344`), `OPENAI_API_KEY` (`main.go:349-351`).

### Flow 2 — Request lifecycle (middleware → auth gate → handler → response)

```text
HTTP request
  → chi.NewRouter() (api.go:89)
  → middleware.RequestID → RealIP → Logger → Recoverer (api.go:92-95)
  → cors.Handler: localhost any port + https://*.milo.app, credentials allowed (api.go:98-105)
  → route match:
       /health, /ready, /api/v1/health → handleHealth/handleReady (no auth) (api.go:108-114)
       /api/v1/onboarding/posters → public (api.go:172-173)
       everything else under /api/v1 → authMiddleware.RequireAuth (group-level, e.g. api.go:123,133,144,154,165,190,196,207,215)
  → module handler (e.g. authHandler.GoogleAuth at api.go:118)
  → service → store (postgres.Queries) / external provider
  → utils.WriteJSON(w, status, utils.Response) (e.g. api.go:233-240)
```

The auth gate is applied per route group, not per route: each `r.Group`/`r.Route` block calls `r.Use(a.authMiddleware.RequireAuth)` once, and every route inside inherits it. Route map (all under `/api/v1` unless noted):

| Method | Path | Auth | Handler (file:line) |
|--------|------|------|---------------------|
| GET | `/health`, `/ready`, `/api/v1/health` | public | `handleHealth`/`handleReady` (api.go:108-109, 114) |
| POST | `/auth/google` | public | `authHandler.GoogleAuth` (api.go:118) |
| POST | `/auth/refresh` | public | `authHandler.Refresh` (api.go:119) |
| POST | `/auth/logout` | required | `authHandler.Logout` (api.go:124) |
| POST | `/auth/logout-all` | required | `authHandler.LogoutAll` (api.go:125) |
| GET | `/auth/sessions` | required | `authHandler.GetSessions` (api.go:126) |
| POST | `/auth/sessions/{id}/revoke` | required | `authHandler.RevokeSession` (api.go:127) |
| GET | `/providers/` | required | `providerHandler.ListConnections` (api.go:134) |
| GET | `/providers/{provider}/auth` | required | `providerHandler.GetAuthURL` (api.go:135) |
| POST | `/providers/{provider}/callback` | required | `providerHandler.Callback` (api.go:136) |
| DELETE | `/providers/{provider}` | required | `providerHandler.Disconnect` (api.go:137) |
| GET | `/providers/{provider}/token` | required | `providerHandler.GetToken` (api.go:138) |
| POST | `/providers/{provider}/refresh` | required | `providerHandler.RefreshToken` (api.go:139) |
| GET | `/titles/search` | required | `entitiesHandler.SearchTitles` (api.go:145) |
| GET | `/titles/{id}` | required | `entitiesHandler.GetTitleByID` (api.go:146) |
| GET | `/titles/{id}/detail` | required | `entitiesHandler.GetTitleDetailByID` (api.go:147) |
| POST | `/titles/` | required | `entitiesHandler.CreateTitle` (api.go:148) |
| GET | `/titles/provider/{provider}/{provider_id}` | required | `entitiesHandler.GetOrCreateByProviderID` (api.go:149) |
| POST | `/watch/log` | required | `watchHistoryHandler.LogWatch` (api.go:155) |
| GET | `/watch/history` | required | `watchHistoryHandler.GetHistory` (api.go:156) |
| GET | `/watch/history/{title_id}` | required | `watchHistoryHandler.GetTitleStatus` (api.go:157) |
| PUT | `/watch/history/{title_id}` | required | `watchHistoryHandler.UpdateProgress` (api.go:158) |
| DELETE | `/watch/history/{title_id}` | required | `watchHistoryHandler.RemoveFromHistory` (api.go:159) |
| POST | `/watch/import/{provider}` | required | `watchHistoryHandler.ImportFromProvider` (api.go:160) |
| GET | `/watchlist` | required | `watchlistHandler.GetWatchlist` (api.go:166) |
| DELETE | `/watchlist/{titleId}` | required | `watchlistHandler.RemoveWatchlistItem` (api.go:167) |
| GET | `/onboarding/posters` | **public** | `onboardingHandler.GetPosterFeed` (api.go:173) |
| GET | `/onboarding/status` | required | `onboardingHandler.GetStatus` (api.go:175) |
| PUT | `/onboarding/nickname` | required | `onboardingHandler.SetNickname` (api.go:176) |
| PUT | `/onboarding/intent` | required | `onboardingHandler.SetIntent` (api.go:177) |
| GET | `/onboarding/quiz/questions` | required | `onboardingHandler.GetQuestions` (api.go:181) |
| GET | `/onboarding/quiz/content/{genre}` | required | `onboardingHandler.GetContentOptions` (api.go:182) |
| POST | `/onboarding/quiz/submit` | required | `onboardingHandler.SubmitQuiz` (api.go:183) |
| GET | `/metadata/{provider}/{id}` | required | `metadataHandler.GetMetadata` (api.go:191) |
| GET | `/profile` | required | `profileHandler.GetProfile` (api.go:197) |
| GET | `/profile/memory` | required | `profileHandler.GetMemory` (api.go:198) |
| PATCH | `/profile/memory/facts/{id}` | required | `profileHandler.UpdateMemoryFact` (api.go:199) |
| DELETE | `/profile/memory/facts/{id}` | required | `profileHandler.DeleteMemoryFact` (api.go:200) |
| POST | `/profile/memory/proposals/{id}/confirm` | required | `profileHandler.ConfirmMemoryProposal` (api.go:201) |
| POST | `/profile/memory/proposals/{id}/dismiss` | required | `profileHandler.DismissMemoryProposal` (api.go:202) |
| GET | `/discover` | required | `discoverHandler.GetDiscover` (api.go:208) |
| POST | `/discover/actions` | required | `discoverHandler.PostAction` (api.go:209) |
| POST | `/discover/refresh` | required | `discoverHandler.RefreshDiscover` (api.go:210) |
| GET | `/chat/messages` | required | `chatHandler.ListMessages` (api.go:217) |
| POST | `/chat/messages` | required | `chatHandler.SendMessage` (api.go:218) |
| GET | `/chat/runs/{runId}/events` | required | `chatHandler.StreamRunEvents` (SSE) (api.go:219) |
| POST | `/chat/runs/{runId}/stop` | required | `chatHandler.StopRun` (api.go:220) |
| POST | `/chat/actions/{actionId}/confirm` | required | `chatHandler.ConfirmAction` (api.go:221) |
| POST | `/chat/actions/{actionId}/cancel` | required | `chatHandler.CancelAction` (api.go:222) |

### Flow 3 — `milo migrate [up|down|status]` CLI

Runs before any logging/infra initialization; uses plain `log`/`os.Exit` (main.go:77-82 → 448-496).

```text
$ milo migrate up
  → os.Args length check; usage: "milo migrate [up|down|status]" (main.go:449-453)
  → godotenv.Load (main.go:455)
  → DATABASE_URL required (main.go:457-459)
  → sql.Open("pgx", ...) — the pgx stdlib driver, blank-imported at main.go:16 (main.go:461-465)
  → goose.SetBaseFS(migrations.Migrations) — embedded migration SQL (main.go:468)
  → goose.SetDialect("postgres") (main.go:470-472)
  → command = os.Args[2]; up → goose.Up, down → goose.Down, status → goose.Status (main.go:476-491)
  → unknown command → print + os.Exit(1) (main.go:492-494)
```

`runStartupMigrations` (main.go:429-446) is the same goose-up logic but invoked automatically at boot when `AUTO_MIGRATE=true` (main.go:95-96), with the zap logger for errors.

### Flow 4 — Background refreshers

Two background loops run for the life of the process:

1. **Source cache refresher** (`discover.SourceCacheRefresher`): 13 specs are declared inline in `main.go:198-306` — 5 TMDB movie genres (action 28, comedy 35, drama 18, horror 27, scifi 878), 4 TMDB TV genres (action 10759, comedy 35, drama 18, mystery 9648), `tmdb_anime`, and 3 AniList feeds (popular, trending, seasonal; page 1, 20 items). Each spec maps a cache key (`tmdb.KeyDiscoverMovie(28)` etc.) to a refresh function that calls the cached client, so the refresher can warm exactly the keys the Discover feed reads. First a one-shot `WarmMissing` with a 60-second budget runs in its own goroutine (`main.go:308-312`), then `Start` loops forever on a 24-hour interval (`main.go:314`, defaults in `internal/discover/source_refresher.go:15-16`).

2. **Metadata refresher** (`metadata.NewRefresher`, started at `main.go:386-387`): periodically scans cached provider metadata for stale content and re-fetches it (see [metadata.md](./metadata.md) for the staleness policy).

## 4. Key types

### `entitiesAdapter` (main.go:46-66)
A package-local adapter that makes `entities.Service` satisfy `watchhistory.EntitiesService` (interface at `internal/watchhistory/service.go:27`). It exists because the two interfaces disagree on the title ID type: `entities.Service.GetTitleByID` returns `*entities.UnifiedTitle` whose `ID` field is a **string** (`internal/entities/types.go:29`), while `watchhistory.TitleInfo.ID` is a `uuid.UUID` (`internal/watchhistory/service.go:18`). The adapter calls through, parses the string with `uuid.Parse`, and wraps parse failures as `"invalid title ID: %w"` (main.go:54-58). Instance created once at main.go:325 and passed to `watchhistory.NewService` (main.go:326).

### `API` (api.go:27-44)
The dependency holder for the HTTP layer: `logger`, `db` (`*postgres.Queries`), `redis` (`*redis.Client`), the auth `Handler` + `Middleware`, nine feature handlers (providers, profile, entities, watchhistory, watchlist, onboarding, metadata, discover, chat), and the built `router` (`*chi.Mux`). Constructed only by `NewAPI` (main.go:390); consumed by `Router()` (api.go:83) as the `http.Server.Handler` (main.go:396). The struct fields are read directly by `handleReady` (`a.redis`, api.go:247) and by `setupRouter` for handler binding.

### `agent.ReadOnlyToolDeps` (internal/agent/read_only_tools.go:51-63)
The dependency bag for the chat agent's read-only tool registry, populated entirely in `main.go:353-367`: `FeedProvider: discoverService`, `RecommendationFeedBuilder: recommendation.NewFacade(discoverService)`, `TitleSearcher`/`TitleDetailer: entitiesService`, `UserProfiler: profileService`, `WatchHistoryReader: watchHistoryService`, `WatchlistReader: watchlistService`, `MemoryService: memoryService`, `TMDBClient: cachedTMDBClient`, `AniListClient: cachedAniListClient`, `WebSearchClient: webSearchClient`. This is the single wiring point that shows how the agent reaches every product surface.

### `discover.SourceCacheSpec` (internal/discover/source_refresher.go:22-26)
`Name string`, `CacheKey func() string`, `Refresh func(context.Context) error`. The 13 literal specs in main.go:198-306 are the only instances constructed in the codebase.

### chat service assembly (main.go:377-382)
`chat.NewService` takes the model name, API key, and the discover feed provider; then five setters inject the rest: `SetStore(queries)` (persistence), `SetLogger`, `SetSessionMemory(memoryService)`, `SetAgentRunner(chatRunner)`, `SetDiscoverActionRecorder(discoverService)`. This setter pattern is unique to chat — every other service takes everything in its constructor.

### Provider configs (main.go:161-175)
`map[string]providers.ProviderConfig` keyed by `providers.ProviderAniList` (`"anilist"`) and `providers.ProviderTrakt` (`"trakt"`) (constants at `internal/providers/types.go:13-14`); each entry carries `ClientID`, `ClientSecret`, `RedirectURI`, empty `Scopes` (fields defined at `internal/providers/types.go:34`).

## 5. Function reference

### cmd/main.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `main` | `func main()` | Process entrypoint. Loads `.env`, dispatches `migrate` subcommand, then runs the full boot sequence in Flow 1 and blocks on SIGINT/SIGTERM before graceful shutdown. | — / — | Fatal-exits on missing required env vars and connection failures (`logger.Fatal`, e.g. main.go:93, 130, 141, 153); `server.Shutdown` failure also fatal (main.go:422-423); non-`ErrServerClosed` `ListenAndServe` failure fatal (main.go:406-407) | Go runtime |
| `runStartupMigrations` | `func runStartupMigrations(dbURL string, logger *logging.Logger)` | Opens the DB with the pgx stdlib driver and runs all pending goose migrations from the embedded FS. | `dbURL` connection string, `logger` for fatal errors / — | `logger.Fatal` on open, dialect, or goose errors (main.go:431-444) | `main` at main.go:96 when `AUTO_MIGRATE=true` |
| `runMigrations` | `func runMigrations()` | CLI handler for `milo migrate [up\|down\|status]`. Validates args, loads env, opens DB, configures goose (embedded FS, postgres dialect), dispatches on `os.Args[2]`. | — / — | `os.Exit(1)` on bad usage (main.go:451, 493); `log.Fatal` on missing URL (main.go:459), open failure (main.go:464), or goose failure (main.go:480-490) | `main` at main.go:79-80 |
| `(*entitiesAdapter).GetTitleByID` | `func (a *entitiesAdapter) GetTitleByID(ctx context.Context, titleID uuid.UUID) (*watchhistory.TitleInfo, error)` | Delegates to the wrapped `entities.Service`, converting the returned `UnifiedTitle.ID` string to `uuid.UUID` and copying `CanonicalName`, `TitleType`, `PosterURL` into `watchhistory.TitleInfo`. | `ctx`, `titleID` uuid / `*watchhistory.TitleInfo` or error | Returns the wrapped store error as-is; returns `fmt.Errorf("invalid title ID: %w", err)` if `uuid.Parse` fails (main.go:56-58) | `watchhistory.Service` via the `EntitiesService` interface (wired at main.go:326) |

### cmd/api.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewAPI` | `func NewAPI(logger *logging.Logger, db *postgres.Queries, redis *redis.Client, authHandler *auth.Handler, authMiddleware *auth.Middleware, providerHandler *providers.Handler, profileHandler *profile.Handler, entitiesHandler *entities.Handler, watchHistoryHandler *watchhistory.Handler, watchlistHandler *watchlist.Handler, onboardingHandler *onboarding.Handler, metadataHandler *metadata.Handler, discoverHandler *discover.Handler, chatHandler *chat.Handler) *API` | Stores all 14 dependencies in an `API` struct and calls `setupRouter()` to build the route table. | 14 constructor args / `*API` | None (no validation of nil handlers — see Gotchas) | `main` at main.go:390 |
| `(*API).Router` | `func (a *API) Router() *chi.Mux` | Returns the assembled router. | — / `*chi.Mux` | — | `main` at main.go:396 (`http.Server.Handler`) |
| `(*API).setupRouter` | `func (a *API) setupRouter()` | Registers global middleware (RequestID, RealIP, Logger, Recoverer, CORS), the health routes, and the full `/api/v1` route tree from the route map in Flow 2; assigns the result to `a.router` (api.go:227). | — / — | — (registration only; handler errors surface per request) | `NewAPI` at api.go:81 |
| `(*API).handleHealth` | `func (a *API) handleHealth(w http.ResponseWriter, r *http.Request)` | Writes `200` with `{"success":true,"data":{"status":"healthy","service":"milo-api"}}` via `utils.WriteJSON`. | standard handler args / — | — | Routes at api.go:108, 109, 114 |
| `(*API).handleReady` | `func (a *API) handleReady(w http.ResponseWriter, r *http.Request)` | Pings Redis; `503 {"success":false,"error":"Redis not ready"}` on failure, else `200 {"status":"ready"}`. | standard handler args / — | Responds `503` when `a.redis.Ping` fails (api.go:247-251) | Routes at api.go:109 |

### cmd/api_test.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `TestAPIRegistersWatchlistRoutes` | `func TestAPIRegistersWatchlistRoutes(t *testing.T)` | Builds an `API` with all-nil dependencies except a real `watchlist.NewHandler(nil)`, walks the router with `chi.Walk`, and asserts `GET /api/v1/watchlist` and `DELETE /api/v1/watchlist/{titleId}` are registered. | Fatal-test on walk errors or missing routes | `go test` |

## 6. Dependencies

**Internal packages** (each imported in main.go:18-45 and/or api.go:14-29, and what cmd takes from them):

- `internal/adapters/postgres` — `postgres.New(dbPool)` gives the sqlc `*Queries` (main.go:125); passed as the repo/`postgres.Querier` to nearly every service (main.go:146, 177, 184, 187, 326, 329, 333, 336, 339, 378). The generated files (`*.sql.go`, `models.go`, `querier.go`) are produced by sqlc from `internal/adapters/postgres/queries/*.sql` — do not edit.
- `internal/adapters/postgres/migrations` — embedded migration FS consumed by goose (main.go:468, `goose.SetBaseFS(migrations.Migrations)`).
- `internal/agent` — `NewReadOnlyRegistry` + `ReadOnlyToolDeps` (main.go:353), `Runner` interface, `NewRuntime` when `OPENAI_API_KEY` is set (main.go:372).
- `internal/anilist` — `NewClient`/`NewCachedClient` (main.go:195-196), `KeyPopularAnime`/`KeyTrendingAnime`/`KeySeasonalAnime`/`CurrentSeason` for refresher specs (main.go:272-306).
- `internal/auth` — `NewGoogleVerifier`, `NewJWTManager`, `NewService`, `NewHandler`, `NewMiddleware` (main.go:132-148).
- `internal/chat` — `NewService` + setters, `NewHandler` (main.go:377-383).
- `internal/crypto` — `NewTokenEncryptor` (main.go:155).
- `internal/discover` — `NewSourceCacheRefresher` + `SourceCacheSpec` (main.go:198), `NewService`/`NewHandler` (main.go:339-340).
- `internal/entities` — `NewService`/`NewHandler` (main.go:321-322), `Service` interface (used via the adapter).
- `internal/env` — `GetString`/`GetBool` wrappers over `os.Getenv` (main.go:86-393 passim).
- `internal/logging` — `New(env)` zap-based logger (main.go:86).
- `internal/memory` — `NewService(queries, dbPool, nil)` (main.go:187), consumed by onboarding/profile/chat (main.go:333, 336, 380).
- `internal/metadata` — `NewService`/`NewHandler` (main.go:317-318), `NewRefresher` (main.go:386).
- `internal/onboarding` — `NewService`/`NewHandler` (main.go:333-334).
- `internal/profile` — `NewService`/`NewHandler` (main.go:336-337).
- `internal/providercache` — `NewGoRedisCache`, `NewService` (main.go:184).
- `internal/providers` — `ProviderConfig`, `ProviderAniList`, `ProviderTrakt`, `NewService`, `NewHandler` (main.go:161-178).
- `internal/recommendation` — `NewFacade(discoverService)` for the agent tool (main.go:355).
- `internal/stream` — `NewNoopProducer` (main.go:181).
- `internal/tmdb` — `NewClient`/`NewCachedClient` (main.go:191-192), `KeyDiscoverMovie`/`KeyDiscoverTV`/`KeyDiscoverAnime` (main.go:202-270).
- `internal/utils` — `WriteJSON`, `Response` used by the health handlers (api.go:233-258).
- `internal/watchhistory` — `NewService`/`NewHandler` plus the `TitleInfo`/`EntitiesService` types used by the adapter (main.go:51, 326-327).
- `internal/watchlist` — `NewService`/`NewHandler` (main.go:329-330).
- `internal/websearch` — `NewTavilyClient` (main.go:346).

**External libraries** (go.mod): `go-chi/chi/v5` + `middleware`, `go-chi/cors` (api.go:10-13), `jackc/pgx/v5` (`pgxpool` + blank-imported `stdlib` for goose, main.go:15-16), `joho/godotenv`, `pressly/goose/v3`, `redis/go-redis/v9`, `google/uuid`, and `go.uber.org/zap` (via `internal/logging`).

**DB tables / queries**: none used directly by cmd — everything flows through `*postgres.Queries` handed to services. cmd itself only opens pools and pings (main.go:98-108, 111-122).

**Redis keys**: cmd defines the exact cache keys the source refresher warms — TMDB discover keys `tmdb.KeyDiscoverMovie(genre)` / `KeyDiscoverTV(genre)` / `KeyDiscoverAnime()` (main.go:202-270) and AniList keys `KeyPopularAnime(1,20)` / `KeyTrendingAnime(1,20)` / `KeySeasonalAnime(year, season, 1, 20)` (main.go:272-306); the provider cache (`providercache`) fronts those keys. `handleReady` pings Redis directly (api.go:247).

**External APIs**: Google (ID-token verification via `auth.NewGoogleVerifier`, main.go:132), OpenAI (chat runner, main.go:372), Tavily (web search, main.go:346), TMDB and AniList (metadata clients, main.go:191-196).

## 7. Gotchas & design decisions

1. **`WriteTimeout: 0` is deliberate, not a mistake** (main.go:398-399). The comment says it: long-lived SSE responses (`GET /chat/runs/{runId}/events`, api.go:219) would be killed by a write timeout. `ReadTimeout` is still 15s and `IdleTimeout` 60s (main.go:397, 400).
2. **The stream producer is a no-op on purpose** — `stream.NewNoopProducer()` with the inline comment "real Redis Streams implementation is POST-MVP" (main.go:181). Watch-history events are accepted by the `Producer` interface but dropped. This matches docs/API_IMPLEMENTATION.md:196 ("real Redis Streams workers" not live).
3. **`AUTO_MIGRATE` vs explicit CLI**: migrations run either automatically at boot when `AUTO_MIGRATE=true` (main.go:95-96) or manually via `milo migrate up|down|status` (main.go:77-82). The two paths duplicate the goose setup rather than sharing a helper — `runStartupMigrations` (main.go:429) takes a logger and uses `logger.Fatal`; `runMigrations` (main.go:448) uses `log.Fatal`/`os.Exit` because the logger doesn't exist yet.
4. **`migrate` needs `os.Args[2]`**: `milo migrate` with no subcommand exits 1 with usage text (main.go:449-453). `milo` with no args at all skips CLI dispatch and boots the server.
5. **The chat runner can be nil.** If `OPENAI_API_KEY` is unset, `chatRunner` stays nil and `chatService.SetAgentRunner(nil)` is called anyway (main.go:371-376); the service is still constructed and its routes are still registered, so chat responds with a provider-not-configured error rather than crashing (warned at main.go:349-351). Same pattern for Tavily (main.go:342-346).
6. **`entitiesAdapter` exists purely for a type mismatch**: `entities.UnifiedTitle.ID` is a `string` (internal/entities/types.go:29) but `watchhistory.TitleInfo.ID` is `uuid.UUID` (internal/watchhistory/service.go:18). The adapter (main.go:46-66) is the seam; a shared ID type would remove it.
7. **`NewAPI` performs zero nil-validation** — the test relies on this, passing nils for every dependency except the watchlist handler (api_test.go:10-24). A nil handler only fails at request time; there is no startup check.
8. **`handleReady` only checks Redis**, not Postgres (api.go:247). A healthy-but-degraded deployment with a dead DB still reports ready — the DB failure only surfaces on the first real query.
9. **CORS is locked to dev + prod patterns**: any localhost port or any `*.milo.app` subdomain, credentials allowed, 300s preflight cache (api.go:98-105). No env override; adding a staging domain requires a code change.
10. **The onboarding poster feed is the only public data route** — `/api/v1/onboarding/posters` sits outside the protected group (api.go:172-173) so pre-auth onboarding can render posters; every other data route requires auth.
11. **The 13 source-cache specs hardcode genre IDs** (main.go:202-306): 28/35/18/27/878 for movies, 10759/35/18/9648 for TV, plus anime and three AniList feeds. Changing the Discover catalog means editing this literal list.
12. **Two independent background refreshers** run with no coordination: the source-cache refresher (24h loop + one-shot warm, main.go:308-314) and the metadata refresher (main.go:386-387). Both hit the same TMDB/AniList clients; the provider cache absorbs the duplicate work.
13. **Secret validation happens at boot**: `JWT_SECRET` and `TOKEN_ENCRYPT_KEY` must be ≥32 chars or the process refuses to start (main.go:139-141, 151-153) — a deliberate fail-fast so a dev box never runs with a weak key. `GOOGLE_CLIENT_ID` and `DATABASE_URL` are similarly required (main.go:91-93, 128-130).
14. **The model name comes from `GOAI_MODEL`** with default `"gpt-5.4-mini"` (main.go:369) — the same default the AI runtime docs name (docs/GO_AI_RUNTIME.md:32), and it's passed to both the agent runtime and the chat service.

## 8. Tests

One test file, one test:

- `cmd/api_test.go:10` — `TestAPIRegistersWatchlistRoutes`: constructs `NewAPI` with `&logging.Logger{}` and nils everywhere except `watchlist.NewHandler(nil)`, then uses `chi.Walk` (from `go-chi/chi/v5`) to enumerate every registered route and asserts `GET /api/v1/watchlist` and `DELETE /api/v1/watchlist/{titleId}` exist (api_test.go:17-38). It fails the test on walk errors or missing routes.

Notable pattern: the test exploits the fact that `setupRouter` only binds handler methods and never calls them, so nil handlers are safe to pass (see Gotcha 7). It guards the route table against regressions (e.g. a deleted watchlist route) but does not exercise middleware, auth gating, or handler behavior — those are covered per-module in each feature package's tests.

Run: `cd api && go test ./cmd/...`
