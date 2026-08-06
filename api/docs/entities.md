# entities — canonical title resolution and provider-ID mapping

> The entities module owns Milo's canonical title identity: it maintains the `unified_titles` table (one row per canonical title), maps provider-native IDs (AniList/TMDB) onto it via `title_provider_ids`, and exposes read/search/detail APIs on top. Its centerpiece is `GetOrCreateTitleByProviderID`, which finds an existing canonical title for a `(provider, provider_id, title_type)` triple, or — if missing — resolves the title from the external API through the resolver and inserts both the title and the mapping. The module sits behind the `/api/v1/titles` route group (all handlers require auth), and is consumed in-process by discover, watchlist, watchhistory (via an adapter), and the chat agent's search/detail tools.
> Status note: actively used — wired in `cmd/main.go:321-322`, routed in `cmd/api.go:143-150`.

## 1. Overview

Milo's data comes from several providers (AniList for anime, TMDB for western movies/series, Trakt for imports), each with its own ID space. To keep a single identity for a title across the app — one row that watch history, watchlists, and the discover feed can all reference — entities maintains `unified_titles` as the canonical table and `title_provider_ids` as a type-aware mapping table from provider IDs to canonical titles (00001_initial_schema.sql:134-146, 00001_initial_schema.sql:153-169). The type-aware uniqueness (`UNIQUE (provider, provider_id, title_type)`, 00001_initial_schema.sql:164) exists because TMDB uses the same numeric ID space for movies and TV shows; "provider identity is type-aware to avoid TMDb movie/TV collisions" (docs/ARCHITECTURE.md:297).

The service layer (`service.go`) is where orchestration lives: it decides what to look up, when to fall back to an external API, and how to assemble response DTOs. The resolver (`resolver.go`) is a thin adapter over the AniList and TMDB clients: given a provider ID it fetches provider-native data and maps it into the module's `ExternalTitle` shape. The handler (`handler.go`) is a pure HTTP shell that parses URL/query params and maps domain errors to HTTP statuses. All Postgres access goes through the sqlc-generated `postgres.Querier` interface — there is no hand-written repository.

Two structural notes that explain a lot: (1) `GetOrCreateTitleByProviderID` is the only write path driven by external data — the manual `CreateTitle` endpoint exists mainly for testing/admin; (2) the resolver only implements by-ID resolution; the query-based methods (`ResolveFromAniList`, `ResolveFromTMDB`) are stubs that return `ErrExternalAPINotImplemented` (resolver.go:53-59, resolver.go:62-68).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/entities/types.go` | 115 | DTOs (`UnifiedTitle`, `TitleDetail`, `RelatedTitle`, `CreateTitleBody`, `ExternalTitle`), domain error sentinels, title-type constants, `ValidTitleType` |
| `internal/entities/service.go` | 535 | `Service` interface + implementation: reads, search, manual create, get-or-create orchestration, backdrop/related enrichment, pgtype↔Go helpers |
| `internal/entities/resolver.go` | 219 | `Resolver` interface + implementation: by-ID fetch from AniList/TMDB clients, mapping to `ExternalTitle`; query-based resolution is stubbed |
| `internal/entities/handler.go` | 164 | `Handler`: five HTTP handlers for the `/api/v1/titles` routes + domain-error → HTTP-status mapping |

## 3. Key flows

### Flow 1: Get-or-create title by provider ID (the core flow)

Trigger: `GET /api/v1/titles/provider/{provider}/{provider_id}?type=...` (cmd/api.go:149), or in-process from discover refresh (`internal/discover/service.go:684`).

```
Client/discover ──▶ Handler.GetOrCreateByProviderID (handler.go:114)
        │  parse {provider}, {provider_id}, type? / title_type? (handler.go:115-120)
        ▼
service.GetOrCreateTitleByProviderID (service.go:161)
        │
        ├─ normalizeProviderTitleType(provider, titleType)  (service.go:162)
        │    • ""/nil → nil; tmdb "tv"/"tv_show" → "series"; invalid → ErrInvalidTitleType (service.go:513-528)
        ▼
        ├─ lookupTitleByProviderID (service.go:168)
        │    • with type: GetUnifiedTitleByProviderIDAndType  (service.go:481)
        │    • without type: ListUnifiedTitlesByProviderID; 0 rows→not found,
        │      1 row→hit, >1 rows→ErrAmbiguousProviderID (service.go:503-510)
        ▼
        ├─ FOUND ────────────────▶ return mapped UnifiedTitle (service.go:173-179)
        │
        ├─ tmdb && type==nil ────▶ ErrTitleTypeRequired (service.go:181-182)
        │
        ▼
        ├─ resolver.ResolveByProvider (service.go:190)   [external call]
        │    • "anilist" → resolveFromAniListByID (resolver.go:41, 72)
        │    • "tmdb"    → resolveFromTMDBByID (resolver.go:43, 122)
        │    • "trakt"   → resolveFromTraktByID (resolver.go:45, 150) — always ErrExternalAPINotImplemented
        │    • other     → fmt.Errorf("unsupported provider") (resolver.go:48)
        ▼
        ├─ INSERT unified_titles from ExternalTitle (service.go:206)
        │    (genres/themes nil→[]{} at service.go:197-204)
        ▼
        ├─ INSERT title_provider_ids (service.go:223)
        │    Confidence 1.0, Source "api" (service.go:230-231)
        │
        │   ⚠ unique (provider, provider_id, title_type) violation → concurrent request won the race:
        │      DeleteUnifiedTitle(orphan) (service.go:238), re-lookup (service.go:240),
        │      return the other request's title if it now exists (service.go:244-246)
        ▼
        └─ return mapped UnifiedTitle (service.go:257)
```

Error path: any resolver/repo failure is wrapped with `fmt.Errorf` context (`"lookup title by provider ID"`, `"resolve from external API"`, `"create unified title"`, `"create provider ID mapping"`) and logged via `slog.ErrorContext`/`WarnContext` (e.g. service.go:169-172, service.go:191-194); the handler maps domain sentinels to HTTP statuses (handler.go:142-164).

Note the "merge" semantics: there is no explicit merge step. Two titles for the same provider ID cannot coexist — the DB unique constraint plus the lookup-first logic make the first insert win and every later request route to the existing row. Ambiguity (same provider ID mapped to multiple titles because of different title types) is surfaced as `ErrAmbiguousProviderID` instead of being merged (service.go:509).

### Flow 2: Read and search

`GET /api/v1/titles/{id}` (cmd/api.go:146) → handler parses UUID, 400 on parse failure (handler.go:26-30) → `service.GetTitleByID` (service.go:50): `GetUnifiedTitleByID` (service.go:51); `pgx.ErrNoRows` → `ErrTitleNotFound` → 404 (service.go:53-54, handler.go:144-145).

`GET /api/v1/titles/search?q=...&type=...&limit=...` (cmd/api.go:145) → handler requires `q` (handler.go:63-67), optional `type` (handler.go:69-73), optional `limit` parsed with silent fallback to 50 on parse error (handler.go:75-81) → `service.SearchTitles` (service.go:81): clamps limit to `[1..100]`, defaulting to 50 (service.go:82-84); with a type filter it validates the type (`ErrInvalidTitleType` otherwise, service.go:91) and runs `SearchUnifiedTitlesByType` (service.go:95), otherwise `SearchUnifiedTitles` (service.go:102). Both are `ILIKE '%'||$1||'%'` substring searches ordered by `created_at DESC` (unified_titles.sql:13-14, unified_titles.sql:19-21). Search hits only `canonical_name` — there is no FTS ranking.

### Flow 3: Title detail (backdrop + related titles)

`GET /api/v1/titles/{id}/detail` (cmd/api.go:147) → `service.GetTitleDetailByID` (service.go:64): loads the title (service.go:65), then enriches:

- **Backdrop**: `resolveBackdropURL` (service.go:318) iterates the title's provider mappings via `GetTitleProviderIDs` (service.go:319), considers only `tmdb` mappings (service.go:326), and tries, in order: (a) the metadata service's cached metadata if it has a non-empty `BackdropURL` (service.go:329-334), (b) a direct TMDB fetch via `backdropFromTMDB` (service.go:335-337, 343-374) — `GetMovieByID`/`GetTVShowByID` by title type, URL built with `tmdb.GetPosterURL` on `BackdropPath` (service.go:358, 362, 365, 369). Returns the first hit; `nil` if none.
- **Related titles**: `getRelatedTitles` (service.go:376) pulls up to 32 same-type candidates sharing a genre or theme (`ListRelatedTitles`, service.go:377-384; SQL array overlap `&&`, unified_titles.sql:47-56), scores each as `2×genre-overlap + theme-overlap` (service.go:401) after lowercasing/trimming both sides (`normalizeSet`, service.go:435), drops score-0 candidates (service.go:402-404), sorts by score desc then canonical name (service.go:408-413), and returns the top 8 as `RelatedTitle` with `RelationType: "similar"` (service.go:415-432). Detail enrichment failures are swallowed with warnings — the title sheet degrades gracefully (service.go:320-322, service.go:384-387).

### Flow 4: Manual title creation

`POST /api/v1/titles` (cmd/api.go:148) with a `CreateTitleBody` JSON body → `utils.DecodeJSON` (handler.go:96) → `service.CreateTitle` (service.go:122): validates title type (service.go:124-126), normalizes nil genres/themes to empty slices (service.go:128-136), inserts via `CreateUnifiedTitle` (service.go:139), and returns the mapped title with 201 (handler.go:110). No provider mapping is created — this path only inserts the canonical row. The `validate` struct tags on `CreateTitleBody` (types.go:69-77) are not enforced anywhere (see Gotchas).

## 4. Key types

| Type | Definition | Meaning |
|------|-----------|---------|
| `UnifiedTitle` | types.go:28-40 | JSON DTO for a canonical title. `Title` is always the same string as `CanonicalName` — set in `mapUnifiedTitleResponse` (service.go:291) — and `omitempty` (types.go:31). `Year`/`PosterURL`/`Synopsis` are pointers that are `nil` when the DB value is null (service.go:263-276). `Genres`/`Themes` are guaranteed non-nil (service.go:278-286). |
| `TitleDetail` | types.go:54-66 | Richer DTO used by the title sheet / agent detail tool: `UnifiedTitle` fields plus `BackdropURL` and `RelatedTitles`; built by `mapTitleDetailResponse` (service.go:303-316) then enriched in `GetTitleDetailByID` (service.go:75-76). |
| `RelatedTitle` | types.go:43-51 | A suggested similar title inside `TitleDetail.RelatedTitles`; `RelationType` is always `"similar"` today (service.go:429). |
| `CreateTitleBody` | types.go:69-77 | POST body for `CreateTitle`. Carries `validate` tags (`required,oneof=anime movie series`, year range, url) that are declared but never run by any validator (see Gotchas). |
| `ExternalTitle` | types.go:100-110 | Provider-native title data normalized into Milo shape by the resolver; the payload used for the insert in Flow 1 (service.go:206-215). |
| `Service` | service.go:26-32 | The module's interface (5 methods). Implemented by `service` (service.go:34-38); consumed by `Handler`, discover (discover/service.go:92), watchlist (watchlist/service.go:24), and the agent registry (cmd/main.go:356-357). |
| `MetadataFetcher` | service.go:21-23 | Minimal interface over the metadata module's cache lookup: `GetMetadata(ctx, provider, providerID, titleType)`. Implemented by `metadata.Service` (metadata/service.go:48). Used only for backdrop lookup (service.go:329). |
| `Resolver` | resolver.go:13-22 | Interface for external resolution; implemented by `resolver` (resolver.go:24-27), built by `NewResolver` (resolver.go:30). |
| Error sentinels | types.go:10-17 | Eight `errors.New` sentinels; see error table in §5. |
| Title-type constants | types.go:22-24 | `TitleTypeAnime="anime"`, `TitleTypeMovie="movie"`, `TitleTypeSeries="series"`; `ValidTitleType` checks membership (types.go:113-115). |

Unused types: `SearchParams` (types.go:80-84) and `ProviderIDMapping` (types.go:87-97) are defined but never referenced anywhere in the repo (grep confirms only types.go mentions them).

## 5. Function reference

### types.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `ValidTitleType` | `ValidTitleType(titleType string) bool` (types.go:113) | True iff the string is one of `anime`, `movie`, `series` | string → bool | — | service.go:91, service.go:124, service.go:523; agent/read_only_tools.go:381 |

### service.go — exported / interface

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewService` | `NewService(repo postgres.Querier, anilistClient anilist.AniListClient, tmdbClient tmdb.TMDBClient, metadata MetadataFetcher) Service` (service.go:41) | Constructs the `service` with the sqlc querier, a resolver built from the two provider clients, and the metadata fetcher | — | — | cmd/main.go:321 |
| `GetTitleByID` | `(s *service) GetTitleByID(ctx context.Context, id uuid.UUID) (*UnifiedTitle, error)` (service.go:50) | Loads one canonical title by UUID and maps it to the DTO | `pgx.ErrNoRows` → `ErrTitleNotFound` (service.go:53-54); other errors wrapped `"get title by ID"` (service.go:57) | handler.go:33; watchlist via its own interface (watchlist/service.go:59); watchhistory via `entitiesAdapter` (cmd/main.go:51) |
| `GetTitleDetailByID` | `(s *service) GetTitleDetailByID(ctx context.Context, id uuid.UUID) (*TitleDetail, error)` (service.go:64) | Loads the title, adds backdrop + related titles | same errors as `GetTitleByID` (service.go:67-69) | handler.go:51; agent `get_title_details` tool (read_only_tools.go:525) |
| `SearchTitles` | `(s *service) SearchTitles(ctx context.Context, query string, titleType *string, limit int32) ([]UnifiedTitle, error)` (service.go:81) | Substring search over `canonical_name`, optionally type-filtered; clamps limit to 1-100 (default 50) | `ErrInvalidTitleType` if a non-nil invalid type (service.go:91); other errors wrapped `"search titles"` (service.go:108-110) | handler.go:84; agent `search_titles` tool (read_only_tools.go:392) |
| `CreateTitle` | `(s *service) CreateTitle(ctx context.Context, body CreateTitleBody) (*UnifiedTitle, error)` (service.go:122) | Validates type, inserts a canonical title row only (no provider mapping); logs the new UUID | `ErrInvalidTitleType` (service.go:124-126); insert errors wrapped `"create unified title"` (service.go:148-150) | handler.go:104 |
| `GetOrCreateTitleByProviderID` | `(s *service) GetOrCreateTitleByProviderID(ctx context.Context, provider, providerID string, titleType *string) (*UnifiedTitle, error)` (service.go:161) | The resolve-or-reuse flow (Flow 1): lookup → external resolve → insert title + mapping, with concurrent-race cleanup | `ErrInvalidTitleType` (service.go:164), `ErrAmbiguousProviderID` (service.go:509), `ErrTitleTypeRequired` for tmdb without type (service.go:182), resolver/repo errors wrapped | handler.go:132; discover refresh (discover/service.go:684) |

### service.go — unexported helpers

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `mapUnifiedTitleResponse` | `(title postgres.UnifiedTitle) *UnifiedTitle` (service.go:262) | DTO mapping: nulls → nil pointers (service.go:263-276), nil slices → `[]{}` (service.go:278-286), `Title` = `CanonicalName` (service.go:291) | — | every return path (service.go:60, 115, 157, 178, 257, 421) |
| `mapTitleDetailResponse` | `(title postgres.UnifiedTitle) *TitleDetail` (service.go:303) | Base `TitleDetail` from the mapped `UnifiedTitle` (backdrop/related filled in by caller) | — | service.go:74 |
| `resolveBackdropURL` | `(s *service) resolveBackdropURL(ctx context.Context, title postgres.UnifiedTitle) *string` (service.go:318) | First non-empty backdrop across the title's tmdb mappings: metadata cache, then direct TMDB | errors swallowed with warning (service.go:320-322) | service.go:75 |
| `backdropFromTMDB` | `(s *service) backdropFromTMDB(ctx context.Context, titleType string, providerID string) *string` (service.go:343) | Direct `GetMovieByID`/`GetTVShowByID` by type; requires the resolver to be a `*resolver` (type assertion at service.go:347); `tmdb.GetPosterURL` on `BackdropPath` | all failures → nil | service.go:335 |
| `getRelatedTitles` | `(s *service) getRelatedTitles(ctx context.Context, title postgres.UnifiedTitle) []RelatedTitle` (service.go:376) | Same-type candidates sharing genres/themes, scored `2×genres + 1×themes`, top 8, `RelationType:"similar"` (sorts service.go:408-413) | DB errors swallowed → empty slice (service.go:384-387) | service.go:76 |
| `normalizeSet` | `(values []string) map[string]struct{}` (service.go:435) | Lowercased/trimmed set; blanks dropped | — | service.go:394-395, 401 |
| `overlapScore` | `(a, b map[string]struct{}) int` (service.go:447) | Count of keys of `a` present in `b` | — | service.go:401 |
| `pgUUID` / `pgText` / `pgInt4` | service.go:457 / 461 / 468 | Go → pgtype converters (`pgText` maps `nil`/`""` → invalid) | — | throughout |
| `uuidFromPgtype` | `(id pgtype.UUID) uuid.UUID` (service.go:475) | pgtype → `uuid.UUID` (raw bytes copy) | — | throughout |
| `lookupTitleByProviderID` | `(s *service) lookupTitleByProviderID(ctx context.Context, provider, providerID string, titleType *string) (postgres.UnifiedTitle, bool, error)` (service.go:479) | With type: `GetUnifiedTitleByProviderIDAndType` (service.go:481); without: `ListUnifiedTitlesByProviderID` (service.go:495) — 0 rows → (zero, false, nil), 1 → hit, 2+ → `ErrAmbiguousProviderID` (service.go:503-510) | `ErrAmbiguousProviderID`; DB errors passed through | service.go:168, 240 |
| `normalizeProviderTitleType` | `(provider string, titleType *string) (*string, error)` (service.go:513) | `nil`/`""` → `nil` (service.go:514-515); tmdb `tv`/`tv_show` → `series` (service.go:519-520); validates against the three Milo types | `ErrInvalidTitleType` (service.go:523-524) | service.go:162 |
| `derefTitleType` | `(titleType *string) string` (service.go:530) | Pointer → string (`nil` → `""`) | — | service.go:190 |

### resolver.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `NewResolver` | `NewResolver(anilistClient anilist.AniListClient, tmdbClient tmdb.TMDBClient) Resolver` (resolver.go:30) | Builds the concrete resolver | — | service.go:44 |
| `ResolveByProvider` | `(r *resolver) ResolveByProvider(ctx context.Context, provider, providerID, titleType string) (*ExternalTitle, error)` (resolver.go:39) | Dispatches by provider string to the by-ID resolvers | `fmt.Errorf("unsupported provider: %s")` (resolver.go:48) | service.go:190 |
| `ResolveFromAniList` | `(r *resolver) ResolveFromAniList(ctx context.Context, query string) (*ExternalTitle, error)` (resolver.go:53) | **Stub** — query-based anime resolution, TODO comment | `ErrExternalAPINotImplemented` (resolver.go:58) | nobody (interface member) |
| `ResolveFromTMDB` | `(r *resolver) ResolveFromTMDB(ctx context.Context, query string, titleType string) (*ExternalTitle, error)` (resolver.go:62) | **Stub** — query-based TMDB resolution, TODO comment | `ErrExternalAPINotImplemented` (resolver.go:68) | nobody (interface member) |
| `resolveFromAniListByID` | `(r *resolver) resolveFromAniListByID(ctx context.Context, providerID string) (*ExternalTitle, error)` (resolver.go:72) | Parses numeric ID, `GetAnimeByID` (resolver.go:82); canonical name = English → Romaji → Native fallback (resolver.go:87-93); year from `SeasonYear` then `StartDate.Year` (resolver.go:96-102); poster ExtraLarge → Large (resolver.go:104-107); `ProviderURL` `https://anilist.co/anime/{id}` (resolver.go:111); `TitleType: anime`, `Themes: []{}` (resolver.go:113, 118) | `ErrExternalAPINotImplemented` if client nil (resolver.go:73-75); `"invalid AniList ID"` (resolver.go:79); `"fetch AniList title"` (resolver.go:84) | resolver.go:41 |
| `resolveFromTMDBByID` | `(r *resolver) resolveFromTMDBByID(ctx context.Context, providerID, titleType string) (*ExternalTitle, error)` (resolver.go:122) | Movie → `GetMovieByID` + `mapTMDBMovieDetails` (resolver.go:133-138); series → `GetTVShowByID` + `mapTMDBTVShowDetails` (resolver.go:139-144) | `ErrExternalAPINotImplemented` if client nil (resolver.go:123-125); `"invalid TMDB ID"` (resolver.go:129); `ErrTitleTypeRequired` for other types (resolver.go:145-146) | resolver.go:43 |
| `resolveFromTraktByID` | `(r *resolver) resolveFromTraktByID(ctx context.Context, providerID string) (*ExternalTitle, error)` (resolver.go:150) | **Stub** — Trakt TODO | `ErrExternalAPINotImplemented` (resolver.go:159) | resolver.go:45 |
| `mapTMDBMovieDetails` | `(providerID string, movie *tmdb.MovieDetails) *ExternalTitle` (resolver.go:162) | `movie.Title` → canonical (resolver.go:171), `ReleaseDate` → year (resolver.go:173), `PosterPath` → poster URL (resolver.go:174), genre names; `ProviderURL` `https://www.themoviedb.org/movie/{id}` (resolver.go:170); `Themes: []{}` (resolver.go:177) | — | resolver.go:138 |
| `mapTMDBTVShowDetails` | `(providerID string, show *tmdb.TVShowDetails) *ExternalTitle` (resolver.go:181) | Same for TV: `show.Name` (resolver.go:190), `FirstAirDate` (resolver.go:192), `/tv/{id}` URL (resolver.go:189); `TitleType: series` (resolver.go:191) | — | resolver.go:144 |
| `stringPointer` | `(value string) *string` (resolver.go:200) | `""` → `nil` else pointer | — | resolver.go:104-107, 111-118, 170-177, 189-196 |
| `yearFromDate` | `(date string) *int32` (resolver.go:207) | First 4 chars of an ISO date → year; short/parse-fail → nil | — | resolver.go:173, 192 |

### handler.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `NewHandler` | `NewHandler(service Service) *Handler` (handler.go:18) | Constructs the handler | — | cmd/main.go:322 |
| `GetTitleByID` | `(h *Handler) GetTitleByID(w http.ResponseWriter, r *http.Request)` (handler.go:23) | `GET /api/v1/titles/{id}`; UUID parse failure → 400 (handler.go:26-30) | delegates to `handleError` | cmd/api.go:146 |
| `GetTitleDetailByID` | `(h *Handler) GetTitleDetailByID(w http.ResponseWriter, r *http.Request)` (handler.go:43) | `GET /api/v1/titles/{id}/detail` | delegates | cmd/api.go:147 |
| `SearchTitles` | `(h *Handler) SearchTitles(w http.ResponseWriter, r *http.Request)` (handler.go:61) | `GET /api/v1/titles/search`; missing `q` → 400 (handler.go:63-67); `type` optional (handler.go:69-73); `limit` parsed with silent fallback to 50 (handler.go:75-81) | delegates | cmd/api.go:145 |
| `CreateTitle` | `(h *Handler) CreateTitle(w http.ResponseWriter, r *http.Request)` (handler.go:94) | `POST /api/v1/titles`; JSON decode failure → 400 (handler.go:96-99); success → 201 (handler.go:110) | delegates | cmd/api.go:148 |
| `GetOrCreateByProviderID` | `(h *Handler) GetOrCreateByProviderID(w http.ResponseWriter, r *http.Request)` (handler.go:114) | `GET /api/v1/titles/provider/{provider}/{provider_id}`; type from `type` or `title_type` query param (handler.go:117-120); empty provider/ID → 400 (handler.go:122-125) | delegates | cmd/api.go:149 |
| `handleError` | `(h *Handler) handleError(w http.ResponseWriter, r *http.Request, err error)` (handler.go:142) | Maps sentinels via `errors.Is` (so wrapped errors still match): `ErrTitleNotFound`→404 (144-145), `ErrInvalidTitleType`→400 (146-147), `ErrTitleTypeRequired`→400 (148-149), `ErrAmbiguousProviderID`→400 (150-151), `ErrProviderIDNotFound`→404 (152-153), `ErrExternalAPINotImplemented`→501 (154-155), `ErrExternalAPIFailed`→503 (156-157), `ErrInsufficientTitleData`→400 (158-159), default→500 + slog (160-163) | — | all five handlers |

## 6. Dependencies

**Internal packages**
- `internal/adapters/postgres` — the sqlc `Querier` interface and generated model types; injected in `NewService` (service.go:41). Generated code (from `internal/adapters/postgres/queries/*.sql`, do not edit).
- `internal/anilist` — `anilist.AniListClient` interface; used only through the resolver (resolver.go:24, 82).
- `internal/tmdb` — `tmdb.TMDBClient` interface, `MovieDetails`/`TVShowDetails` models, `tmdb.GetPosterURL` (resolver.go:25, 133-144; service.go:362, 369).
- `internal/metadata` — `metadatapkg.TitleMetadata` and the `MetadataFetcher` contract (service.go:21-23, 330); wired with `metadata.NewService` in cmd/main.go:317.
- `internal/utils` — `WriteError`/`WriteSuccess`/`DecodeJSON` response helpers (handler.go:30, 96, etc.).
- stdlib: `log/slog` (logging), `errors`, `fmt`, `sort`, `strconv`, `strings`; `github.com/google/uuid`; `github.com/jackc/pgx/v5` (+ `pgtype`) for `pgx.ErrNoRows` checks and pgtype conversions.

**DB tables / queries** (all via sqlc; SQL in `internal/adapters/postgres/queries/`)
- `unified_titles` — `CreateUnifiedTitle` (unified_titles.sql:1-6), `GetUnifiedTitleByID` (unified_titles.sql:8-9), `SearchUnifiedTitles` (unified_titles.sql:11-15), `SearchUnifiedTitlesByType` (unified_titles.sql:17-22), `DeleteUnifiedTitle` (unified_titles.sql:37-39), `ListRelatedTitles` (unified_titles.sql:47-56).
- `title_provider_ids` — `CreateTitleProviderID` (title_provider_ids.sql:1-7), `GetTitleProviderIDs` (title_provider_ids.sql:9-11), `GetUnifiedTitleByProviderIDAndType` (title_provider_ids.sql:13-16), `ListUnifiedTitlesByProviderID` (title_provider_ids.sql:18-21).
- Schema: `unified_titles` (00001_initial_schema.sql:134-146) and `title_provider_ids` (00001_initial_schema.sql:153-169); type-aware unique constraint at 00001_initial_schema.sql:164. See [schema.md](./schema.md).
- Redis / external APIs: none directly — all external calls go through the anilist/tmdb clients (which do their own caching) and the metadata service.

**Consumers of `entities.Service`**
- `internal/discover` — declares its own narrow interface (discover/service.go:92) and calls `GetOrCreateTitleByProviderID` during refresh (discover/service.go:684); candidates carry `entityTitleType` (`anime`, `movie`, `series`) from the discover query builders (discover/service.go:771, 850, 858).
- `internal/watchlist` — narrow interface (watchlist/service.go:24), `GetTitleByID` per entry; skips entries whose title is gone (watchlist/service.go:61-63).
- `internal/watchhistory` — via `entitiesAdapter` in cmd/main.go:46-51 adapting `GetTitleByID` to `watchhistory.TitleInfo` (watchhistory/service.go:18); called at watchhistory/service.go:80, 172, 200, 250, 279.
- `internal/agent` — `TitleSearcher`/`TitleDetailer` (cmd/main.go:356-357) back the `search_titles` tool (read_only_tools.go:363, call at 392) and `get_title_details` tool (read_only_tools.go:503, call at 525); also uses `entities.ValidTitleType` (read_only_tools.go:381) and the DTOs for YAML tool results (tool_result_yaml.go:142-207).

## 7. Gotchas & design decisions

- **Type-aware identity is the whole game.** The same TMDB numeric ID can be a movie or a TV show, so the mapping key is `(provider, provider_id, title_type)` with a DB unique constraint (00001_initial_schema.sql:164) and Milo's own type vocabulary (`anime|movie|series`, types.go:22-24). The resolver normalizes provider-native `tv`/`tv_show` → `series` (service.go:519-520) and `movie`/`series` are the only TMDB paths (resolver.go:133-144) — "tv" never reaches the DB.
- **TMDB resolution requires a title type.** Without it the service refuses (`ErrTitleTypeRequired`, service.go:181-182) rather than guessing, because `resolveFromTMDBByID` needs the type to pick the endpoint (resolver.go:145-146). AniList has no such requirement — every AniList ID is an anime (resolver.go:113).
- **Ambiguity is an error, not a merge.** If a provider ID maps to multiple canonical titles (different title types), `lookupTitleByProviderID` returns `ErrAmbiguousProviderID` (service.go:509) → 400 (handler.go:150-151). There is no dedupe/merge machinery; callers must disambiguate by passing a type.
- **Concurrent-create race is handled by cleanup, not locking.** Two simultaneous get-or-creates for the same provider ID can both miss the lookup, both insert titles, and one loses the `CreateTitleProviderID` unique-violation race; the loser deletes its orphan title (service.go:238) and re-looks-up to return the winner's row (service.go:240-246). The orphan window exists between the two inserts (service.go:206 and 223) — `unified_titles` rows are only referenced by the mapping row, so deletion is safe.
- **`backdropFromTMDB` type-asserts the resolver** to `*resolver` (service.go:347) to reach the concrete tmdb client. It silently returns nil for any other `Resolver` implementation — safe only because `NewService` always builds a `resolver` (service.go:41-47). A mocked resolver in tests loses backdrops, not correctness.
- **`Title` always equals `CanonicalName`** (service.go:291). The `Title` field exists for the app's display convention; there is no separate display-name storage.
- **Backdrop lookup only honors tmdb mappings** (service.go:326); anime titles never get a backdrop from this path (AniList has no backdrop in `ExternalTitle`).
- **Related-titles heuristic**: genre overlap counts double (service.go:401), comparison is case/whitespace-insensitive (service.go:438), only same-type titles qualify (service.go:398), hard cap 8 results with `RelationType: "similar"` (service.go:415-432). Scores are ints; ties break alphabetically (service.go:412). The SQL pre-filters via array overlap `genres && $3::text[] OR themes && $4::text[]` (unified_titles.sql:51-54) with a GIN index on genres (00001_initial_schema.sql:150).
- **External titles always come back with empty themes.** AniList data maps genres only, TMDB has no themes at all: `Themes: []{}` in all three mappers (resolver.go:118, 177, 196). Themes on unified titles only arrive via manual `CreateTitle`.
- **Search is a naive substring match**: `ILIKE '%'||$1||'%'` (unified_titles.sql:13, 19) with no escaping — a user query containing `%` or `_` acts as a wildcard (parameterized, so no SQL injection, but wildcard injection is possible). Ordering is `created_at DESC`, so new titles outrank relevance (unified_titles.sql:14, 21); the same ordering feeds `ListRelatedTitles` (unified_titles.sql:55).
- **The `validate` tags on `CreateTitleBody` are decorative.** `utils.DecodeJSON` doesn't run a validator and the handler explicitly notes validation is left to the service (handler.go:101-102); the service only checks the title type (service.go:124-126) — year range, URL format, and lengths are unenforced.
- **SQL has more than the code uses.** `UpdateUnifiedTitle` (unified_titles.sql:24-35), `UpsertTitleProviderID` (title_provider_ids.sql:27-40), and `DeleteTitleProviderID` (title_provider_ids.sql:23-25) are generated into the `Querier` but never called by any Go code (grep confirms only querier.go/sql.go references). Editing titles through the API is currently impossible — `CreateTitle` is insert-only.
- **Dead error paths.** `ErrProviderIDNotFound`, `ErrExternalAPIFailed`, `ErrInsufficientTitleData` are mapped in `handleError` (handler.go:152-159) but nothing in the module ever returns them (grep confirms); `ErrExternalAPINotImplemented` is the only "live" one of that group, returned by the stub resolvers (resolver.go:58, 68, 159) → 501.
- **Silent limit fallbacks everywhere**: invalid `limit` query → default 50 in the handler (handler.go:77-80), out-of-range limit → clamped to 50 in the service (service.go:82-84), `limit` param on the detail-related query capped at 32 candidates (service.go:382).
- **Year parsing is a naive `date[:4]` slice** (resolver.go:212); it returns nil on any malformed date instead of erroring — fine for TMDB ISO dates, silently drops data otherwise. AniList's year prefers `SeasonYear` over `StartDate.Year` (resolver.go:96-102).
- **Canonical-name selection for anime** prefers English, falls back to Romaji, then Native (resolver.go:87-93); TMDB uses `movie.Title`/`show.Name` verbatim (resolver.go:171, 190). Provider titles are stored in `title_provider_ids.provider_title` as the canonical name at mapping time (service.go:229), so the mapping snapshot doesn't drift when the canonical name changes — though nothing updates it either (see the unused `UpsertTitleProviderID` note above).
- **Detail enrichment failures are swallowed** with warnings (service.go:320-322, 384-387) — the title sheet degrades to no backdrop/no related titles rather than 500ing.

## 8. Tests

There are **no test files in `internal/entities/`** — the package is exercised only indirectly by consumers using fake implementations:

- `internal/watchlist/service_test.go` — `fakeTitleLookup` implements the `GetTitleByID` slice of the service interface (watchlist/service_test.go:42); covers title-present, `ErrTitleNotFound` (watchlist/service_test.go:96), and nil-title skips.
- `internal/discover/service_test.go` — `fakeEntitiesResolver`/`blockingEntitiesResolver` stand in for `GetOrCreateTitleByProviderID` (discover/service_test.go:130, 155); asserts refresh resolves entities and warms metadata in equal counts within the concurrency cap (discover/service_test.go:415-424).
- `internal/agent/read_only_tools_test.go` — exercises the `search_titles`/`get_title_details` tools against mock searcher/detailer deps.

Because the module's own logic (get-or-create orchestration, related-title scoring, resolver mapping) has no direct tests, changes to service.go/resolver.go rely on the consumer tests plus manual verification. Run: `go test ./...` from `api/`.
