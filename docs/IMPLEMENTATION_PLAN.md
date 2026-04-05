# Implementation Plan: Provider Connection & Metadata Caching

**Created:** 2026-04-05  
**Status:** Planning  
**Scope:** Pre-onboarding provider connection, metadata caching architecture, AniList integration

---

## Table of Contents

1. [Overview](#overview)
2. [User Flow Changes](#user-flow-changes)
3. [Metadata Caching Architecture](#metadata-caching-architecture)
4. [AniList Integration](#anilist-integration)
5. [Database Changes](#database-changes)
6. [API Implementation](#api-implementation)
7. [Flutter Implementation](#flutter-implementation)
8. [File Change Manifest](#file-change-manifest)
9. [Implementation Order](#implementation-order)

---

## Overview

### Goals

1. **Provider Connection Before Onboarding**: Users connect AniList (optional) before the taste quiz to unlock anime features
2. **Anime Feature Gating**: Anime options are completely hidden unless AniList is connected
3. **Three-Tier Metadata Caching**: Redis → PostgreSQL → Provider API flow for title metadata
4. **Provider Split**: AniList for anime metadata, TMDB for western content

### Key Design Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| AniList connection timing | Before onboarding | Clean UX, forced choice upfront |
| Anime visibility without AniList | Completely hidden | No mixed sources, cleaner experience |
| PostgreSQL TTL for metadata | Indefinite | Movie/series metadata rarely changes; needed for AI pipeline |
| Redis TTL for metadata | 24 hours | Hot cache layer for frequently accessed titles |
| AniList API auth for metadata | App-level (no user token) | User tokens only needed for watch history/lists |
| Stale data strategy | Serve stale, refresh async | Better UX, eventual consistency |

---

## User Flow Changes

### Current Flow
```
Splash → Google Auth → Taste Quiz → Provider Connections → Home
```

### New Flow
```
Splash → Google Auth → Provider Connection Screen → Taste Quiz → Home
                              ↓
                     [Connect AniList?]
                              ↓
                     Yes → OAuth → anime_enabled = true
                     No/Skip → anime_enabled = false
```

### Flow Logic Details

```
1. User completes Google Auth
2. Navigate to /provider-connections (NEW)
3. Show AniList connection option with explanation:
   - "Connect AniList to unlock anime recommendations"
   - "You can always connect later in settings"
4. User choice:
   - Connect → OAuth flow → store token → anime_enabled = true
   - Skip → anime_enabled = false
5. Navigate to /quiz
6. Taste Quiz adapts:
   - If anime_enabled: show "anime/western/both" question
   - If !anime_enabled: skip to western-only flow, hide all anime options
7. Quiz completion → /home/chat
```

### Returning User Logic (Splash Screen)

```
1. Check auth state
2. If unauthenticated → /
3. If authenticated:
   a. Check onboarding status
   b. If not completed:
      - Check if provider_connections_shown = true
      - If not shown → /provider-connections
      - If shown → /quiz
   c. If completed → /home/chat
```

---

## Metadata Caching Architecture

### Three-Tier Cache-Aside Pattern

```
┌─────────────────────────────────────────────────────────────────┐
│                        API Request                               │
│                    GET /titles/{id}/metadata                     │
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│                     1. Check Redis                               │
│                     Key: metadata:{provider}:{id}                │
│                     TTL: 24 hours                                │
└─────────────────────────────────────────────────────────────────┘
                    │                       │
                  HIT                     MISS
                    │                       │
                    ▼                       ▼
              Return JSON      ┌──────────────────────────────────┐
                               │      2. Check PostgreSQL          │
                               │      Table: title_metadata_cache  │
                               │      TTL: Indefinite              │
                               └──────────────────────────────────┘
                                       │                │
                                     HIT              MISS
                                       │                │
                                       ▼                ▼
                              ┌────────────────┐  ┌─────────────────────┐
                              │ Warm Redis     │  │ 3. Fetch Provider   │
                              │ (async)        │  │    TMDB or AniList  │
                              │ Return JSON    │  └─────────────────────┘
                              └────────────────┘            │
                                                            ▼
                                                 ┌─────────────────────┐
                                                 │ 4. Store PostgreSQL │
                                                 │    (sync)           │
                                                 └─────────────────────┘
                                                            │
                                                            ▼
                                                 ┌─────────────────────┐
                                                 │ 5. Cache Redis      │
                                                 │    (async)          │
                                                 └─────────────────────┘
                                                            │
                                                            ▼
                                                      Return JSON
```

### Cache Key Structure

```
# Redis keys
metadata:tmdb:movie:{tmdb_id}
metadata:tmdb:tv:{tmdb_id}
metadata:anilist:anime:{anilist_id}

# Example
metadata:tmdb:movie:550        # Fight Club
metadata:anilist:anime:21      # ONE PUNCH MAN
```

### Provider Routing Logic

```go
func (s *MetadataService) GetMetadata(ctx context.Context, titleType string, providerID string) (*TitleMetadata, error) {
    // Determine provider based on title type or explicit provider
    provider := s.determineProvider(titleType)
    
    switch provider {
    case "anilist":
        return s.getFromAniList(ctx, providerID)
    case "tmdb":
        return s.getFromTMDB(ctx, titleType, providerID)
    default:
        return nil, ErrUnknownProvider
    }
}

func (s *MetadataService) determineProvider(titleType string) string {
    if titleType == "anime" {
        return "anilist"
    }
    return "tmdb" // movies, tv shows
}
```

### Stale Data Handling (Airing Shows)

For ongoing/airing content, we track freshness:

```go
type CachedMetadata struct {
    Data       TitleMetadata
    FetchedAt  time.Time
    Status     string // "completed", "airing", "upcoming"
    NextAiring *time.Time
}

func (s *MetadataService) shouldRefresh(cached *CachedMetadata) bool {
    // Completed content: never refresh
    if cached.Status == "completed" {
        return false
    }
    
    // Airing content: refresh if next airing time passed
    if cached.NextAiring != nil && time.Now().After(*cached.NextAiring) {
        return true
    }
    
    // Upcoming content: refresh weekly
    if cached.Status == "upcoming" {
        return time.Since(cached.FetchedAt) > 7*24*time.Hour
    }
    
    return false
}
```

### Failure Modes & Graceful Degradation

| Scenario | Behavior |
|----------|----------|
| Redis down | Skip Redis, query PG directly, slower but works |
| PostgreSQL down | If Redis has data, serve it; else return error |
| Provider API down | Serve stale data if available, mark as stale |
| Provider rate limited | Queue for retry, serve stale data |

```go
func (s *MetadataService) GetWithFallback(ctx context.Context, key CacheKey) (*TitleMetadata, error) {
    // Try Redis
    if data, err := s.redis.Get(ctx, key); err == nil {
        return data, nil
    } else if !errors.Is(err, redis.Nil) {
        s.logger.Warn("Redis error, falling back to PG", "error", err)
    }
    
    // Try PostgreSQL
    if data, err := s.db.GetCachedMetadata(ctx, key); err == nil {
        // Warm Redis asynchronously
        go s.warmRedis(context.Background(), key, data)
        return data, nil
    } else if !errors.Is(err, sql.ErrNoRows) {
        s.logger.Warn("PG error", "error", err)
        // Don't fail here if we can still try provider
    }
    
    // Fetch from provider
    data, err := s.fetchFromProvider(ctx, key)
    if err != nil {
        return nil, fmt.Errorf("all sources failed: %w", err)
    }
    
    // Persist synchronously to PG
    if err := s.db.UpsertCachedMetadata(ctx, key, data); err != nil {
        s.logger.Error("Failed to persist to PG", "error", err)
    }
    
    // Warm Redis asynchronously
    go s.warmRedis(context.Background(), key, data)
    
    return data, nil
}
```

---

## AniList Integration

### API Overview

- **Endpoint**: `https://graphql.anilist.co`
- **Auth for metadata**: Not required (public GraphQL API)
- **Auth for user data**: OAuth2 (user token)
- **Rate limit**: 90 requests/minute

### OAuth Flow (User Connection)

```
1. User clicks "Connect AniList"
2. App calls: GET /api/v1/providers/anilist/auth
3. Backend generates state, stores in oauth_states table
4. Backend returns auth URL:
   https://anilist.co/api/v2/oauth/authorize
   ?client_id={ANILIST_CLIENT_ID}
   &redirect_uri={CALLBACK_URL}
   &response_type=code
5. User authorizes in browser
6. AniList redirects to callback with code
7. App captures code, calls: POST /api/v1/providers/anilist/callback
8. Backend exchanges code for token
9. Backend stores encrypted token in provider_tokens
10. Returns success to app
```

### GraphQL Client Structure

```go
// api/internal/anilist/client.go

type Client struct {
    endpoint   string
    httpClient *http.Client
    logger     *slog.Logger
}

type AniListClient interface {
    // Metadata (no auth required)
    GetAnimeByID(ctx context.Context, id int) (*AnimeMetadata, error)
    SearchAnime(ctx context.Context, query string) ([]AnimeMetadata, error)
    GetPopularAnime(ctx context.Context, page int) ([]AnimeMetadata, error)
    GetSeasonalAnime(ctx context.Context, year int, season string) ([]AnimeMetadata, error)
    
    // User data (requires user token)
    GetUserAnimeList(ctx context.Context, token string, userID int) ([]UserAnimeEntry, error)
    GetUserProfile(ctx context.Context, token string) (*UserProfile, error)
}
```

### GraphQL Query Examples

```graphql
# Get anime by ID (no auth)
query ($id: Int!) {
  Media(id: $id, type: ANIME) {
    id
    idMal
    title {
      romaji
      english
      native
    }
    description
    coverImage {
      large
      extraLarge
    }
    bannerImage
    genres
    episodes
    duration
    status
    season
    seasonYear
    studios {
      nodes {
        name
        isAnimationStudio
      }
    }
    averageScore
    popularity
    nextAiringEpisode {
      airingAt
      episode
    }
  }
}

# Search anime
query ($search: String!) {
  Page(page: 1, perPage: 20) {
    media(search: $search, type: ANIME, sort: POPULARITY_DESC) {
      id
      title {
        romaji
        english
      }
      coverImage {
        large
      }
      genres
      averageScore
    }
  }
}
```

### Metadata Model Mapping

```go
// Unified metadata structure that works for both TMDB and AniList

type TitleMetadata struct {
    // Core identity
    ID            string   `json:"id"`           // Internal unified ID
    ProviderID    string   `json:"provider_id"`  // TMDB ID or AniList ID
    Provider      string   `json:"provider"`     // "tmdb" or "anilist"
    
    // Basic info
    Title         string   `json:"title"`
    OriginalTitle string   `json:"original_title"`
    Synopsis      string   `json:"synopsis"`
    TitleType     string   `json:"title_type"`   // "movie", "tv", "anime"
    
    // Media
    PosterURL     string   `json:"poster_url"`
    BackdropURL   string   `json:"backdrop_url"`
    
    // Classification
    Genres        []string `json:"genres"`
    Themes        []string `json:"themes,omitempty"` // AniList has themes
    
    // Details
    Year          int      `json:"year"`
    Status        string   `json:"status"`       // "released", "airing", "upcoming"
    EpisodeCount  *int     `json:"episode_count,omitempty"`
    Runtime       *int     `json:"runtime,omitempty"`
    
    // Ratings
    Rating        float64  `json:"rating"`
    Popularity    int      `json:"popularity"`
    
    // Airing info (for ongoing content)
    NextAiring    *time.Time `json:"next_airing,omitempty"`
    
    // Metadata
    FetchedAt     time.Time `json:"fetched_at"`
}

// Map AniList response to unified model
func MapAniListToMetadata(al *AniListMedia) TitleMetadata {
    title := al.Title.English
    if title == "" {
        title = al.Title.Romaji
    }
    
    var nextAiring *time.Time
    if al.NextAiringEpisode != nil {
        t := time.Unix(int64(al.NextAiringEpisode.AiringAt), 0)
        nextAiring = &t
    }
    
    return TitleMetadata{
        ProviderID:    strconv.Itoa(al.ID),
        Provider:      "anilist",
        Title:         title,
        OriginalTitle: al.Title.Native,
        Synopsis:      al.Description,
        TitleType:     "anime",
        PosterURL:     al.CoverImage.ExtraLarge,
        BackdropURL:   al.BannerImage,
        Genres:        al.Genres,
        Year:          al.SeasonYear,
        Status:        mapAniListStatus(al.Status),
        EpisodeCount:  &al.Episodes,
        Rating:        float64(al.AverageScore) / 10.0,
        Popularity:    al.Popularity,
        NextAiring:    nextAiring,
        FetchedAt:     time.Now(),
    }
}
```

---

## Database Changes

### New Migration: `00004_metadata_cache.sql`

```sql
-- +goose Up

-- Metadata cache table for storing provider responses
CREATE TABLE title_metadata_cache (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Provider identification
    provider TEXT NOT NULL CHECK (provider IN ('tmdb', 'anilist')),
    provider_id TEXT NOT NULL,
    title_type TEXT NOT NULL CHECK (title_type IN ('movie', 'tv', 'anime')),
    
    -- Cached data
    payload JSONB NOT NULL,
    
    -- Status for refresh logic
    status TEXT NOT NULL DEFAULT 'unknown' CHECK (status IN ('released', 'completed', 'airing', 'upcoming', 'unknown')),
    next_airing_at TIMESTAMPTZ,
    
    -- Cache metadata
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Unique constraint
    UNIQUE (provider, provider_id)
);

-- Index for lookups
CREATE INDEX idx_metadata_cache_lookup ON title_metadata_cache (provider, provider_id);
CREATE INDEX idx_metadata_cache_status ON title_metadata_cache (status) WHERE status IN ('airing', 'upcoming');
CREATE INDEX idx_metadata_cache_next_airing ON title_metadata_cache (next_airing_at) WHERE next_airing_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS title_metadata_cache;
```

### Schema Updates to `users` Table

```sql
-- Add to 00004 or create 00005

-- Track if user has seen provider connection screen
ALTER TABLE users ADD COLUMN IF NOT EXISTS provider_connections_shown BOOLEAN DEFAULT FALSE;

-- Track anime feature enablement
ALTER TABLE users ADD COLUMN IF NOT EXISTS anime_enabled BOOLEAN DEFAULT FALSE;
```

### SQLC Queries for Metadata Cache

```sql
-- name: GetCachedMetadata :one
SELECT * FROM title_metadata_cache
WHERE provider = $1 AND provider_id = $2;

-- name: UpsertCachedMetadata :one
INSERT INTO title_metadata_cache (
    provider, provider_id, title_type, payload, status, next_airing_at, fetched_at
) VALUES (
    $1, $2, $3, $4, $5, $6, NOW()
)
ON CONFLICT (provider, provider_id) DO UPDATE SET
    payload = EXCLUDED.payload,
    status = EXCLUDED.status,
    next_airing_at = EXCLUDED.next_airing_at,
    fetched_at = NOW(),
    updated_at = NOW()
RETURNING *;

-- name: GetStaleAiringMetadata :many
SELECT * FROM title_metadata_cache
WHERE status IN ('airing', 'upcoming')
  AND (next_airing_at IS NULL OR next_airing_at < NOW())
LIMIT $1;

-- name: DeleteCachedMetadata :exec
DELETE FROM title_metadata_cache
WHERE provider = $1 AND provider_id = $2;
```

---

## API Implementation

### New Package Structure

```
api/internal/
├── anilist/
│   ├── client.go           # GraphQL client
│   ├── cached_client.go    # Redis caching wrapper
│   ├── models.go           # AniList-specific models
│   └── queries.go          # GraphQL query strings
├── metadata/
│   ├── service.go          # MetadataService (3-tier cache)
│   ├── handler.go          # HTTP handlers
│   ├── models.go           # Unified TitleMetadata model
│   ├── cache_keys.go       # Redis key patterns
│   └── refresher.go        # Background refresh for airing content
└── providers/
    └── handler.go          # Add AniList OAuth endpoints
```

### MetadataService Interface

```go
// api/internal/metadata/service.go

type MetadataService struct {
    redis      *redis.Client
    db         postgres.Querier
    tmdb       tmdb.TMDBClient
    anilist    anilist.AniListClient
    logger     *slog.Logger
}

type Service interface {
    // Get metadata with 3-tier caching
    GetMetadata(ctx context.Context, provider, providerID string) (*TitleMetadata, error)
    
    // Batch get for efficiency
    GetMetadataBatch(ctx context.Context, keys []MetadataKey) (map[string]*TitleMetadata, error)
    
    // Search (no caching, pass-through)
    SearchTitles(ctx context.Context, query string, includeAnime bool) ([]TitleMetadata, error)
    
    // Discover (uses existing TMDB caching + new AniList caching)
    GetDiscoverResults(ctx context.Context, titleType string, filters DiscoverFilters) ([]TitleMetadata, error)
    
    // Force refresh
    RefreshMetadata(ctx context.Context, provider, providerID string) (*TitleMetadata, error)
}
```

### HTTP Endpoints

```go
// New endpoints to add

// Metadata
GET  /api/v1/metadata/{provider}/{id}           // Get single title metadata
POST /api/v1/metadata/batch                      // Get multiple titles
GET  /api/v1/search?q={query}&anime={bool}       // Search across providers

// Provider connections
GET  /api/v1/providers/anilist/auth              // Get OAuth URL
POST /api/v1/providers/anilist/callback          // Handle OAuth callback
DELETE /api/v1/providers/anilist                 // Disconnect AniList

// User state
GET  /api/v1/users/me/anime-enabled              // Check if anime features enabled
```

### main.go Updates

```go
// Add to existing setup

// AniList client (no API key needed for public queries)
anilistClient := anilist.NewClient(logger)

// Metadata service with 3-tier caching
metadataService := metadata.NewService(
    redisClient,
    dbQueries,
    tmdbClient,      // existing
    anilistClient,   // new
    logger,
)

// Start metadata refresher for airing content
metadataRefresher := metadata.NewRefresher(metadataService, logger)
go metadataRefresher.Start(ctx)

// Register routes
metadataHandler := metadata.NewHandler(metadataService, logger)
router.Get("/api/v1/metadata/{provider}/{id}", metadataHandler.GetMetadata)
router.Post("/api/v1/metadata/batch", metadataHandler.GetMetadataBatch)
```

---

## Flutter Implementation

### New Provider Connection Screen

```
app/lib/features/onboarding/presentation/
├── provider_connection_screen.dart    # NEW
├── splash_screen.dart                 # MODIFY
├── start_screen.dart
└── taste_quiz_screen.dart             # MODIFY
```

### provider_connection_screen.dart

```dart
class ProviderConnectionScreen extends ConsumerStatefulWidget {
  const ProviderConnectionScreen({super.key});

  @override
  ConsumerState<ProviderConnectionScreen> createState() => _ProviderConnectionScreenState();
}

class _ProviderConnectionScreenState extends ConsumerState<ProviderConnectionScreen> {
  bool _isConnecting = false;

  Future<void> _connectAniList() async {
    setState(() => _isConnecting = true);
    
    try {
      // Get OAuth URL from backend
      final authUrl = await ref.read(providerApiProvider).getAuthUrl('anilist');
      
      // Open in browser/webview
      final result = await launchUrl(Uri.parse(authUrl));
      
      // Handle callback (deep link or manual input)
      // ... OAuth flow completion
      
      // Update state
      await ref.read(providerConnectionsProvider.notifier).refresh();
      
      // Navigate to quiz
      if (mounted) {
        context.go('/quiz');
      }
    } catch (e) {
      // Show error
    } finally {
      setState(() => _isConnecting = false);
    }
  }

  void _skipForNow() {
    // Mark as shown, proceed without anime
    ref.read(onboardingApiProvider).markProviderConnectionsShown();
    context.go('/quiz');
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(24.0),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              // AniList logo/icon
              const Icon(Icons.animation, size: 80),
              
              const SizedBox(height: 32),
              
              Text(
                'Unlock Anime Recommendations',
                style: Theme.of(context).textTheme.headlineSmall,
                textAlign: TextAlign.center,
              ),
              
              const SizedBox(height: 16),
              
              Text(
                'Connect your AniList account to get personalized anime recommendations. '
                'We\'ll use your watch history and preferences to suggest titles you\'ll love.',
                style: Theme.of(context).textTheme.bodyMedium,
                textAlign: TextAlign.center,
              ),
              
              const SizedBox(height: 48),
              
              // Connect button
              FilledButton.icon(
                onPressed: _isConnecting ? null : _connectAniList,
                icon: _isConnecting 
                    ? const SizedBox(
                        width: 20,
                        height: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.link),
                label: Text(_isConnecting ? 'Connecting...' : 'Connect AniList'),
              ),
              
              const SizedBox(height: 16),
              
              // Skip button
              TextButton(
                onPressed: _skipForNow,
                child: const Text('Skip for now'),
              ),
              
              const SizedBox(height: 24),
              
              Text(
                'You can always connect AniList later in Settings.\n'
                'Without AniList, you\'ll only see movie and TV show recommendations.',
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
                textAlign: TextAlign.center,
              ),
            ],
          ),
        ),
      ),
    );
  }
}
```

### Router Updates

```dart
// app/lib/app/router.dart

// Add new route
GoRoute(
  path: '/provider-connections',
  builder: (context, state) => const ProviderConnectionScreen(),
),

// Update redirect logic
redirect: (context, state) {
  final authState = ref.read(authProvider);
  final path = state.uri.path;
  
  // ... existing auth checks ...
  
  // New: Check if provider connections shown
  if (authState is AuthStateAuthenticated) {
    final onboardingStatus = ref.read(onboardingStatusProvider);
    
    if (!onboardingStatus.completed) {
      // Check if provider connections screen was shown
      if (!onboardingStatus.providerConnectionsShown && path != '/provider-connections') {
        return '/provider-connections';
      }
      // Check if quiz completed
      if (path != '/quiz' && path != '/provider-connections') {
        return '/quiz';
      }
    }
  }
  
  return null;
},
```

### Taste Quiz Modifications

```dart
// app/lib/features/onboarding/presentation/taste_quiz_screen.dart

// Add provider to check anime enablement
final animeEnabled = ref.watch(animeEnabledProvider);

// Modify question loading to filter based on anime status
Future<void> _loadQuestions() async {
  final animeEnabled = ref.read(animeEnabledProvider);
  final questions = await ref.read(quizRepositoryProvider).getQuestions(
    includeAnime: animeEnabled,
  );
  // ...
}

// In the content type question, conditionally show anime option
if (question.id == 'content_type') {
  // Filter options based on anime enablement
  final options = animeEnabled 
      ? question.options  // Show all: anime, western, both
      : question.options.where((o) => o.value != 'anime').toList();  // Hide anime
}
```

### New Providers

```dart
// app/lib/features/onboarding/providers/anime_enabled_provider.dart

final animeEnabledProvider = FutureProvider<bool>((ref) async {
  final connections = await ref.watch(providerConnectionsProvider.future);
  return connections.any((c) => c.provider == 'anilist' && c.connected);
});
```

---

## File Change Manifest

### API (Go) - New Files

| File | Description |
|------|-------------|
| `api/internal/anilist/client.go` | AniList GraphQL client |
| `api/internal/anilist/cached_client.go` | Redis caching wrapper |
| `api/internal/anilist/models.go` | AniList response models |
| `api/internal/anilist/queries.go` | GraphQL query strings |
| `api/internal/metadata/service.go` | 3-tier caching service |
| `api/internal/metadata/handler.go` | HTTP handlers |
| `api/internal/metadata/models.go` | Unified metadata model |
| `api/internal/metadata/cache_keys.go` | Redis key patterns |
| `api/internal/metadata/refresher.go` | Background refresh job |
| `api/internal/adapters/postgres/migrations/00004_metadata_cache.sql` | New migration |
| `api/internal/adapters/postgres/queries/metadata_cache.sql` | SQLC queries |

### API (Go) - Modified Files

| File | Changes |
|------|---------|
| `api/cmd/main.go` | Add AniList client, metadata service, new routes |
| `api/internal/adapters/postgres/queries/users.sql` | Add anime_enabled, provider_connections_shown queries |
| `api/internal/providers/handler.go` | Add AniList OAuth handlers (if not already present) |

### Flutter (Dart) - New Files

| File | Description |
|------|-------------|
| `app/lib/features/onboarding/presentation/provider_connection_screen.dart` | New screen |
| `app/lib/features/onboarding/providers/anime_enabled_provider.dart` | Anime feature flag |
| `app/lib/core/api/metadata_api.dart` | Metadata API client |
| `app/lib/core/api/metadata_models.dart` | Metadata models |

### Flutter (Dart) - Modified Files

| File | Changes |
|------|---------|
| `app/lib/app/router.dart` | Add route, update redirect logic |
| `app/lib/features/onboarding/presentation/splash_screen.dart` | Update navigation logic |
| `app/lib/features/onboarding/presentation/taste_quiz_screen.dart` | Conditional anime options |
| `app/lib/features/onboarding/data/quiz_repository.dart` | Add includeAnime parameter |
| `app/lib/features/onboarding/widgets/google_sign_in_button.dart` | Update post-auth navigation |

### Documentation - Modified Files

| File | Changes |
|------|---------|
| `MILO.md` | Add provider connection step, anime gating, metadata architecture |
| `docs/ARCHITECTURE.md` | Add metadata caching section, AniList integration |
| `docs/SCHEMA.md` | Add title_metadata_cache table, user columns |
| `docs/screens/implementations/01-onboarding/README.md` | Add provider connection step |

---

## Implementation Order

### Phase 1: Database & Core Infrastructure (Day 1)

1. **Create migration** `00004_metadata_cache.sql`
2. **Add SQLC queries** for metadata cache
3. **Add user columns** (anime_enabled, provider_connections_shown)
4. **Run migrations** and regenerate SQLC

### Phase 2: AniList Client (Day 1-2)

1. **Create `api/internal/anilist/` package**
   - client.go (GraphQL client)
   - models.go (response types)
   - queries.go (query strings)
2. **Write unit tests** for AniList client
3. **Add AniList to main.go** initialization

### Phase 3: Metadata Service (Day 2-3)

1. **Create `api/internal/metadata/` package**
   - service.go (3-tier caching logic)
   - models.go (unified metadata model)
   - cache_keys.go (Redis keys)
2. **Integrate TMDB and AniList** into metadata service
3. **Add HTTP handlers** for metadata endpoints
4. **Register routes** in main.go
5. **Write integration tests**

### Phase 4: Metadata Refresher (Day 3)

1. **Create refresher.go** for background jobs
2. **Add refresh logic** for airing content
3. **Integrate into main.go** startup

### Phase 5: Flutter Provider Connection Screen (Day 4)

1. **Create provider_connection_screen.dart**
2. **Add route** to router.dart
3. **Update navigation logic** in splash_screen, router redirect
4. **Update google_sign_in_button.dart** post-auth navigation

### Phase 6: Flutter Taste Quiz Updates (Day 4-5)

1. **Add anime_enabled_provider.dart**
2. **Modify taste_quiz_screen.dart** to conditionally show anime
3. **Update quiz_repository.dart** for anime filtering
4. **Test full onboarding flow**

### Phase 7: Documentation (Day 5)

1. **Update MILO.md**
2. **Update docs/ARCHITECTURE.md**
3. **Update docs/SCHEMA.md**
4. **Update onboarding README**

### Phase 8: Testing & Polish (Day 6)

1. **End-to-end testing** of full flow
2. **Edge case handling** (errors, timeouts, rate limits)
3. **Performance testing** of metadata caching
4. **Code review and cleanup**

---

## Success Criteria

- [ ] User can connect AniList before onboarding
- [ ] Anime options are hidden when AniList not connected
- [ ] Taste quiz adapts based on anime_enabled flag
- [ ] Metadata requests hit Redis first, then PG, then provider
- [ ] Airing content refreshes automatically when episodes air
- [ ] All existing tests pass
- [ ] New tests cover critical paths
- [ ] Documentation is updated

---

## Open Questions

1. **Deep linking for OAuth callback**: How should the Flutter app handle the OAuth redirect? In-app browser or external browser with deep link?

2. **AniList client ID**: Do we have an AniList application registered? Need `ANILIST_CLIENT_ID` and `ANILIST_CLIENT_SECRET` env vars.

3. **Rate limit handling**: Should we implement a shared rate limiter for AniList across all users, or per-user queuing?

4. **Existing provider_tokens**: The current `provider_tokens` table should work for AniList. Should we verify the encryption approach matches what we need?

5. **Watch history sync**: Deferred to separate task, but should the provider connection screen mention this benefit?

---

## References

- [AniList API Docs](https://anilist.gitbook.io/anilist-apiv2-docs)
- [AniList GraphQL Explorer](https://anilist.co/graphiql)
- [Existing TMDB implementation](./api/internal/tmdb/)
- [Current onboarding flow](./docs/screens/implementations/01-onboarding/)
