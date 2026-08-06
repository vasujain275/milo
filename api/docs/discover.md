# Discover — browse feed builder and action recorder

> Discover is the API's recommendation surface: it builds the bounded, deterministic "browse" feed (`GET /discover`), records user reactions to feed cards (`POST /discover/actions`), and warms the provider caches the feed's local corpus depends on (`POST /discover/refresh` + a background Redis-locked source refresher). All ranking math is delegated to `internal/recommendation`; `internal/discover` supplies the user state, the provider refresh pipeline, the HTTP layer, and the action side-effects.
>
> Status: actively used by routes `GET /discover`, `POST /discover/actions`, `POST /discover/refresh` (cmd/api.go:208-210), by the chat agent's read-only feed tools (cmd/main.go:354-355), and by chat action confirmations (cmd/main.go:382).

## 1. Overview

Discover serves two very different jobs from one package. First, it is the feed builder: on every `GET /discover` it loads the user's state (watch history, watchlist, blocked/hidden titles, recent actions, memory facts, and the local title corpus), converts it into a `recommendation.Input`, and asks `recommendation.Facade` to rank it into three sections of six cards each. The ranking itself lives entirely in `internal/recommendation` — discover only adapts types and supplies data (service.go:229-248, 250-260). The feed is *deterministic and local*: it is computed from the 500 most-recently-created rows in `unified_titles` (service.go:294), never from a live provider call during `GET /discover`.

Second, it is the action recorder: `POST /discover/actions` validates a card reaction (add_to_watchlist, mark_watched, hide, block_title, more_like_this, less_like_this) and, inside one DB transaction, applies the side effect (watchlist upsert, watch history upsert, or blocked-title upsert) and appends a row to `discover_actions` (service.go:879-970). The `discover_actions` rows are not just audit — they are the *memory* that shapes future feeds: `more_like_this`/`less_like_this` rows become signal weights on the next build, and unexpired `hide` rows remove titles from every feed.

Because the feed is local-only, freshness is a separate concern. `POST /discover/refresh` pre-warms the local corpus: it resolves up to 18 provider IDs (TMDB popular-by-genre, AniList trending/popular/seasonal) into `unified_titles` rows and warms their metadata, bounded to 4 concurrent worker goroutines (service.go:653-707). A second, startup-time mechanism — `SourceCacheRefresher` — fills the Redis provider API caches (`providercache`) so that the *cached* provider clients used by refresh (and by onboarding/metadata) rarely hit the upstream APIs cold (source_refresher.go:50-67; cmd/main.go:312-314).

The package sits behind `authMiddleware.RequireAuth` (cmd/api.go:207-211); every handler re-checks `auth.GetUserID` itself and returns 401 if absent (handler.go:20-22).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| internal/discover/types.go | 58 | Wire types: `FeedResponse`, `Section`, `Card`, action-name constants, `ActionRequest`/`ActionResponse` |
| internal/discover/handler.go | 76 | HTTP handlers for the three routes; auth re-check, JSON decode, status mapping |
| internal/discover/service.go | 1033 | The service: user-state loading, feed assembly, action recording, refresh pipeline |
| internal/discover/source_refresher.go | 157 | Background Redis-locked warmer for provider cache keys (`SourceCacheRefresher`) |
| internal/discover/service_test.go | 685 | Service tests: deterministic feed, fallback, refresh bounds/concurrency, action side effects |
| internal/discover/source_refresher_test.go | 208 | Refresher tests against miniredis: warm-missing, pacing, lock skip, interval loop |
| internal/recommendation/recommendation.go | 755 | (delegated) Ranking engine: state building, scoring, section assembly — documented here only where discover behavior depends on it |
| internal/recommendation/facade.go | 33 | (delegated) `Facade` that turns a `StateLoader` into a feed builder |

Note: there is **no** `handler_test.go` in this package (the handler layer is exercised only via `cmd` tests, if at all).

## 3. Key flows

### 3.1 Feed build — `GET /discover`

```
HTTP GET /discover
  └─ Handler.GetDiscover (handler.go:19)
       ├─ auth.GetUserID → 401 if missing (handler.go:20-22)
       └─ Service.GetFeed (service.go:210)
            └─ buildFeed (service.go:229)
                 ├─ recommendation.NewFacade(s).BuildFeed (service.go:230)
                 │    └─ Facade.BuildFeed (facade.go:22-32)
                 │         ├─ s.Loader.LoadRecommendationInput → Service.LoadRecommendationInput (service.go:250)
                 │         │    └─ loadUserState (service.go:262): 9 store reads →
                 │         │         user (265), memory facts (269, warn-only on error),
                 │         │         watch history ≤200 (274), watchlist (278), blocked (282),
                 │         │         hidden (286), recent actions ≤50 (290), local titles ≤500 (294),
                 │         │         + per-row GetUnifiedTitleByID for history/watchlist/action titles
                 │         │           missing from the corpus (ensureTitleLoaded, 342-356)
                 │         └─ BuildFeed(input) → BuildState + BuildSections (recommendation.go:140-143)
                 │              ├─ BuildState: builds signal profiles, excluded set, 4 weight maps (recommendation.go:145-198)
                 │              └─ BuildSections: 3 sections from popular pool + per-section ranks (recommendation.go:200-209)
                 └─ wraps sections in FeedResponse: hourly FeedID, 6h ExpiresAt, IsStale=false (service.go:235-242)
  └─ 200 via utils.WriteSuccess (handler.go:31)
```

Error paths: missing user → 401 (handler.go:21-22); any state-load or ranking error → 500 "Failed to load discover feed" (handler.go:26-29). Memory-fact load failure is the one tolerated error — it is logged and the feed proceeds with no preferences (service.go:269-272).

The three sections are assembled in order with a shared `used` set, so a title can appear in at most one section (recommendation.go:200-209). Section 1 is "Picked for you", section 2 "Based on your taste", section 3 "Try something a bit outside your usual". If a section cannot fill `minimumCardsForPersonalized` (4) cards from its personalized ranking, `BuildSection` falls back to filling it from the popular pool and renames the section type to `popular_now` with title "Popular now" (recommendation.go:415-439).

### 3.2 Action recording — `POST /discover/actions`

```
HTTP POST /discover/actions
  └─ Handler.PostAction (handler.go:49)
       ├─ auth.GetUserID → 401 (handler.go:52-55)
       ├─ DecodeJSON → 400 "Invalid request body" (handler.go:58-61)
       └─ Service.RecordAction (service.go:879)
            ├─ validateActionRequest (service.go:972): trims all fields, requires action_type /
            │   unified_title_id / feed_id / section_id, whitelists action type, parses UUID
            ├─ exec closure runs in a tx (pgxTxRunner.WithinTx, service.go:108-124) or directly
            │  on the store when txRunner is nil (service.go:958-969)
            │    ├─ switch on ActionType (service.go:901-940):
            │    │    add_to_watchlist → UpsertWatchlistEntry (source="recommendation") (902-910)
            │    │    mark_watched    → UpsertWatchEntry (source="manual_ui", status="completed",
            │    │                       started/completed/last_watched=now) (913-924)
            │    │    block_title     → UpsertBlockedTitle (929-935)
            │    │    hide            → expires_at = now + 7d (hideCooldown) (937-938)
            │    │    more_like_this / less_like_this → no side effect, row only (939)
            │    └─ CreateDiscoverAction row (942-950) with feed_id/section_id echoed back
            └─ toActionResponse (service.go:1000) → 201 with the row (handler.go:75)
```

Errors: any validation failure returns `errInvalidActionRequest` (service.go:49), which the handler maps to 400 with the message (handler.go:67-68); store errors inside the transaction abort the whole tx and surface as 500 "Failed to persist discover action" (handler.go:70).

The action row is the durable signal: `ListActiveHiddenDiscoverActions` (active = `hide` and not expired) feeds the excluded set; `ListRecentDiscoverActions` (latest 50) feeds the like/dislike affinity weights on the next feed build (service.go:286, 290; recommendation.go:243-268).

### 3.3 Chat-driven actions (same recorder, different caller)

Discover actions are **not** agent-driven. The agent tool registry is read-only (`agent.NewReadOnlyRegistry`, cmd/main.go:353) — its `get_discover_feed` tool only calls `GetFeed` (agent/read_only_tools.go:262-279). Mutations flow through chat's *pending-action* flow instead: when the user confirms a chat-proposed action (`POST /chat/actions/{actionId}/confirm`), `chat.Service.recordConfirmedAction` (chat/service.go:917-929) converts the pending action into a `discover.ActionRequest` and calls the same `RecordAction` (chat/service.go:927). Conversion maps `watchlist_add`→`add_to_watchlist` and `watched_mark`→`mark_watched` (chat/service.go:964-973); the request defaults to `feed_id="chat"`, `section_id=<action_type>` unless the pending action payload carries real feed coordinates (chat/service.go:937-961). `chat.Service` receives the recorder via `SetDiscoverActionRecorder(discoverService)` (chat/service.go:89-90; cmd/main.go:382).

### 3.4 Refresh — `POST /discover/refresh`

```
HTTP POST /discover/refresh
  └─ Handler.RefreshDiscover (handler.go:34)
       └─ Service.RefreshFeed (service.go:218)
            ├─ refreshLocalCorpus (service.go:653)
            │    └─ loadUserState → buildRefreshCandidates (service.go:709)
            │    │    ├─ intent anime_only → AniList trending+popular+seasonal, 6 items each (738-760)
            │    │    ├─ intent western_only → top-2 preferred genres × movies+shows (778-801)
            │    │    └─ intent mixed → half anime, half western, capped at 18 (719-733)
            │    │    └─ dedupe by provider:providerID:metadataTitleType (722-733)
            │    └─ refreshCandidates (service.go:668): worker pool of ≤4 goroutines (concurrency cap at 673);
            │         per candidate: entities.GetOrCreateTitleByProviderID then metadata.GetMetadata (684-690);
            │         per-candidate errors collected, joined with "; " (698-707)
            └─ buildFeed (same as 3.1) — refresh is best-effort: errors are logged, feed still served (service.go:222-226)
```

`RefreshFeed` never fails because of refresh errors: `refreshLocalCorpus` errors are logged via `warn` and the feed build proceeds (service.go:222-226). The refresh is bounded: `refreshWorkCap`=18 candidates max, `refreshItemsPerSource`=6 items per provider call, `refreshGenreSourceCount`=2 genres for western, `refreshProviderConcurrency`=4 workers (service.go:38-41).

### 3.5 Background source-cache warming (`SourceCacheRefresher`)

Wired in cmd/main.go with 13 specs — 5 `tmdb_movie_*` genre keys (action 28, comedy 35, drama 18, horror 27, scifi 878), 4 `tmdb_tv_*` genre keys (action 10759, comedy 35, drama 18, mystery 9648), `tmdb_anime`, and 3 AniList (`anilist_popular`, `anilist_trending`, `anilist_seasonal`) — each a `SourceCacheSpec{Name, CacheKey, Refresh}` whose `Refresh` calls the *cached* provider client (cmd/main.go:198-308).

```
cmd/main.go
  ├─ go func: WarmMissing(warmCtx) with 60s timeout at boot (cmd/main.go:310-313)
  │    └─ for each source: Redis EXISTS on its cache key → skip if present;
  │         else refreshSource + pace (source_refresher.go:50-67)
  └─ go sourceRefresher.Start(ctx) (cmd/main.go:314)
       └─ ticker loop every 24h (defaultSourceRefreshInterval): RefreshAll (source_refresher.go:69-92)

refreshSource (source_refresher.go:100-128):
  ├─ SetNX on "<cacheKey>:refresh_lock" with 10min TTL (lockTTL) — skips if another
  │    instance holds it (103-111)
  ├─ runs source.Refresh under a 60s timeout context (refreshTimeout) (118-124)
  └─ deletes the lock afterwards (112-116); failure is logged, not fatal (121-124)
pace (source_refresher.go:94-98): sleeps 250ms after tmdb_ sources, 1s after anilist_ ones
  (sourceWarmSpacing, 130-139) to keep upstream APIs from seeing bursts.
```

The cache keys come from the provider packages' key builders (`tmdb.KeyDiscoverMovie`, `tmdb.KeyDiscoverTV`, `tmdb.KeyDiscoverAnime`, `anilist.KeyPopularAnime`, `anilist.KeyTrendingAnime`, `anilist.KeySeasonalAnime` — see [tmdb.md](./tmdb.md), [anilist.md](./anilist.md)); the cached clients write through `providercache` (Redis), so `WarmMissing` only fires for keys Redis does not already hold.

## 4. Key types

### Wire types (types.go)

| Type | Lines | Notes |
|------|-------|-------|
| `FeedResponse` | 5-12 | `FeedID` (hourly, see gotchas), `FeedVersion` ("v0.1"), `GeneratedAt`/`ExpiresAt` (RFC3339 strings), `IsStale` (always false today), `Sections` |
| `Section` | 14-20 | `SectionID` (stable slug like "picked-for-you"), `SectionType` (`picked_for_you`/`based_on_your_taste`/`outside_your_usual`/`popular_now`), `Title`, `Narration`, `Cards` |
| `Card` | 22-31 | title snapshot: id, type, name, poster URL, year, `ShortRationale`, `MatchedSignals`, `AvailableActions` (all six actions on every card; set in recommendation.go:457-479, the six-action list at 476) |
| `ActionRequest` | 42-47 | `ActionType`, `UnifiedTitleID`, `FeedID`, `SectionID` — all required by `validateActionRequest` |
| `ActionResponse` | 49-57 | echoes the request plus `ActionID`, `CreatedAt`, `ExpiresAt` (only set for hide), `Persisted: true` |

Action-name constants (types.go:33-39): `ActionAddToWatchlist` ("add_to_watchlist"), `ActionMarkWatched` ("mark_watched"), `ActionHide` ("hide"), `ActionBlockTitle` ("block_title"), `ActionMoreLikeThis` ("more_like_this"), `ActionLessLikeThis` ("less_like_this"). The same six are duplicated as the string slice `defaultActions` in service.go:51-58 and recommendation.go:31-38 (see gotchas).

### Internal types (service.go)

| Type | Lines | Notes |
|------|-------|-------|
| `discoverStore` (interface) | 75-89 | the 13 store methods the service needs; implemented by `*postgres.Queries` (sqlc) and by test fakes |
| `entityResolver` / `metadataWarmer` / `txRunner` | 91-101 | narrow interfaces for entities lookup, metadata warm, and transactions; `pgxTxRunner` (103-124) is the production tx impl wrapping `pgxpool.Pool` |
| `Service` | 126-136 | holds store, txRunner, entities, metadata, `tmdb.TMDBClient`, `anilist.AniListClient`, logger, `now` and `seasonProvider` injectables. Constructed by `NewService` (183-208); `store`/`txRunner` are only set when `queries`/`db` are non-nil (201-206) |
| `userState` | 157-174 | everything loaded for one feed build: user, preferences, watch history, watchlist, blocked, hidden, recent actions, local titles, `titleByID` map, `profiles` map (title→signal set), `excludedIDs`, four weight maps, `intent` |
| `candidateScore` | 143-151 | a ranked title: score, matched signals, rationale, popularity/section rank |
| `refreshCandidate` | 176-181 | one provider fetch to resolve: provider, providerID, entity title type, metadata title type |

### Refresher types (source_refresher.go)

| Type | Lines | Notes |
|------|-------|-------|
| `SourceCacheSpec` | 22-26 | name + `CacheKey func() string` + `Refresh func(context.Context) error`; wired in cmd/main.go:198-308 |
| `SourceCacheRefresher` | 28-36 | redis client, logger, source list, interval/timeout/lockTTL, injectable `wait` (test seam, source_refresher_test.go:122) |

## 5. Function reference

### handler.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `NewHandler` | `(service *Service) *Handler` (15-17) | wraps the service | — | cmd/main.go:340 |
| `GetDiscover` | `(h *Handler) GetDiscover(w http.ResponseWriter, r *http.Request)` (19-32) | auth check, `GetFeed`, 200 with feed | 401 / 500 | chi route GET /discover (cmd/api.go:208) |
| `RefreshDiscover` | `(h *Handler) RefreshDiscover(w http.ResponseWriter, r *http.Request)` (34-47) | auth check, `RefreshFeed`, 200 with feed | 401 / 500 | chi route POST /discover/refresh (cmd/api.go:210) |
| `PostAction` | `(h *Handler) PostAction(w http.ResponseWriter, r *http.Request)` (49-74) | auth check, decode body, `RecordAction`; maps `errInvalidActionRequest`→400, else 500 | 401 / 400 / 500, 201 on success | chi route POST /discover/actions (cmd/api.go:209) |

### service.go — entry points

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `NewService` | `(queries *postgres.Queries, db *pgxpool.Pool, entitiesService entityResolver, metadataService metadataWarmer, tmdbClient tmdb.TMDBClient, anilistClient anilist.AniListClient, logger *logging.Logger) *Service` (183-208) | builds service; store=queries if non-nil (201-202), txRunner only if both queries and db non-nil (204-206); defaults `now`=UTC now (198), `seasonProvider`=`currentAnimeSeason` (199) | — | cmd/main.go:339 |
| `GetFeed` | `(s *Service) GetFeed(ctx context.Context) (*FeedResponse, error)` (210-216) | pulls userID from ctx via `auth.GetUserID`, calls `buildFeed` | "discover user is not available" if no userID | handler.go:25, agent `get_discover_feed` tool (agent/read_only_tools.go:275) |
| `RefreshFeed` | `(s *Service) RefreshFeed(ctx context.Context) (*FeedResponse, error)` (218-227) | `refreshLocalCorpus` (errors logged, not returned), then `buildFeed` | same userID error | handler.go:40 |
| `buildFeed` | `(s *Service) buildFeed(ctx context.Context, userID uuid.UUID) (*FeedResponse, error)` (229-248) | delegates to `recommendation.NewFacade(s).BuildFeed` (230), stamps FeedID `discover-v0.1-YYYYMMDDHH` (237), GeneratedAt/ExpiresAt now+6h (238-240), IsStale=false (241) | errors from facade | GetFeed (215), RefreshFeed (226) |
| `LoadRecommendationInput` | `(s *Service) LoadRecommendationInput(ctx context.Context, userID uuid.UUID) (recommendation.Input, error)` (250-260) | the `StateLoader` implementation for `recommendation.Facade`; guards nil store, then `loadUserState` → `toRecommendationInput` | "discover store is not configured"; state-load errors | recommendation.Facade.BuildFeed (facade.go:27) |

### service.go — user state loading

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `loadUserState` | `(s *Service) loadUserState(ctx context.Context, userID uuid.UUID) (*userState, error)` (262-340) | the 8 list reads (limits: watch history 200, recent actions 50, local corpus 500); memory facts warn-only (269-272); loads referenced titles into `titleByID` (305-311); sorts local titles by created_at desc then name; `intent` = user's `ContentIntent` or `mixed` (323, overridden at 336-337) | wrapped errors from every read except memory facts | LoadRecommendationInput (255), refreshLocalCorpus (657) |
| `ensureTitleLoaded` | `(s *Service) ensureTitleLoaded(ctx context.Context, titleByID map[uuid.UUID]postgres.UnifiedTitle, id pgtype.UUID)` (342-356) | fetches a title by id if not already in the map (for history/watchlist/action rows whose title fell outside the 500-row corpus); failure warn-only | — (warn only) | loadUserState (305-311) |
| `buildExcludedSet` | `(s *Service) buildExcludedSet(state *userState)` (358-371) | adds blocked, hidden, watch-history, watchlist title ids to `excludedIDs` | — | — (kept for parity; recommendation builds its own via recommendation.go:193, def 731) |
| `memoryFactsToPreferences` / `memoryFactToPreference` | `([]postgres.MemoryFact) []recommendation.Preference` (516-529) / `(postgres.MemoryFact) (recommendation.Preference, bool)` (531-553) | converts memory rows into ranking preferences; skips facts with empty typed key/value or an unmapped type | — | loadUserState (preferences built at service.go:316) |
| `preferenceTypeFromTypedKey` | `(typedKey string) string` (555-568) | maps a memory `TypedKey` suffix (`genre`/`theme`/`pacing`/`mood`) to a preference type, else the raw key | — | memoryFactToPreference (543) |

### service.go — ranking adapters (thin wrappers over recommendation)

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `rankPickedForYou` / `rankBasedOnTaste` / `rankOutsideYourUsual` / `rankPopularNow` | `(s *Service) rankX(state *userState) []candidateScore` (385-399) | convert state → `recommendation.Input` → `recommendation.BuildState` → the named ranker → convert back to `[]candidateScore` | — | (kept for API symmetry; `buildFeed` calls the facade wholesale instead) |
| `rankCandidates` | `(s *Service) rankCandidates(state *userState, weights sectionWeights) []candidateScore` (411-413) | generic rank with discover-side `sectionWeights` | — | — |
| `scoreSignals` | `(signalSet map[string]struct{}, state *userState) ([]string, float64, float64, float64, float64)` (415-417) | wraps `recommendation.ScoreSignals` | — | — |
| `isAllowedForFeed` | `(s *Service) isAllowedForFeed(state *userState, id uuid.UUID) bool` (419-428) | excluded-set + intent check via `recommendation.TitleAllowedForIntent` | — | — |
| `buildSection` | `(s *Service) buildSection(sectionID, desiredType, title string, popularPool []candidateScore, used map[uuid.UUID]struct{}, ranked []candidateScore) Section` (430-433) | wraps `recommendation.BuildSection` (fallback-to-popular logic) | — | — |
| `pickCards`, `toCards`, `buildSectionNarration`, `buildCardRationale`, `buildPopularRationale`, `collectTopSectionSignals`, `topSignalLabels`, `makeTitleSignals`, `signalKey`, `displaySignal`, `joinNatural`, `normalizeValues`, `readableTitleType`, `compareTitles`, `localPopularityScore`, `titleAllowedForIntent`, `titleIntentBoost` | various one-liners (435-501) | mechanical adapters converting discover types ↔ recommendation types and delegating | — | internal to service |

### service.go — type converters

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `toRecommendationInput` | `(state *userState) recommendation.Input` (503-514) | drops the derived maps (profiles/weights/excluded) — `recommendation.BuildState` recomputes them | — | LoadRecommendationInput (259), rankers |
| `toRecommendationCandidateScores` / `toDiscoverCandidateScores` | `([]candidateScore) []recommendation.CandidateScore` (570-583) / `([]recommendation.CandidateScore) []candidateScore` (585-598) | deep-copy conversions of scored candidates | — | rankers, buildSection |
| `toDiscoverCards` | `([]recommendation.Card) []Card` (600-615) | copies cards (matched signals and available actions deep-copied) | — | toDiscoverSection |
| `toDiscoverSection` | `(recommendation.Section) Section` (617-625) | copies section + cards | — | buildFeed (245), buildSection (433) |
| `recommendationSectionWeights` | `(sectionWeights) recommendation.SectionWeights` (627-637) | field-for-field weight struct copy | — | rankCandidates |
| `pgUUID` / `pgTimestamptz` / `uuidFromPgtype` | (1017-1027) | pgtype ↔ uuid/time helpers | — | everywhere |

### service.go — refresh pipeline

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `currentAnimeSeason` | `(now time.Time) (int, string)` (639-651) | maps month → AniList season constant (winter Jan-Mar … fall Oct-Dec) | — | default `seasonProvider` (NewService, 199); duplicated in recommendation.go:701-712 |
| `refreshLocalCorpus` | `(s *Service) refreshLocalCorpus(ctx context.Context, userID uuid.UUID) error` (653-666) | guards nil store/entities/metadata; loads state; runs `refreshCandidates`; joins collected errors with "; " | "discover refresh dependencies are not configured"; joined refresh errors | RefreshFeed (221) |
| `refreshCandidates` | `(s *Service) refreshCandidates(ctx context.Context, candidates []refreshCandidate) []string` (668-707) | worker pool of `refreshProviderConcurrency` (4); per candidate: `entities.GetOrCreateTitleByProviderID` then `metadata.GetMetadata`; returns per-candidate error strings | none (errors collected) | refreshLocalCorpus (659) |
| `buildRefreshCandidates` | `(s *Service) buildRefreshCandidates(ctx context.Context, state *userState) []refreshCandidate` (709-736) | picks sources by intent (anime-only / western-only / mixed half-and-half), caps at `refreshWorkCap` (18), dedupes by `provider:providerID:metadataTitleType` | — | refreshLocalCorpus (659) |
| `animeRefreshCandidates` | `(s *Service) animeRefreshCandidates(ctx context.Context) []refreshCandidate` (738-760) | AniList trending + popular + seasonal (6 items each); each failure warn-only | — | buildRefreshCandidates (713, 719) |
| `animePageCandidates` | `(page *anilist.Page) []refreshCandidate` (762-776) | maps AniList media rows → candidates (provider "anilist", both types "anime") | — | animeRefreshCandidates |
| `westernRefreshCandidates` | `(s *Service) westernRefreshCandidates(ctx context.Context, state *userState) []refreshCandidate` (778-801) | top-2 preferred genres × (popular movies + popular TV shows), 6 items each; TMDB genre ids from `tmdbGenreMap` (60-71) | — | buildRefreshCandidates (715, 720) |
| `preferredRefreshGenres` | `(preferences []recommendation.Preference) []string` (803-845) | scores genre preferences (`confidence + count*0.25`), falls back to `westernDefaultGenres` (73) when none known, pads with defaults up to 2 | — | westernRefreshCandidates (782) |
| `movieCandidates` / `tvCandidates` | `([]tmdb.Movie) []refreshCandidate` (847-853) / `([]tmdb.TVShow) []refreshCandidate` (855-861) | maps TMDB rows → candidates; movies get entity type "movie", shows entity "series" + metadata type "tv" | — | westernRefreshCandidates |

### service.go — action recording

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `RecordAction` | `(s *Service) RecordAction(ctx context.Context, userID uuid.UUID, req ActionRequest) (*ActionResponse, error)` (879-970) | validates; inside one tx (or directly on store): applies action side effect per switch (902-940) then `CreateDiscoverAction` (942-950); returns `toActionResponse` | nil-store guard; `errInvalidActionRequest`; wrapped store errors | handler.go:64; chat.Service.recordConfirmedAction (chat/service.go:927) |
| `validateActionRequest` | `(req ActionRequest) (uuid.UUID, error)` (972-998) | trims fields; requires action_type, unified_title_id, feed_id, section_id; whitelists the six action types; parses the UUID | `errInvalidActionRequest` with reason | RecordAction (891) |
| `toActionResponse` | `(action postgres.DiscoverAction) *ActionResponse` (1000-1015) | maps row → response; `ExpiresAt` pointer only when valid | — | RecordAction (954) |

### source_refresher.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `NewSourceCacheRefresher` | `(redisClient *redis.Client, logger *logging.Logger, sources []SourceCacheSpec) *SourceCacheRefresher` (38-48) | defaults interval 24h (15), timeout 60s (16), lock TTL 10min (17), wait=`waitForDuration` | — | cmd/main.go:198 |
| `WarmMissing` | `(r *SourceCacheRefresher) WarmMissing(ctx context.Context)` (50-67) | for each source: Redis EXISTS on cache key; skip if present, else `refreshSource` + `pace` | — (warn on EXISTS error) | boot goroutine, cmd/main.go:312 |
| `Start` | `(r *SourceCacheRefresher) Start(ctx context.Context)` (69-84) | ticker loop on `interval` → `RefreshAll`; stops on ctx cancel | — | `go sourceRefresher.Start(ctx)`, cmd/main.go:314 |
| `RefreshAll` | `(r *SourceCacheRefresher) RefreshAll(ctx context.Context)` (86-92) | `refreshSource` every source in order, pacing between successes | — | Start (79) |
| `pace` | `(r *SourceCacheRefresher) pace(ctx context.Context, source SourceCacheSpec)` (94-98) | sleeps `sourceWarmSpacing(name)` after a refresh attempt | — | WarmMissing (65), RefreshAll (90) |
| `refreshSource` | `(r *SourceCacheRefresher) refreshSource(ctx context.Context, source SourceCacheSpec, reason string) bool` (100-128) | SetNX lock on `<key>:refresh_lock` (TTL 10min); run `source.Refresh` under 60s timeout; delete lock; returns true if it ran (even on Refresh error), false if skipped/lock held | warn-only | WarmMissing, RefreshAll |
| `sourceWarmSpacing` | `(sourceName string) time.Duration` (130-139) | 250ms for `tmdb_*`, 1s for `anilist_*`, 0 otherwise | — | pace (95) |
| `waitForDuration` | `(ctx context.Context, delay time.Duration) bool` (141-153) | sleep honoring ctx cancel | — | pace via injectable `wait` |
| `sourceLockKey` | `(cacheKey string) string` (155-157) | `cacheKey + ":refresh_lock"` | — | refreshSource (102) |

## 6. Dependencies

**Internal packages**
- `internal/recommendation` — the actual feed/ranking brain: `Facade.BuildFeed` (facade.go:22-32), `BuildState`, `BuildSections`, rankers, `BuildSection` fallback, card/rationale text (recommendation.go). Discover converts `userState` ↔ `recommendation.Input`/`CandidateScore`/`Card`/`Section`.
- `internal/entities` — `entityResolver.GetOrCreateTitleByProviderID` (entities/service.go:161) resolves provider ids into `unified_titles` rows during refresh.
- `internal/metadata` — `metadataWarmer.GetMetadata` pre-warms `title_metadata_cache` during refresh (see [metadata.md](./metadata.md)).
- `internal/tmdb` / `internal/anilist` — `tmdb.TMDBClient` (interface at tmdb/interface.go:7-22), `anilist.AniListClient` (anilist/interface.go:6-25); cached clients passed in from cmd/main.go:192, 196 (see [tmdb.md](./tmdb.md), [anilist.md](./anilist.md)).
- `internal/auth` — `GetUserID`/`WithUserID` (auth/context.go:18, 30); the handler expects the middleware to have set the user.
- `internal/onboarding` — `ContentIntent` values `western_only`/`anime_only`/`mixed` (onboarding/types.go:11-13) drive both ranking intent and refresh source selection.
- `internal/logging` — `logging.Logger` for `warn` (service.go:1029-1032).
- `internal/adapters/postgres` — sqlc-generated `Queries` implements `discoverStore`.
- `internal/utils` — `WriteError`/`WriteSuccess` (utils/response.go:31, 39), `DecodeJSON` (utils/json.go:14).
- `internal/providercache` — indirect: the refresher's Redis keys must match what the cached provider clients use (`providercache.RedisKey`, providercache/service.go:313).

**External libraries**: `github.com/jackc/pgx/v5` (pgxpool, pgtype), `github.com/google/uuid`, `github.com/redis/go-redis/v9`.

**DB tables / queries** (sqlc from `internal/adapters/postgres/queries/*.sql`, generated code in `internal/adapters/postgres/*.sql.go` — do not edit):
- `discover_actions`: `CreateDiscoverAction`, `ListRecentDiscoverActions` (limit 50), `ListActiveHiddenDiscoverActions` (hide + unexpired) — queries/discover_actions.sql:1-30.
- `watchlist`: `ListWatchlist`, `UpsertWatchlistEntry` — queries/watchlist.sql:5-8, 14-31.
- `watch_history`: `ListWatchHistory` (limit 200), `UpsertWatchEntry` (upserts on user+title) — queries/watch_history.sql:17-21, 51-69.
- `blocked_titles`: `ListBlockedTitles`, `UpsertBlockedTitle` — queries/blocked_titles.sql:5-20.
- `unified_titles`: `ListRecentTitles` (limit 500, ordered created_at desc), `GetUnifiedTitleByID` — queries/unified_titles.sql:41-45.
- `users`: `GetUserByID`; `memory`: `ListMemoryFactsForUser` (memory.sql:45-49).

**Redis keys**: refresh locks `<provider-cache-key>:refresh_lock` (source_refresher.go:155-157); the provider cache keys themselves are owned by tmdb/anilist key builders and `providercache`.

## 7. Gotchas & design decisions

1. **Constants and types are duplicated between `discover` and `recommendation`.** `feedIDPrefix`, `feedVersion`, `feedTTL`, `sectionCount`, `cardsPerRail`, `minimumCardsForPersonalized`, `recentActionLimit`, all five weights, `popularityTieBreak`, `defaultActions`, `tmdbGenreMap`, `westernDefaultGenres`, and even `currentAnimeSeason` exist twice (service.go:27-47, 51-73 vs recommendation.go:16-30, 31-38, 40-52, 53-55, 701-712). They must be changed in both places; the adapter functions (service.go:503-637) exist purely to keep the two copies in sync. Same for `Section`/`Card` wire types (types.go:14-31 vs recommendation.go:55-73).

2. **`GET /discover` is deterministic and local-only.** The corpus is the 500 most recent `unified_titles` rows (service.go:294; queries/unified_titles.sql:41-45) — no live provider call happens during feed build. Old titles beyond the 500 newest cannot surface until newer ones push them in, and titles with no local row never appear. The `POST /discover/refresh` endpoint exists to widen that corpus on demand.

3. **`ExpiresAt`/`IsStale` are informational.** The feed advertises a 6h expiry (service.go:30, 240-241) and `IsStale: false` is hardcoded (service.go:241) — nothing server-side enforces either. The client is expected to treat expiry as a hint to call `POST /discover/refresh`.

4. **`FeedID` is hourly, not per-user-content.** `discover-v0.1-YYYYMMDDHH` (service.go:237) — it identifies *when* a feed was generated, so the client can detect staleness across refreshes, not a unique feed instance.

5. **Section fallback leaves tentative picks uncommitted.** `BuildSection` first draws the personalized picks into a *copy* of `used` (`tentativeUsed`, recommendation.go:416-420); the picks are committed to the real `used` only when the section stays personalized (recommendation.go:428-430). If the section is too sparse (<4 cards) and falls back to the popular pool, those tentative picks are never marked used — so a title that almost made a section can still appear in a later one — while the popular fallback picks *are* consumed (PickCards mutates `used`, recommendation.go:441-455). The dedicated test locks this in (`TestBuildSectionFallbackDoesNotLeakTentativeUsedTitles`, service_test.go:349-381).

6. **`more_like_this`/`less_like_this` have no side effect beyond the row.** No memory fact is written; the affinity signal is recomputed from the last 50 action rows on every feed build (recommendation.go:243-268), with linear recency decay (`(50-index)/50`, recommendation.go:251). Old actions age out of the 50-row window (recentActionLimit).

7. **`hide` is the only action with an expiry.** 7 days (`hideCooldown`, service.go:34, 938); `ListActiveHiddenDiscoverActions` filters expired rows (queries/discover_actions.sql:25-30). Other action rows live forever (subject to the 50-row recent window). There is no `unhide` action.

8. **Watchlist upsert keeps the original priority.** `UpsertWatchlistEntry` sets `priority = watchlist.priority` on conflict (queries/watchlist.sql:27) — re-adding a title never bumps it. `add_to_watchlist` from discover records `Source: "recommendation"` (service.go:908) so watchlist consumers can tell discover-sourced entries from manual ones (see [watchlist.md](./watchlist.md)).

9. **`mark_watched` writes a completed entry with all timestamps = now** (service.go:913-924), including `StartedAt` — a fully-watched entry with a same-moment start. Chat-originated actions go through the same code with `feed_id="chat"` (chat/service.go:940).

10. **Refresh errors are swallowed by design.** `RefreshFeed` logs and continues (service.go:222-226); per-candidate errors are collected and joined (service.go:698-707) and surfaced only as a single joined error string from `refreshLocalCorpus` (service.go:661-664); individual provider-list failures are warn-only (service.go:743-757, 789-797). `GET /discover` never triggers refresh, so a cold database serves an empty-ish feed until a refresh happens.

11. **The refresher's lock is an advisory mutex across instances.** `SetNX` with a 10-minute TTL on `<key>:refresh_lock` (source_refresher.go:102-113) — if a process dies mid-refresh, the lock self-expires in 10 minutes; the refresh timeout (60s) is shorter, so a live refresh always finishes before the lock would expire. A *failed* refresh still counts as "ran" (`refreshSource` returns true, source_refresher.go:124-127), so pacing applies and the next scheduled tick retries 24h later; missing keys get retried at next boot via `WarmMissing`.

12. **Refresh work is intent-shaped.** Anime-only users refresh only AniList sources; western-only only TMDB; mixed splits 9/9 (service.go:709-736). Western genres come from memory preferences (confidence-weighted, `preferredRefreshGenres`, service.go:803-845) with `tmdbGenreMap` (60-71) translating genre names to TMDB ids — note `"sci-fi"` and `"scifi"` both map to 878, and `refreshGenreSourceCount`=2 means only the top-2 preferred genres are refreshed.

13. **Handler double-checks auth.** Routes are already behind `RequireAuth` (cmd/api.go:207-211), yet every handler calls `auth.GetUserID` again and 401s (handler.go:20-22, 35-38, 52-55) — defensive, cheap, and consistent with the rest of the API.

14. **`entityResolver`/`metadataWarmer` naming hides side effects.** `GetOrCreateTitleByProviderID` *creates* unified title rows (entities/service.go:161), and `GetMetadata` writes `title_metadata_cache` — refresh is the write path that keeps the local corpus + metadata fresh, not a read path.

## 8. Tests

Two test files, no handler tests:

- **service_test.go** (685 lines): builds a `Service` with a fake `discoverStore` + fake providers, no DB. Covers: deterministic feed shape (3 sections, 6 cards each, exact section types, no cross-section duplicates, excluded titles blocked — `TestGetFeedBuildsDeterministicDBBackedSections`, service_test.go:273-326); sparse-section fallback to `popular_now` and intent filtering for anime-only users (`TestGetFeedFallsBackToPopularWhenSectionTooSparse`, 328-347); fallback not leaking tentative titles into `used` (`TestBuildSectionFallbackDoesNotLeakTentativeUsedTitles`, 349-381); refresh bounded to `refreshWorkCap` with expected provider mix (`TestRefreshFeedPerformsBoundedProviderRefresh`, 383-435); concurrency capped at `refreshProviderConcurrency` via a blocking resolver (`TestRefreshCandidatesUsesBoundedConcurrency`, 437-474); action side effects per type (`TestRecordActionAddToWatchlistPersistsActionAndWatchlist` 476-499, `TestRecordActionMarkWatchedUpsertsCompletedHistory` 501-525, `TestRecordActionHideOnlyLogsWithCooldown` 527-553); invalid action type rejection (555-561). Seeding helpers (`seededStore`, service_test.go:568-626, `mustID` 628-634) encode a realistic user with memory facts, history, watchlist, blocked/hidden/liked/disliked anchors.
- **source_refresher_test.go** (208 lines): runs against miniredis (`github.com/alicebob/miniredis/v2`). Covers warm-missing only refreshing absent keys; skipping when the provider cache key already exists (using a real `providercache.RequestHash`/`RedisKey` for AniList — source_refresher_test.go:59-99); per-provider pacing delays (101-139); lock-held skip (140-169); the `Start` ticker loop with a shortened interval (170-208).

Run: `cd api && go test ./internal/discover/`. The tests use only in-memory fakes and miniredis — no Postgres or network required.
