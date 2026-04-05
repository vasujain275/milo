# Search Results Implementation

**Component:** `SearchResultsOverlay`  
**Location:** `lib/features/search/widgets/search_results_overlay.dart`

---

## Design Specification Reference

See [SCREENS.md Section 9.2: Search Results](../../SCREENS.md#92-search-results)

---

## Overview

Search results appear inline, replacing the normal screen content when a search query is active. The results are displayed as a vertical list below the search bar, with different data sources depending on the screen scope:

- **Discover:** Searches all titles in the catalog (TMDB API)
- **Library:** Filters user's tracked titles only (local database)

The same UI structure is used for both scopes, with only the data source changing.

### Key Features

| Feature | Description |
|---------|-------------|
| Inline Display | Results replace normal content, appear below search bar |
| Scope-Aware | Different data sources for Discover vs Library |
| Empty State | Shows helpful message with suggestions when no results |
| Tap Navigation | Opens Title Detail Sheet on result tap |
| Performance | Debounced search, pagination, image caching |

---

## Visual Specification

```
┌─────────────────────────────────────────────────────────────┐
│  Search Bar (from parent)                                   │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│  ┌───────────────────────────────────────────────────────┐ │
│  │ [Poster]  Blade Runner 2049                           │ │
│  │  48x72    2017 • Movie                                 │ │
│  └───────────────────────────────────────────────────────┘ │  72px item
│                                                    4px gap   │
│  ┌───────────────────────────────────────────────────────┐ │
│  │ [Poster]  The Last of Us                              │ │
│  │  48x72    2023 • TV Series                            │ │
│  └───────────────────────────────────────────────────────┘ │  72px item
│                                                    4px gap   │
│  ┌───────────────────────────────────────────────────────┐ │
│  │ [Poster]  Everything Everywhere All at Once           │ │
│  │  48x72    2022 • Movie                                │ │
│  └───────────────────────────────────────────────────────┘ │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

### Empty State

```
┌─────────────────────────────────────────────────────────────┐
│  Search Bar: "the matrix 5"                                 │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│                         🔍                                  │
│                       (48px)                                │
│                                                             │
│               No results for "the matrix 5"                 │
│                                                             │
│          Try a different search or ask Milo                 │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

---

## Component Structure

```
SearchResultsOverlay (ConsumerWidget)
└── AnimatedSwitcher (transitions between states)
    ├── SearchResultShimmer (loading state)
    │   └── ListView.builder
    │       └── ShimmerItem[] × 8
    │
    ├── EmptyResults (empty state)
    │   └── Column
    │       ├── Icon (search, 48px)
    │       ├── Text ("No results for...")
    │       └── Text ("Try a different...")
    │
    └── ListView.builder (results state)
        └── SearchResultItem[]
            └── InkWell (tap target)
                └── Padding (16px H, 12px V)
                    └── Row
                        ├── ClipRRect (poster)
                        │   └── CachedNetworkImage
                        ├── SizedBox (12px gap)
                        └── Expanded
                            └── Column
                                ├── Text (title)
                                └── Text (metadata)
```

---

## Design Specifications

### Results List

| Property | Value |
|----------|-------|
| Layout | Vertical ListView |
| Item Height | 72px |
| Gap Between Items | 4px (SizedBox) |
| Dividers | None (per No-Line rule) |
| Background | Same as parent screen |
| Padding | 0px (items have internal padding) |

### Result Item

| Element | Specification |
|---------|---------------|
| **Total Height** | 72px |
| **Horizontal Padding** | 16px |
| **Vertical Padding** | 12px (within 72px height) |
| **Poster Size** | 48px × 72px |
| **Poster Corner Radius** | 8px |
| **Gap (Poster → Text)** | 12px |

### Typography

| Element | Font | Size | Weight | Color |
|---------|------|------|--------|-------|
| **Title** | Inter | 15px | SemiBold (600) | `on-surface` (#FFFFFF) |
| **Metadata** | Inter | 13px | Regular (400) | `on-surface-variant` (#ADAAAA) |

### Empty State

| Element | Specification |
|---------|---------------|
| **Icon** | `Icons.search_rounded` |
| **Icon Size** | 48px |
| **Icon Color** | `on-surface-variant` @ 30% opacity |
| **Message Font** | Inter Regular, 14px |
| **Message Color** | `on-surface-variant` (#ADAAAA) |
| **Vertical Spacing** | 16px between elements |
| **Alignment** | Center |

---

## Data Models

### SearchResult Model

```dart
import 'package:freezed_annotation/freezed_annotation.dart';

part 'search_result.freezed.dart';
part 'search_result.g.dart';

/// A single search result item from either TMDB or local library.
@freezed
class SearchResult with _$SearchResult {
  const factory SearchResult({
    /// Unique identifier (TMDB ID or local ID)
    required String id,
    
    /// Title of the movie/show
    required String title,
    
    /// Poster image URL (nullable for cached titles without poster)
    String? posterUrl,
    
    /// Release year
    int? year,
    
    /// Type: "movie", "tv", or "anime"
    required String type,
    
    /// Additional metadata (genre, rating, etc.)
    Map<String, dynamic>? metadata,
  }) = _SearchResult;

  factory SearchResult.fromJson(Map<String, dynamic> json) =>
      _$SearchResultFromJson(json);
}

/// Search results state wrapper.
@freezed
class SearchResultsState with _$SearchResultsState {
  const factory SearchResultsState({
    @Default([]) List<SearchResult> results,
    @Default(false) bool isLoading,
    @Default('') String query,
    String? error,
  }) = _SearchResultsState;
}
```

---

## Complete Flutter Implementation

### 1. SearchResultsOverlay — Main Container

```dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:cached_network_image/cached_network_image.dart';
import '../../../app/theme/colors.dart';
import '../../../app/theme/typography.dart';
import '../presentation/search_providers.dart';
import '../data/models/search_result.dart';
import '../../title_detail/presentation/title_detail_sheet.dart';

/// Overlay that displays search results, replacing normal screen content.
///
/// Features:
/// - Animated state transitions (loading → results → empty)
/// - Tap navigation to Title Detail Sheet
/// - Scope-aware data source (Discover vs Library)
class SearchResultsOverlay extends ConsumerWidget {
  const SearchResultsOverlay({
    super.key,
    required this.searchScope,
  });

  /// Search scope: 'discover' or 'library'
  final String searchScope;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final searchState = ref.watch(searchStateProvider(searchScope));

    return AnimatedSwitcher(
      duration: const Duration(milliseconds: 200),
      child: _buildContent(context, searchState),
    );
  }

  Widget _buildContent(BuildContext context, SearchResultsState state) {
    if (state.isLoading) {
      return const SearchResultShimmer(key: ValueKey('loading'));
    }

    if (state.results.isEmpty && state.query.isNotEmpty) {
      return EmptyResults(
        key: const ValueKey('empty'),
        query: state.query,
      );
    }

    return ListView.separated(
      key: const ValueKey('results'),
      padding: EdgeInsets.zero,
      itemCount: state.results.length,
      separatorBuilder: (context, index) => const SizedBox(height: 4),
      itemBuilder: (context, index) {
        final result = state.results[index];
        return SearchResultItem(
          result: result,
          onTap: () => _handleResultTap(context, result),
        );
      },
    );
  }

  void _handleResultTap(BuildContext context, SearchResult result) {
    // Open Title Detail Sheet
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (context) => TitleDetailSheet(titleId: result.id),
    );
  }
}
```

### 2. SearchResultItem — Individual Result Row

```dart
/// A single search result item with poster and metadata.
class SearchResultItem extends StatelessWidget {
  const SearchResultItem({
    super.key,
    required this.result,
    required this.onTap,
  });

  final SearchResult result;
  final VoidCallback onTap;

  /// Fixed item height per spec
  static const double itemHeight = 72.0;

  /// Poster dimensions
  static const double posterWidth = 48.0;
  static const double posterHeight = 72.0;
  static const double posterRadius = 8.0;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      child: SizedBox(
        height: itemHeight,
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: 16,
            vertical: 12,
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.center,
            children: [
              // Poster
              _buildPoster(),
              const SizedBox(width: 12),
              // Title + Metadata
              Expanded(
                child: _buildTextContent(),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildPoster() {
    return ClipRRect(
      borderRadius: BorderRadius.circular(posterRadius),
      child: SizedBox(
        width: posterWidth,
        height: posterHeight,
        child: result.posterUrl != null
            ? CachedNetworkImage(
                imageUrl: result.posterUrl!,
                fit: BoxFit.cover,
                placeholder: (context, url) => _buildPosterPlaceholder(),
                errorWidget: (context, url, error) =>
                    _buildPosterPlaceholder(),
              )
            : _buildPosterPlaceholder(),
      ),
    );
  }

  Widget _buildPosterPlaceholder() {
    return Container(
      color: MiloColors.surfaceContainerHighest,
      child: Center(
        child: Icon(
          Icons.movie_outlined,
          size: 24,
          color: MiloColors.onSurfaceVariant.withOpacity(0.5),
        ),
      ),
    );
  }

  Widget _buildTextContent() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        // Title
        Text(
          result.title,
          style: const TextStyle(
            fontFamily: 'Inter',
            fontSize: 15,
            fontWeight: FontWeight.w600, // SemiBold
            color: MiloColors.onSurface,
            height: 1.3,
          ),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
        const SizedBox(height: 4),
        // Metadata
        Text(
          _buildMetadataString(),
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 13,
            fontWeight: FontWeight.w400, // Regular
            color: MiloColors.onSurfaceVariant,
            height: 1.2,
          ),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
      ],
    );
  }

  String _buildMetadataString() {
    final parts = <String>[];
    
    if (result.year != null) {
      parts.add(result.year.toString());
    }
    
    // Capitalize type
    final typeDisplay = result.type == 'tv' 
        ? 'TV Series' 
        : result.type[0].toUpperCase() + result.type.substring(1);
    parts.add(typeDisplay);
    
    return parts.join(' • ');
  }
}
```

### 3. EmptyResults — Empty State Display

```dart
/// Empty state shown when search returns no results.
///
/// Specification:
/// - Icon: search icon, 48px, on-surface-variant @ 30%
/// - Message: "No results for '[query]'"
/// - Suggestion: "Try a different search or ask Milo"
class EmptyResults extends StatelessWidget {
  const EmptyResults({
    super.key,
    required this.query,
  });

  final String query;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 32),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            // Search icon
            Icon(
              Icons.search_rounded,
              size: 48,
              color: MiloColors.onSurfaceVariant.withOpacity(0.3),
            ),
            const SizedBox(height: 16),
            // "No results" message
            Text(
              'No results for "$query"',
              style: const TextStyle(
                fontFamily: 'Inter',
                fontSize: 14,
                fontWeight: FontWeight.w400,
                color: MiloColors.onSurfaceVariant,
              ),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 8),
            // Suggestion
            Text(
              'Try a different search or ask Milo',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 14,
                fontWeight: FontWeight.w400,
                color: MiloColors.onSurfaceVariant.withOpacity(0.7),
              ),
              textAlign: TextAlign.center,
            ),
          ],
        ),
      ),
    );
  }
}
```

### 4. SearchResultShimmer — Loading Skeleton

```dart
import 'package:shimmer/shimmer.dart';

/// Loading skeleton for search results.
///
/// Shows 8 placeholder items with shimmer effect while search is in progress.
class SearchResultShimmer extends StatelessWidget {
  const SearchResultShimmer({super.key});

  @override
  Widget build(BuildContext context) {
    return ListView.separated(
      padding: EdgeInsets.zero,
      itemCount: 8,
      separatorBuilder: (context, index) => const SizedBox(height: 4),
      itemBuilder: (context, index) => const _ShimmerItem(),
    );
  }
}

class _ShimmerItem extends StatelessWidget {
  const _ShimmerItem();

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 72,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
        child: Row(
          children: [
            // Poster skeleton
            Shimmer.fromColors(
              baseColor: MiloColors.surfaceContainerHigh,
              highlightColor: MiloColors.surfaceContainerHighest,
              child: Container(
                width: 48,
                height: 72,
                decoration: BoxDecoration(
                  color: MiloColors.surfaceContainerHigh,
                  borderRadius: BorderRadius.circular(8),
                ),
              ),
            ),
            const SizedBox(width: 12),
            // Text skeleton
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Shimmer.fromColors(
                    baseColor: MiloColors.surfaceContainerHigh,
                    highlightColor: MiloColors.surfaceContainerHighest,
                    child: Container(
                      height: 16,
                      width: double.infinity,
                      decoration: BoxDecoration(
                        color: MiloColors.surfaceContainerHigh,
                        borderRadius: BorderRadius.circular(4),
                      ),
                    ),
                  ),
                  const SizedBox(height: 8),
                  Shimmer.fromColors(
                    baseColor: MiloColors.surfaceContainerHigh,
                    highlightColor: MiloColors.surfaceContainerHighest,
                    child: Container(
                      height: 14,
                      width: 120,
                      decoration: BoxDecoration(
                        color: MiloColors.surfaceContainerHigh,
                        borderRadius: BorderRadius.circular(4),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
```

---

## State Management

### Search State Provider

```dart
import 'package:riverpod_annotation/riverpod_annotation.dart';
import '../data/models/search_result.dart';
import '../data/search_repository.dart';

part 'search_providers.g.dart';

/// Manages search state for a specific scope (discover or library).
///
/// Features:
/// - Debounced search (300ms delay)
/// - Scope-aware data sources
/// - Error handling
/// - Loading states
@riverpod
class SearchState extends _$SearchState {
  /// Debounce timer for search queries
  Timer? _debounceTimer;
  
  /// Debounce delay in milliseconds
  static const int debounceDelay = 300;

  @override
  SearchResultsState build(String scope) {
    // Cleanup timer when provider is disposed
    ref.onDispose(() {
      _debounceTimer?.cancel();
    });

    return const SearchResultsState();
  }

  /// Update search query with debouncing.
  void updateQuery(String query) {
    // Cancel existing timer
    _debounceTimer?.cancel();

    // Update query immediately (for UI feedback)
    state = state.copyWith(query: query);

    // Empty query clears results
    if (query.trim().isEmpty) {
      state = const SearchResultsState();
      return;
    }

    // Start debounce timer
    _debounceTimer = Timer(
      const Duration(milliseconds: debounceDelay),
      () => _performSearch(query.trim()),
    );
  }

  /// Perform the actual search operation.
  Future<void> _performSearch(String query) async {
    state = state.copyWith(isLoading: true, error: null);

    try {
      final repository = ref.read(searchRepositoryProvider);
      final results = await repository.search(query, scope: scope);
      
      state = state.copyWith(
        results: results,
        isLoading: false,
      );
    } catch (e) {
      state = state.copyWith(
        isLoading: false,
        error: e.toString(),
      );
    }
  }

  /// Clear all search state.
  void clear() {
    _debounceTimer?.cancel();
    state = const SearchResultsState();
  }
}
```

### Search Repository

```dart
import 'package:riverpod_annotation/riverpod_annotation.dart';
import '../../../core/network/api_client.dart';
import '../../../core/database/app_database.dart';
import 'models/search_result.dart';

part 'search_repository.g.dart';

/// Repository for search operations across different scopes.
@riverpod
SearchRepository searchRepository(SearchRepositoryRef ref) {
  final apiClient = ref.watch(apiClientProvider);
  final database = ref.watch(appDatabaseProvider);
  return SearchRepository(apiClient, database);
}

class SearchRepository {
  SearchRepository(this._apiClient, this._database);

  final ApiClient _apiClient;
  final AppDatabase _database;

  /// Search for titles based on scope.
  ///
  /// - Discover: Search TMDB catalog
  /// - Library: Filter local tracked titles
  Future<List<SearchResult>> search(
    String query, {
    required String scope,
    int page = 1,
    int pageSize = 20,
  }) async {
    if (scope == 'discover') {
      return _searchDiscover(query, page, pageSize);
    } else if (scope == 'library') {
      return _searchLibrary(query);
    } else {
      throw ArgumentError('Invalid search scope: $scope');
    }
  }

  /// Search all titles in TMDB catalog.
  Future<List<SearchResult>> _searchDiscover(
    String query,
    int page,
    int pageSize,
  ) async {
    final response = await _apiClient.get(
      '/search/multi',
      queryParameters: {
        'query': query,
        'page': page,
        'include_adult': false,
      },
    );

    final results = (response.data['results'] as List)
        .where((item) => item['media_type'] == 'movie' || 
                        item['media_type'] == 'tv')
        .map((json) => SearchResult.fromTMDB(json))
        .toList();

    return results;
  }

  /// Search user's tracked titles in local database.
  Future<List<SearchResult>> _searchLibrary(String query) async {
    final results = await _database.searchTrackedTitles(query);
    return results.map((row) => SearchResult.fromDatabase(row)).toList();
  }
}

/// Extension to create SearchResult from TMDB API response.
extension SearchResultFromTMDB on SearchResult {
  static SearchResult fromTMDB(Map<String, dynamic> json) {
    final mediaType = json['media_type'] as String;
    final title = mediaType == 'movie' 
        ? json['title'] as String?
        : json['name'] as String?;
    final releaseDate = mediaType == 'movie'
        ? json['release_date'] as String?
        : json['first_air_date'] as String?;
    
    int? year;
    if (releaseDate != null && releaseDate.isNotEmpty) {
      year = int.tryParse(releaseDate.substring(0, 4));
    }

    return SearchResult(
      id: json['id'].toString(),
      title: title ?? 'Unknown',
      posterUrl: json['poster_path'] != null
          ? 'https://image.tmdb.org/t/p/w185${json['poster_path']}'
          : null,
      year: year,
      type: mediaType,
      metadata: json,
    );
  }
}

/// Extension to create SearchResult from local database.
extension SearchResultFromDatabase on SearchResult {
  static SearchResult fromDatabase(TrackedTitle row) {
    return SearchResult(
      id: row.tmdbId,
      title: row.title,
      posterUrl: row.posterUrl,
      year: row.releaseYear,
      type: row.mediaType,
    );
  }
}
```

---

## Scoping Logic

The search functionality adapts its data source based on the current screen:

### Discover Scope

| Property | Value |
|----------|-------|
| **Data Source** | TMDB API (`/search/multi`) |
| **Coverage** | All movies and TV shows in TMDB catalog |
| **Filters** | `media_type` in ['movie', 'tv'] |
| **Pagination** | Yes (20 results per page) |
| **Caching** | No (always fresh results) |

**Implementation:**

```dart
// In DiscoverScreen
SearchResultsOverlay(searchScope: 'discover')
```

### Library Scope

| Property | Value |
|----------|-------|
| **Data Source** | Local SQLite database |
| **Coverage** | Only user's tracked titles |
| **Filters** | Full-text search on title, year, genre |
| **Pagination** | No (typically small dataset) |
| **Caching** | Yes (local data) |

**Implementation:**

```dart
// In LibraryScreen
SearchResultsOverlay(searchScope: 'library')
```

### Database Query (Library Scope)

```dart
// In app_database.dart
@DriftAccessor(tables: [TrackedTitles])
class SearchDao extends DatabaseAccessor<AppDatabase> with _$SearchDaoMixin {
  SearchDao(AppDatabase db) : super(db);

  /// Full-text search on tracked titles.
  Future<List<TrackedTitle>> searchTrackedTitles(String query) {
    final pattern = '%${query.toLowerCase()}%';
    
    return (select(trackedTitles)
          ..where((t) => 
              t.title.lower().like(pattern) |
              t.originalTitle.lower().like(pattern)))
        .get();
  }
}
```

---

## Navigation

### Opening Title Detail Sheet

When a user taps a search result, the Title Detail Sheet opens:

```dart
void _handleResultTap(BuildContext context, SearchResult result) {
  showModalBottomSheet(
    context: context,
    isScrollControlled: true,
    backgroundColor: Colors.transparent,
    useRootNavigator: true, // Ensures proper layering
    builder: (context) => TitleDetailSheet(
      titleId: result.id,
      titleType: result.type,
    ),
  );
}
```

### Preserving Search State

The search results remain visible after opening and closing the sheet:

```dart
// Search state persists because:
// 1. SearchResultsOverlay stays mounted in the tree
// 2. Bottom sheet is a modal overlay, not a navigation push
// 3. SearchState provider is scoped to the screen, not the sheet

// When sheet is dismissed, search results are still visible
// User can tap another result or clear search
```

### Clearing Search

```dart
// In parent screen with search bar
void _handleClearSearch() {
  // Clear text field
  _searchController.clear();
  
  // Reset search state
  ref.read(searchStateProvider('discover').notifier).clear();
  
  // Return to normal screen content
}
```

---

## Performance Optimizations

### 1. Debounced Search

Prevents excessive API calls while user is typing:

```dart
/// Debounce delay: 300ms
static const int debounceDelay = 300;

Timer? _debounceTimer;

void updateQuery(String query) {
  _debounceTimer?.cancel();
  state = state.copyWith(query: query);
  
  if (query.trim().isEmpty) {
    state = const SearchResultsState();
    return;
  }
  
  _debounceTimer = Timer(
    const Duration(milliseconds: debounceDelay),
    () => _performSearch(query.trim()),
  );
}
```

**Benefits:**
- Reduces API calls from ~10/second to ~3/second during typing
- Saves network bandwidth and API quota
- Improves perceived performance (less flickering)

### 2. Image Caching

Posters are cached aggressively to avoid repeated downloads:

```dart
CachedNetworkImage(
  imageUrl: result.posterUrl!,
  fit: BoxFit.cover,
  // Memory cache: 100 images
  memCacheWidth: 96, // 2x poster width for retina
  memCacheHeight: 144, // 2x poster height
  // Disk cache: indefinite
  cacheManager: DefaultCacheManager(),
  placeholder: (context, url) => _buildPosterPlaceholder(),
  errorWidget: (context, url, error) => _buildPosterPlaceholder(),
)
```

**Cache Strategy:**

| Type | Size | Duration | Purpose |
|------|------|----------|---------|
| Memory | 100 images | App lifetime | Fast access for visible items |
| Disk | Unlimited | 7 days | Persistent cache across sessions |
| Network | — | — | Fallback when cache misses |

### 3. Pagination (Discover Only)

For large result sets, implement infinite scroll:

```dart
/// Extended SearchResultsState with pagination
@freezed
class SearchResultsState with _$SearchResultsState {
  const factory SearchResultsState({
    @Default([]) List<SearchResult> results,
    @Default(false) bool isLoading,
    @Default(false) bool isLoadingMore,
    @Default('') String query,
    @Default(1) int currentPage,
    @Default(false) bool hasMorePages,
    String? error,
  }) = _SearchResultsState;
}

/// Load more results when scrolled to bottom
void loadMore() async {
  if (state.isLoadingMore || !state.hasMorePages) return;
  
  state = state.copyWith(isLoadingMore: true);
  
  try {
    final repository = ref.read(searchRepositoryProvider);
    final newResults = await repository.search(
      state.query,
      scope: scope,
      page: state.currentPage + 1,
    );
    
    state = state.copyWith(
      results: [...state.results, ...newResults],
      currentPage: state.currentPage + 1,
      hasMorePages: newResults.length >= 20,
      isLoadingMore: false,
    );
  } catch (e) {
    state = state.copyWith(isLoadingMore: false, error: e.toString());
  }
}
```

### 4. ListView Optimization

```dart
ListView.separated(
  key: const ValueKey('results'),
  padding: EdgeInsets.zero,
  itemCount: state.results.length,
  separatorBuilder: (context, index) => const SizedBox(height: 4),
  // Performance optimizations
  cacheExtent: 500, // Pre-render 500px above/below viewport
  itemBuilder: (context, index) {
    // Load more when approaching end
    if (index == state.results.length - 3) {
      Future.microtask(() => 
        ref.read(searchStateProvider(searchScope).notifier).loadMore()
      );
    }
    
    return SearchResultItem(
      result: state.results[index],
      onTap: () => _handleResultTap(context, state.results[index]),
    );
  },
)
```

---

## Accessibility

### Semantic Labels

```dart
Semantics(
  label: '${result.title}, ${_buildMetadataString()}',
  button: true,
  onTap: onTap,
  child: InkWell(
    onTap: onTap,
    // ...
  ),
)
```

### Empty State Accessibility

```dart
Semantics(
  label: 'No results found for $query. Try a different search or ask Milo for help.',
  child: EmptyResults(query: query),
)
```

### Focus Management

```dart
// When search is activated
FocusScope.of(context).requestFocus(_searchFocusNode);

// When result is tapped
FocusScope.of(context).unfocus(); // Dismiss keyboard
```

---

## Error Handling

### Network Errors

```dart
Future<void> _performSearch(String query) async {
  state = state.copyWith(isLoading: true, error: null);

  try {
    final repository = ref.read(searchRepositoryProvider);
    final results = await repository.search(query, scope: scope);
    
    state = state.copyWith(
      results: results,
      isLoading: false,
    );
  } on DioException catch (e) {
    // Network errors
    state = state.copyWith(
      isLoading: false,
      error: _formatNetworkError(e),
    );
  } catch (e) {
    // Other errors
    state = state.copyWith(
      isLoading: false,
      error: 'Something went wrong. Please try again.',
    );
  }
}

String _formatNetworkError(DioException e) {
  if (e.type == DioExceptionType.connectionTimeout ||
      e.type == DioExceptionType.receiveTimeout) {
    return 'Search timed out. Please check your connection.';
  }
  
  if (e.type == DioExceptionType.connectionError) {
    return 'No internet connection. Try again later.';
  }
  
  if (e.response?.statusCode == 429) {
    return 'Too many requests. Please wait a moment.';
  }
  
  return 'Search failed. Please try again.';
}
```

### Error Display

```dart
/// Show error as snackbar (non-blocking)
if (state.error != null) {
  WidgetsBinding.instance.addPostFrameCallback((_) {
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(state.error!),
        backgroundColor: MiloColors.error,
        behavior: SnackBarBehavior.floating,
        margin: const EdgeInsets.all(16),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(8),
        ),
      ),
    );
  });
}
```

---

## Testing Considerations

### Widget Tests

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';

class MockSearchRepository extends Mock implements SearchRepository {}

void main() {
  group('SearchResultsOverlay', () {
    testWidgets('shows loading shimmer when isLoading is true', 
        (tester) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            searchStateProvider('discover').overrideWith(
              (ref) => SearchState()..state = const SearchResultsState(
                isLoading: true,
              ),
            ),
          ],
          child: const MaterialApp(
            home: Scaffold(
              body: SearchResultsOverlay(searchScope: 'discover'),
            ),
          ),
        ),
      );

      expect(find.byType(SearchResultShimmer), findsOneWidget);
    });

    testWidgets('shows empty state when results are empty', (tester) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            searchStateProvider('discover').overrideWith(
              (ref) => SearchState()..state = const SearchResultsState(
                query: 'nonexistent movie',
                results: [],
              ),
            ),
          ],
          child: const MaterialApp(
            home: Scaffold(
              body: SearchResultsOverlay(searchScope: 'discover'),
            ),
          ),
        ),
      );

      expect(find.byType(EmptyResults), findsOneWidget);
      expect(find.text('No results for "nonexistent movie"'), findsOneWidget);
    });

    testWidgets('shows results list when results are available', 
        (tester) async {
      final mockResults = [
        const SearchResult(
          id: '1',
          title: 'Blade Runner 2049',
          year: 2017,
          type: 'movie',
        ),
        const SearchResult(
          id: '2',
          title: 'The Matrix',
          year: 1999,
          type: 'movie',
        ),
      ];

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            searchStateProvider('discover').overrideWith(
              (ref) => SearchState()..state = SearchResultsState(
                query: 'matrix',
                results: mockResults,
              ),
            ),
          ],
          child: const MaterialApp(
            home: Scaffold(
              body: SearchResultsOverlay(searchScope: 'discover'),
            ),
          ),
        ),
      );

      expect(find.byType(SearchResultItem), findsNWidgets(2));
      expect(find.text('Blade Runner 2049'), findsOneWidget);
      expect(find.text('The Matrix'), findsOneWidget);
    });

    testWidgets('tapping result opens TitleDetailSheet', (tester) async {
      final mockResult = const SearchResult(
        id: '1',
        title: 'Blade Runner 2049',
        year: 2017,
        type: 'movie',
      );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            searchStateProvider('discover').overrideWith(
              (ref) => SearchState()..state = SearchResultsState(
                query: 'blade',
                results: [mockResult],
              ),
            ),
          ],
          child: const MaterialApp(
            home: Scaffold(
              body: SearchResultsOverlay(searchScope: 'discover'),
            ),
          ),
        ),
      );

      await tester.tap(find.text('Blade Runner 2049'));
      await tester.pumpAndSettle();

      expect(find.byType(TitleDetailSheet), findsOneWidget);
    });
  });

  group('SearchState', () {
    late MockSearchRepository mockRepository;

    setUp(() {
      mockRepository = MockSearchRepository();
    });

    test('debounces search queries', () async {
      final container = ProviderContainer(
        overrides: [
          searchRepositoryProvider.overrideWithValue(mockRepository),
        ],
      );

      final notifier = container.read(
        searchStateProvider('discover').notifier,
      );

      // Rapid updates (simulating typing)
      notifier.updateQuery('b');
      notifier.updateQuery('bl');
      notifier.updateQuery('bla');
      notifier.updateQuery('blad');
      notifier.updateQuery('blade');

      // Wait for debounce
      await Future.delayed(const Duration(milliseconds: 350));

      // Should only search once with final query
      verify(() => mockRepository.search('blade', scope: 'discover'))
          .called(1);
    });

    test('clears results when query is empty', () async {
      final container = ProviderContainer();

      final notifier = container.read(
        searchStateProvider('discover').notifier,
      );

      notifier.updateQuery('blade');
      await Future.delayed(const Duration(milliseconds: 350));

      notifier.updateQuery('');

      final state = container.read(searchStateProvider('discover'));
      expect(state.results, isEmpty);
      expect(state.query, isEmpty);
    });
  });
}
```

---

## File Structure

```
lib/features/search/
├── data/
│   ├── models/
│   │   ├── search_result.dart
│   │   ├── search_result.freezed.dart
│   │   └── search_result.g.dart
│   ├── search_repository.dart
│   └── search_repository.g.dart
│
├── presentation/
│   ├── search_providers.dart
│   └── search_providers.g.dart
│
└── widgets/
    ├── search_results_overlay.dart      # Main container
    ├── search_result_item.dart          # Individual result
    ├── empty_results.dart               # Empty state
    └── search_result_shimmer.dart       # Loading skeleton
```

---

## Usage Example

### In DiscoverScreen

```dart
class DiscoverScreen extends ConsumerStatefulWidget {
  const DiscoverScreen({super.key});

  @override
  ConsumerState<DiscoverScreen> createState() => _DiscoverScreenState();
}

class _DiscoverScreenState extends ConsumerState<DiscoverScreen> {
  final _searchController = TextEditingController();
  bool _isSearchActive = false;

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: Column(
        children: [
          // Search bar
          Padding(
            padding: const EdgeInsets.all(16),
            child: TextField(
              controller: _searchController,
              decoration: InputDecoration(
                hintText: 'Search movies and shows...',
                prefixIcon: const Icon(Icons.search),
                suffixIcon: _isSearchActive
                    ? IconButton(
                        icon: const Icon(Icons.close),
                        onPressed: _clearSearch,
                      )
                    : null,
              ),
              onChanged: (query) {
                setState(() {
                  _isSearchActive = query.isNotEmpty;
                });
                ref.read(searchStateProvider('discover').notifier)
                    .updateQuery(query);
              },
            ),
          ),
          // Content area
          Expanded(
            child: _isSearchActive
                ? const SearchResultsOverlay(searchScope: 'discover')
                : _buildNormalContent(),
          ),
        ],
      ),
    );
  }

  Widget _buildNormalContent() {
    // Regular discover content (carousels, etc.)
    return const Center(child: Text('Discover content'));
  }

  void _clearSearch() {
    _searchController.clear();
    setState(() {
      _isSearchActive = false;
    });
    ref.read(searchStateProvider('discover').notifier).clear();
  }
}
```

### In LibraryScreen

```dart
class LibraryScreen extends ConsumerStatefulWidget {
  const LibraryScreen({super.key});

  @override
  ConsumerState<LibraryScreen> createState() => _LibraryScreenState();
}

class _LibraryScreenState extends ConsumerState<LibraryScreen> {
  final _searchController = TextEditingController();
  bool _isSearchActive = false;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: Column(
        children: [
          // Search bar
          Padding(
            padding: const EdgeInsets.all(16),
            child: TextField(
              controller: _searchController,
              decoration: const InputDecoration(
                hintText: 'Search your library...',
                prefixIcon: Icon(Icons.search),
              ),
              onChanged: (query) {
                setState(() {
                  _isSearchActive = query.isNotEmpty;
                });
                ref.read(searchStateProvider('library').notifier)
                    .updateQuery(query);
              },
            ),
          ),
          // Content area
          Expanded(
            child: _isSearchActive
                ? const SearchResultsOverlay(searchScope: 'library')
                : _buildLibraryContent(),
          ),
        ],
      ),
    );
  }

  Widget _buildLibraryContent() {
    // Regular library content (grid, filters, etc.)
    return const Center(child: Text('Library content'));
  }
}
```

---

## Design Checklist

- [x] **No-Line Rule:** No dividers between items, only 4px spacing
- [x] **Surface Hierarchy:** Proper background color (same as parent)
- [x] **Typography:** Inter SemiBold 15px for titles, Regular 13px for metadata
- [x] **Glassmorphism:** Not applicable (not a floating element)
- [x] **Color Tokens:** Uses `on-surface`, `on-surface-variant` correctly
- [x] **Corner Radius:** 8px on posters per image treatment rule
- [x] **Vertical Spacing:** 16px between empty state elements
- [x] **Icon Sizing:** 48px for empty state icon
- [x] **Opacity Rules:** 30% for empty state icon, standard colors for text
- [x] **Accessibility:** Semantic labels, focus management, error messages

---

## Performance Checklist

- [x] **Debouncing:** 300ms delay on search input
- [x] **Image Caching:** `CachedNetworkImage` with memory and disk cache
- [x] **Pagination:** Infinite scroll for discover results
- [x] **ListView Optimization:** `cacheExtent` and lazy loading
- [x] **State Cleanup:** Timer disposal on provider dispose
- [x] **Network Efficiency:** Minimal API calls, proper error handling
- [x] **Shimmer Performance:** Optimized loading skeleton

---

## Future Enhancements

### 1. Search Filters

Add filter chips for:
- Media type (Movies, TV Shows, Anime)
- Release year ranges
- Genres
- Rating thresholds

### 2. Search History

```dart
/// Store recent searches in local database
Future<void> saveSearchHistory(String query) async {
  await _database.into(_database.searchHistory).insert(
    SearchHistoryCompanion.insert(
      query: query,
      timestamp: DateTime.now(),
    ),
  );
}

/// Show recent searches when search bar is focused but empty
Widget _buildSearchSuggestions() {
  final history = ref.watch(searchHistoryProvider);
  
  return ListView.builder(
    itemCount: history.length,
    itemBuilder: (context, index) {
      return ListTile(
        leading: const Icon(Icons.history),
        title: Text(history[index].query),
        onTap: () {
          _searchController.text = history[index].query;
          _performSearch(history[index].query);
        },
      );
    },
  );
}
```

### 3. Voice Search

```dart
import 'package:speech_to_text/speech_to_text.dart';

/// Add microphone button to search bar
IconButton(
  icon: const Icon(Icons.mic),
  onPressed: _startVoiceSearch,
)

Future<void> _startVoiceSearch() async {
  final speech = SpeechToText();
  final available = await speech.initialize();
  
  if (available) {
    await speech.listen(
      onResult: (result) {
        _searchController.text = result.recognizedWords;
        _performSearch(result.recognizedWords);
      },
    );
  }
}
```

### 4. Search Analytics

Track search metrics:
- Popular queries
- Query → result tap conversion rate
- Average time to tap a result
- Empty search rate

```dart
/// Log search event
void _logSearchEvent(String query, int resultCount) {
  analytics.logEvent(
    name: 'search_performed',
    parameters: {
      'query': query,
      'result_count': resultCount,
      'scope': searchScope,
    },
  );
}

/// Log result tap event
void _logResultTap(SearchResult result, int position) {
  analytics.logEvent(
    name: 'search_result_tap',
    parameters: {
      'title_id': result.id,
      'position': position,
      'query': state.query,
    },
  );
}
```

---

## Common Issues & Solutions

### Issue: Search feels sluggish

**Solution:** Reduce debounce delay or show instant local filtering before API call.

```dart
// Show local results immediately
void updateQuery(String query) {
  // Instant local filtering
  final localResults = _filterCachedResults(query);
  state = state.copyWith(
    query: query,
    results: localResults,
  );
  
  // Then debounce API call
  _debounceTimer?.cancel();
  _debounceTimer = Timer(
    const Duration(milliseconds: 300),
    () => _performSearch(query),
  );
}
```

### Issue: Keyboard covers results on smaller devices

**Solution:** Adjust ListView padding to account for keyboard.

```dart
ListView.separated(
  padding: EdgeInsets.only(
    bottom: MediaQuery.of(context).viewInsets.bottom + 16,
  ),
  // ...
)
```

### Issue: Images load slowly on poor connections

**Solution:** Progressive image loading with lower quality placeholders.

```dart
CachedNetworkImage(
  imageUrl: result.posterUrl!,
  fit: BoxFit.cover,
  progressIndicatorBuilder: (context, url, progress) {
    return Container(
      color: MiloColors.surfaceContainerHighest,
      child: Center(
        child: CircularProgressIndicator(
          value: progress.progress,
          strokeWidth: 2,
        ),
      ),
    );
  },
)
```

---

## Conclusion

The Search Results implementation provides a fast, scope-aware search experience that seamlessly integrates with both Discover and Library screens. By following the "No-Line" rule, using proper typography, and implementing performance optimizations like debouncing and caching, the component delivers a smooth, responsive user experience that aligns with Milo's "Digital Auteur" design philosophy.
