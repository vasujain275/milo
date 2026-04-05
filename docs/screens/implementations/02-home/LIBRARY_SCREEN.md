# Library Screen Implementation

**Component:** `LibraryScreen`  
**Location:** `lib/features/library/presentation/library_screen.dart`

---

## Design Specification Reference

See [SCREENS.md Section 6: Library Tab](../../SCREENS.md#6-library-tab)

---

## Overview

The Library screen displays the user's personal watch history and tracked titles. Users can filter their library by watch status (Watching, Completed, Plan to Watch, etc.) and content type (All, Anime, Western). The screen features a search bar for quick title lookup and a responsive 3-column grid layout that showcases posters with status badges and progress indicators.

### Key Features

- **Watch History:** User's tracked titles from all connected providers
- **Status Filtering:** Filter by watch status (All, Watching, Completed, Plan to Watch, On Hold, Dropped)
- **Content Type Toggle:** Filter between anime and western content
- **Search:** Find titles by name
- **Status Badges:** Visual indicators showing watch status with color-coded labels
- **Progress Tracking:** Progress bars for "Watching" titles
- **Ratings Display:** User's personal ratings when available

---

## Visual Specification

```
┌─────────────────────────────────────────────────────────────┐
│ ┏━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┓ │
│ ┃                         Milo                           ┃ │ ← Top bar
│ ┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛ │
│                                                             │
│ ┌───────────────────────────────────────────────────────┐   │
│ │  🔍 Search titles...                                  │   │ ← Search bar
│ └───────────────────────────────────────────────────────┘   │
│                                                             │
│ [ All ] [ Watching ] [ Completed ] [ Plan ] [ Hold ] [ Drop] │ ← Status filters
│   ↑                                                         │
│ primary@20% bg                                              │
│                                                             │
│          [ All ]   [ Anime ]   [ Western ]                  │ ← Content type
│            ↑                                                │
│      primary@20% bg                                         │
│                                                             │
│ ┌─────────┐  ┌─────────┐  ┌─────────┐                      │
│ │┌───────┐│  │┌───────┐│  │┌───────┐│                      │
│ ││ NOW   ││  ││ DONE  ││  ││ PLAN  ││ ← Status badges      │
│ ││       ││  ││       ││  ││       ││                      │
│ ││ Poster││  ││ Poster││  ││ Poster││                      │
│ ││       ││  ││       ││  ││       ││                      │
│ ││       ││  ││       ││  ││       ││                      │
│ │└───────┘│  │└───────┘│  │└───────┘│                      │
│ │▓▓▓▓────│   │         │  │         │ ← Progress (NOW only)│
│ │ Title   │  │ Title   │  │ Title   │                      │
│ │ ★ 8.5  │  │ ★ 9.0  │  │         │ ← User rating         │
│ └─────────┘  └─────────┘  └─────────┘                      │
│                                                             │
│ ┌─────────┐  ┌─────────┐  ┌─────────┐                      │
│ │   ...   │  │   ...   │  │   ...   │                      │
│ └─────────┘  └─────────┘  └─────────┘                      │
│                                                             │
│ ┏━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┓ │
│ ┃   ◇         ●          ◇          ◇                   ┃ │ ← Bottom nav
│ ┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛ │
└─────────────────────────────────────────────────────────────┘
```

---

## Component Structure

```
LibraryScreen (ConsumerStatefulWidget)
└── Scaffold
    ├── backgroundColor: MiloColors.surface
    └── body: SafeArea
        └── Column
            ├── SearchBar (48px height)
            ├── SizedBox(height: 12)
            ├── StatusFilterTabs (48px height)
            ├── SizedBox(height: 12)
            ├── ContentTypeToggle (36px height)
            ├── SizedBox(height: 16)
            └── Expanded
                └── GridView.builder
                    ├── padding: EdgeInsets.symmetric(horizontal: 16)
                    ├── crossAxisCount: 3
                    ├── crossAxisSpacing: 12
                    ├── mainAxisSpacing: 16
                    └── children: LibraryTitleCard[]
```

---

## Data Models

### LibraryTitle

```dart
import 'package:freezed_annotation/freezed_annotation.dart';

part 'library_title.freezed.dart';
part 'library_title.g.dart';

/// A title in the user's library with tracking metadata.
@freezed
class LibraryTitle with _$LibraryTitle {
  const factory LibraryTitle({
    /// Unified title ID
    required String id,
    
    /// Display name
    required String title,
    
    /// Poster image URL
    required String posterUrl,
    
    /// Watch status
    required WatchStatus status,
    
    /// Episodes watched (null if not applicable)
    int? episodesWatched,
    
    /// Total episodes (null if unknown)
    int? episodesTotal,
    
    /// User's rating (1-10, null if not rated)
    double? rating,
    
    /// Content type
    required ContentType contentType,
    
    /// Last updated timestamp
    required DateTime updatedAt,
  }) = _LibraryTitle;

  factory LibraryTitle.fromJson(Map<String, dynamic> json) =>
      _$LibraryTitleFromJson(json);
}
```

### WatchStatus Enum

```dart
/// User's watch status for a title.
enum WatchStatus {
  watching,
  completed,
  planToWatch,
  onHold,
  dropped;

  /// Display label for UI
  String get label => switch (this) {
    WatchStatus.watching => 'Watching',
    WatchStatus.completed => 'Completed',
    WatchStatus.planToWatch => 'Plan to Watch',
    WatchStatus.onHold => 'On Hold',
    WatchStatus.dropped => 'Dropped',
  };

  /// Short badge text
  String get badge => switch (this) {
    WatchStatus.watching => 'NOW',
    WatchStatus.completed => 'DONE',
    WatchStatus.planToWatch => 'PLAN',
    WatchStatus.onHold => 'HOLD',
    WatchStatus.dropped => 'DROP',
  };

  /// Badge/progress color
  Color get color => switch (this) {
    WatchStatus.watching => const Color(0xFF4CAF50), // Green
    WatchStatus.completed => const Color(0xFF2196F3), // Blue
    WatchStatus.planToWatch => const Color(0xFF9E9E9E), // Grey
    WatchStatus.onHold => const Color(0xFFFF9800), // Orange
    WatchStatus.dropped => const Color(0xFFF44336), // Red
  };
}
```

### ContentType Enum

```dart
/// Content type filter.
enum ContentType {
  all,
  anime,
  western;

  /// Display label
  String get label => switch (this) {
    ContentType.all => 'All',
    ContentType.anime => 'Anime',
    ContentType.western => 'Western',
  };
}
```

---

## State Management

### LibraryState Provider

```dart
import 'package:riverpod_annotation/riverpod_annotation.dart';

part 'library_state.g.dart';

/// State for the library screen filters and search.
@riverpod
class LibraryController extends _$LibraryController {
  @override
  LibraryState build() {
    return const LibraryState(
      searchQuery: '',
      statusFilter: WatchStatus.watching,
      contentTypeFilter: ContentType.all,
    );
  }

  void setSearchQuery(String query) {
    state = state.copyWith(searchQuery: query);
  }

  void setStatusFilter(WatchStatus status) {
    state = state.copyWith(statusFilter: status);
  }

  void setContentTypeFilter(ContentType type) {
    state = state.copyWith(contentTypeFilter: type);
  }

  void clearFilters() {
    state = const LibraryState(
      searchQuery: '',
      statusFilter: WatchStatus.watching,
      contentTypeFilter: ContentType.all,
    );
  }
}

@freezed
class LibraryState with _$LibraryState {
  const factory LibraryState({
    required String searchQuery,
    required WatchStatus statusFilter,
    required ContentType contentTypeFilter,
  }) = _LibraryState;
}
```

### Library Titles Provider

```dart
/// Provider for user's library titles.
@riverpod
Future<List<LibraryTitle>> libraryTitles(LibraryTitlesRef ref) async {
  final db = ref.watch(appDatabaseProvider);
  final repository = ref.watch(libraryRepositoryProvider);

  // Try cache-first
  final cachedTitles = await db.watchHistoryDao.getAllLibraryTitles();
  
  if (cachedTitles.isNotEmpty) {
    // Return cache immediately, refresh in background
    ref.listenSelf((previous, next) {
      if (previous != null && next.hasValue) {
        _backgroundRefresh(repository, db);
      }
    });
    return cachedTitles;
  }

  // No cache, fetch from API
  final titles = await repository.getLibraryTitles();
  await db.watchHistoryDao.upsertMany(titles);
  return titles;
}

Future<void> _backgroundRefresh(
  LibraryRepository repository,
  AppDatabase db,
) async {
  try {
    final titles = await repository.getLibraryTitles();
    await db.watchHistoryDao.upsertMany(titles);
  } catch (_) {
    // Silently fail background refresh
  }
}
```

### Filtered Titles Provider

```dart
/// Provider for filtered library titles based on current filters.
@riverpod
Future<List<LibraryTitle>> filteredLibraryTitles(
  FilteredLibraryTitlesRef ref,
) async {
  final titles = await ref.watch(libraryTitlesProvider.future);
  final filters = ref.watch(libraryControllerProvider);

  return titles.where((title) {
    // Search filter
    if (filters.searchQuery.isNotEmpty) {
      final query = filters.searchQuery.toLowerCase();
      if (!title.title.toLowerCase().contains(query)) {
        return false;
      }
    }

    // Status filter
    if (title.status != filters.statusFilter) {
      return false;
    }

    // Content type filter
    if (filters.contentTypeFilter != ContentType.all) {
      if (title.contentType != filters.contentTypeFilter) {
        return false;
      }
    }

    return true;
  }).toList();
}
```

---

## Main Screen Implementation

### LibraryScreen Widget

```dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Library screen showing user's tracked titles.
/// 
/// Features:
/// - Search bar for title lookup
/// - Status filter tabs (Watching, Completed, etc.)
/// - Content type toggle (All, Anime, Western)
/// - 3-column grid of library cards
/// - Pull-to-refresh
class LibraryScreen extends ConsumerStatefulWidget {
  const LibraryScreen({super.key});

  @override
  ConsumerState<LibraryScreen> createState() => _LibraryScreenState();
}

class _LibraryScreenState extends ConsumerState<LibraryScreen> {
  final _searchController = TextEditingController();

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final filteredTitles = ref.watch(filteredLibraryTitlesProvider);

    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: SafeArea(
        child: Column(
          children: [
            // Search bar
            _buildSearchBar(),
            const SizedBox(height: 12),

            // Status filter tabs
            const StatusFilterTabs(),
            const SizedBox(height: 12),

            // Content type toggle
            const ContentTypeToggle(),
            const SizedBox(height: 16),

            // Title grid
            Expanded(
              child: filteredTitles.when(
                data: (titles) => _buildGrid(titles),
                loading: () => _buildLoadingState(),
                error: (error, stack) => _buildErrorState(error),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildSearchBar() {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: SizedBox(
        height: 48,
        child: TextField(
          controller: _searchController,
          onChanged: (query) {
            ref.read(libraryControllerProvider.notifier).setSearchQuery(query);
          },
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 15,
            color: MiloColors.onSurface,
          ),
          decoration: InputDecoration(
            hintText: 'Search titles...',
            hintStyle: TextStyle(
              color: MiloColors.onSurfaceVariant.withOpacity(0.6),
            ),
            prefixIcon: Icon(
              Icons.search,
              color: MiloColors.onSurfaceVariant,
              size: 20,
            ),
            suffixIcon: _searchController.text.isNotEmpty
                ? IconButton(
                    icon: Icon(
                      Icons.clear,
                      color: MiloColors.onSurfaceVariant,
                      size: 20,
                    ),
                    onPressed: () {
                      _searchController.clear();
                      ref
                          .read(libraryControllerProvider.notifier)
                          .setSearchQuery('');
                    },
                  )
                : null,
            filled: true,
            fillColor: MiloColors.surfaceContainerLow,
            border: OutlineInputBorder(
              borderRadius: BorderRadius.circular(24),
              borderSide: BorderSide.none,
            ),
            contentPadding: const EdgeInsets.symmetric(
              horizontal: 16,
              vertical: 12,
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildGrid(List<LibraryTitle> titles) {
    if (titles.isEmpty) {
      return _buildEmptyState();
    }

    return RefreshIndicator(
      onRefresh: () async {
        await ref.refresh(libraryTitlesProvider.future);
      },
      child: GridView.builder(
        padding: const EdgeInsets.symmetric(horizontal: 16),
        gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
          crossAxisCount: 3,
          crossAxisSpacing: 12,
          mainAxisSpacing: 16,
          childAspectRatio: 0.54, // 2:3 poster + 48px metadata
        ),
        itemCount: titles.length,
        itemBuilder: (context, index) {
          return LibraryTitleCard(title: titles[index]);
        },
      ),
    );
  }

  Widget _buildEmptyState() {
    final filters = ref.watch(libraryControllerProvider);
    final hasFilters = filters.searchQuery.isNotEmpty ||
        filters.statusFilter != WatchStatus.watching ||
        filters.contentTypeFilter != ContentType.all;

    return Center(
      child: Padding(
        padding: const EdgeInsets.all(32),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              hasFilters ? Icons.search_off : Icons.library_books_outlined,
              size: 64,
              color: MiloColors.onSurfaceVariant.withOpacity(0.4),
            ),
            const SizedBox(height: 16),
            Text(
              hasFilters
                  ? 'No titles match your filters.'
                  : 'Your library is empty.',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 16,
                fontWeight: FontWeight.w500,
                color: MiloColors.onSurface,
              ),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 8),
            Text(
              hasFilters
                  ? 'Try adjusting your search or filters.'
                  : 'Start tracking titles to see them here.',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 14,
                color: MiloColors.onSurfaceVariant,
              ),
              textAlign: TextAlign.center,
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildLoadingState() {
    return Center(
      child: CircularProgressIndicator(
        color: MiloColors.primary,
      ),
    );
  }

  Widget _buildErrorState(Object error) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(32),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.error_outline,
              size: 64,
              color: MiloColors.onSurfaceVariant.withOpacity(0.4),
            ),
            const SizedBox(height: 16),
            Text(
              'Failed to load library',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 16,
                fontWeight: FontWeight.w500,
                color: MiloColors.onSurface,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              error.toString(),
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 14,
                color: MiloColors.onSurfaceVariant,
              ),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 16),
            ElevatedButton(
              onPressed: () {
                ref.invalidate(libraryTitlesProvider);
              },
              child: const Text('Retry'),
            ),
          ],
        ),
      ),
    );
  }
}
```

---

## Status Filter Tabs Implementation

### StatusFilterTabs Widget

```dart
/// Horizontal scrolling status filter chips.
/// 
/// Design:
/// - Single selection (always one active)
/// - Inactive: surface-container-low bg, on-surface-variant text
/// - Active: primary @ 20% bg, primary text, primary @ 40% border
/// - 8px gap between chips
class StatusFilterTabs extends ConsumerWidget {
  const StatusFilterTabs({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final currentFilter = ref.watch(
      libraryControllerProvider.select((s) => s.statusFilter),
    );

    return SizedBox(
      height: 48,
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 16),
        itemCount: WatchStatus.values.length,
        separatorBuilder: (_, __) => const SizedBox(width: 8),
        itemBuilder: (context, index) {
          final status = WatchStatus.values[index];
          final isSelected = status == currentFilter;

          return _FilterChip(
            label: status.label,
            isSelected: isSelected,
            onTap: () {
              ref
                  .read(libraryControllerProvider.notifier)
                  .setStatusFilter(status);
            },
          );
        },
      ),
    );
  }
}

class _FilterChip extends StatelessWidget {
  const _FilterChip({
    required this.label,
    required this.isSelected,
    required this.onTap,
  });

  final String label;
  final bool isSelected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 200),
        curve: Curves.easeOut,
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
        decoration: BoxDecoration(
          color: isSelected
              ? MiloColors.primary.withOpacity(0.20)
              : MiloColors.surfaceContainerLow,
          border: isSelected
              ? Border.all(
                  color: MiloColors.primary.withOpacity(0.40),
                  width: 1,
                )
              : null,
          borderRadius: BorderRadius.circular(16),
        ),
        child: Center(
          child: Text(
            label,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 13,
              fontWeight: FontWeight.w500,
              color: isSelected
                  ? MiloColors.primary
                  : MiloColors.onSurfaceVariant,
            ),
          ),
        ),
      ),
    );
  }
}
```

**Filter Chip Specification:**

| State | Background | Text Color | Border |
|-------|------------|------------|--------|
| Inactive | `surfaceContainerLow` (#131313) | `onSurfaceVariant` (#ADAAAA) | None |
| Active | `primary` @ 20% (#84ADFF33) | `primary` (#84ADFF) | `primary` @ 40%, 1px |

| Property | Value |
|----------|-------|
| Height | 48px |
| Padding | 16px horizontal, 10px vertical |
| Corner Radius | 16px |
| Gap | 8px |
| Font | Inter Medium, 13px |
| Animation | 200ms ease-out |

---

## Content Type Toggle Implementation

### ContentTypeToggle Widget

```dart
/// Segmented control for content type filtering.
/// 
/// Design:
/// - Three options: All, Anime, Western
/// - Background: surface-container-low
/// - Active segment: primary @ 20% bg, primary text
/// - Centered, auto-width
class ContentTypeToggle extends ConsumerWidget {
  const ContentTypeToggle({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final currentType = ref.watch(
      libraryControllerProvider.select((s) => s.contentTypeFilter),
    );

    return Center(
      child: Container(
        height: 36,
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerLow,
          borderRadius: BorderRadius.circular(18),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: ContentType.values.map((type) {
            final isSelected = type == currentType;
            return _SegmentButton(
              label: type.label,
              isSelected: isSelected,
              onTap: () {
                ref
                    .read(libraryControllerProvider.notifier)
                    .setContentTypeFilter(type);
              },
            );
          }).toList(),
        ),
      ),
    );
  }
}

class _SegmentButton extends StatelessWidget {
  const _SegmentButton({
    required this.label,
    required this.isSelected,
    required this.onTap,
  });

  final String label;
  final bool isSelected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 200),
        curve: Curves.easeOut,
        padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 8),
        decoration: BoxDecoration(
          color: isSelected
              ? MiloColors.primary.withOpacity(0.20)
              : Colors.transparent,
          borderRadius: BorderRadius.circular(18),
        ),
        child: Text(
          label,
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 13,
            fontWeight: FontWeight.w500,
            color: isSelected
                ? MiloColors.primary
                : MiloColors.onSurfaceVariant,
          ),
        ),
      ),
    );
  }
}
```

**Segmented Control Specification:**

| Property | Value |
|----------|-------|
| Container Height | 36px |
| Container Background | `surfaceContainerLow` (#131313) |
| Container Radius | 18px |
| Segment Padding | 20px horizontal, 8px vertical |
| Segment Radius | 18px (matches container) |

| State | Background | Text Color |
|-------|------------|------------|
| Inactive | Transparent | `onSurfaceVariant` (#ADAAAA) |
| Active | `primary` @ 20% (#84ADFF33) | `primary` (#84ADFF) |

---

## Library Title Card Implementation

### LibraryTitleCard Widget

```dart
import 'package:cached_network_image/cached_network_image.dart';

/// Card displaying a library title with poster, status, and metadata.
/// 
/// Features:
/// - 2:3 aspect ratio poster
/// - Status badge in top-left
/// - Progress bar at bottom (Watching only)
/// - Title below poster (2 lines max)
/// - User rating (if set)
class LibraryTitleCard extends StatelessWidget {
  const LibraryTitleCard({
    super.key,
    required this.title,
  });

  final LibraryTitle title;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: () {
        // Navigate to title detail
        context.push('/title/${title.id}');
      },
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Poster with badge and progress
          _buildPoster(),
          const SizedBox(height: 6),

          // Title
          _buildTitle(),

          // Rating (if set)
          if (title.rating != null) ...[
            const SizedBox(height: 2),
            _buildRating(),
          ],
        ],
      ),
    );
  }

  Widget _buildPoster() {
    return AspectRatio(
      aspectRatio: 2 / 3,
      child: Stack(
        children: [
          // Poster image
          ClipRRect(
            borderRadius: BorderRadius.circular(12),
            child: CachedNetworkImage(
              imageUrl: title.posterUrl,
              fit: BoxFit.cover,
              width: double.infinity,
              height: double.infinity,
              placeholder: (context, url) => Container(
                color: MiloColors.surfaceContainerHigh,
                child: Center(
                  child: Icon(
                    Icons.movie_outlined,
                    color: MiloColors.onSurfaceVariant.withOpacity(0.3),
                    size: 32,
                  ),
                ),
              ),
              errorWidget: (context, url, error) => Container(
                color: MiloColors.surfaceContainerHigh,
                child: Center(
                  child: Icon(
                    Icons.broken_image_outlined,
                    color: MiloColors.onSurfaceVariant.withOpacity(0.3),
                    size: 32,
                  ),
                ),
              ),
            ),
          ),

          // Status badge
          Positioned(
            top: 6,
            left: 6,
            child: _StatusBadge(status: title.status),
          ),

          // Progress bar (Watching only)
          if (title.status == WatchStatus.watching &&
              title.episodesWatched != null &&
              title.episodesTotal != null)
            Positioned(
              bottom: 0,
              left: 0,
              right: 0,
              child: _ProgressBar(
                watched: title.episodesWatched!,
                total: title.episodesTotal!,
                color: title.status.color,
              ),
            ),
        ],
      ),
    );
  }

  Widget _buildTitle() {
    return Text(
      title.title,
      maxLines: 2,
      overflow: TextOverflow.ellipsis,
      style: TextStyle(
        fontFamily: 'Inter',
        fontSize: 12,
        fontWeight: FontWeight.w500,
        color: MiloColors.onSurface,
        height: 1.3,
      ),
    );
  }

  Widget _buildRating() {
    return Row(
      children: [
        Icon(
          Icons.star,
          size: 12,
          color: MiloColors.onSurfaceVariant,
        ),
        const SizedBox(width: 2),
        Text(
          title.rating!.toStringAsFixed(1),
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 11,
            fontWeight: FontWeight.w400,
            color: MiloColors.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}
```

### Status Badge Component

```dart
/// Status badge displayed on library card posters.
class _StatusBadge extends StatelessWidget {
  const _StatusBadge({required this.status});

  final WatchStatus status;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 20,
      padding: const EdgeInsets.symmetric(horizontal: 6),
      decoration: BoxDecoration(
        color: status.color.withOpacity(0.90),
        borderRadius: BorderRadius.circular(4),
      ),
      child: Center(
        child: Text(
          status.badge,
          style: const TextStyle(
            fontFamily: 'Inter',
            fontSize: 10,
            fontWeight: FontWeight.w600,
            color: Colors.white,
            letterSpacing: 0.2,
          ),
        ),
      ),
    );
  }
}
```

**Status Badge Specification:**

| Property | Value |
|----------|-------|
| Position | Top-left, 6px inset |
| Height | 20px |
| Width | Auto (based on text) |
| Padding | 6px horizontal |
| Corner Radius | 4px |
| Font | Inter SemiBold, 10px |
| Text Color | White |
| Letter Spacing | +0.2px |

**Status Colors & Labels:**

| Status | Color | Abbreviation | Opacity |
|--------|-------|--------------|---------|
| Watching | #4CAF50 (green) | NOW | 90% |
| Completed | #2196F3 (blue) | DONE | 90% |
| Plan to Watch | #9E9E9E (grey) | PLAN | 90% |
| On Hold | #FF9800 (orange) | HOLD | 90% |
| Dropped | #F44336 (red) | DROP | 90% |

### Progress Bar Component

```dart
/// Progress bar showing watch completion.
/// Only displayed for "Watching" status.
class _ProgressBar extends StatelessWidget {
  const _ProgressBar({
    required this.watched,
    required this.total,
    required this.color,
  });

  final int watched;
  final int total;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final progress = total > 0 ? watched / total : 0.0;

    return ClipRRect(
      borderRadius: const BorderRadius.only(
        bottomLeft: Radius.circular(12),
        bottomRight: Radius.circular(12),
      ),
      child: SizedBox(
        height: 3,
        child: Stack(
          children: [
            // Background
            Container(
              color: MiloColors.surface.withOpacity(0.50),
            ),
            // Fill
            FractionallySizedBox(
              widthFactor: progress.clamp(0.0, 1.0),
              alignment: Alignment.centerLeft,
              child: Container(
                color: color,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
```

**Progress Bar Specification:**

| Property | Value |
|----------|-------|
| Visibility | Only for "Watching" status |
| Position | Bottom of poster, inside rounded corners |
| Height | 3px |
| Background | `surface` (#0E0E0E) @ 50% |
| Fill Color | Status color (green for Watching) |
| Fill Width | `(episodesWatched / episodesTotal) × 100%` |
| Corner Radius | Matches poster (12px bottom corners) |

---

## Grid Layout Specification

| Property | Value |
|----------|-------|
| Columns | 3 |
| Cross Axis Spacing | 12px |
| Main Axis Spacing | 16px |
| Padding | 16px horizontal |
| Child Aspect Ratio | 0.54 (accommodates 2:3 poster + 48px metadata) |

**Card Dimensions Calculation:**

```dart
// Screen width: W
// Horizontal padding: 32px (16px × 2)
// Gaps: 24px (12px × 2)
// Card width = (W - 32 - 24) / 3

// Example for 390px screen:
// Card width = (390 - 32 - 24) / 3 = 111.33px
// Card height = 111.33 / 0.54 = 206px
//   - Poster: 111.33 × (3/2) = 167px
//   - Metadata: 206 - 167 = 39px
```

---

## Empty States

### No Titles in Library

```dart
Column(
  mainAxisAlignment: MainAxisAlignment.center,
  children: [
    Icon(
      Icons.library_books_outlined,
      size: 64,
      color: MiloColors.onSurfaceVariant.withOpacity(0.4),
    ),
    const SizedBox(height: 16),
    Text(
      'Your library is empty.',
      style: TextStyle(
        fontFamily: 'Inter',
        fontSize: 16,
        fontWeight: FontWeight.w500,
        color: MiloColors.onSurface,
      ),
    ),
    const SizedBox(height: 8),
    Text(
      'Start tracking titles to see them here.',
      style: TextStyle(
        fontFamily: 'Inter',
        fontSize: 14,
        color: MiloColors.onSurfaceVariant,
      ),
    ),
  ],
)
```

### No Filter Matches

```dart
Column(
  mainAxisAlignment: MainAxisAlignment.center,
  children: [
    Icon(
      Icons.search_off,
      size: 64,
      color: MiloColors.onSurfaceVariant.withOpacity(0.4),
    ),
    const SizedBox(height: 16),
    Text(
      'No titles match your filters.',
      style: TextStyle(
        fontFamily: 'Inter',
        fontSize: 16,
        fontWeight: FontWeight.w500,
        color: MiloColors.onSurface,
      ),
    ),
    const SizedBox(height: 8),
    Text(
      'Try adjusting your search or filters.',
      style: TextStyle(
        fontFamily: 'Inter',
        fontSize: 14,
        color: MiloColors.onSurfaceVariant,
      ),
    ),
  ],
)
```

**Empty State Specification:**

| Element | Value |
|---------|-------|
| Icon Size | 64px |
| Icon Opacity | 40% of `onSurfaceVariant` |
| Title Font | Inter Medium, 16px |
| Body Font | Inter Regular, 14px |
| Vertical Spacing | Icon → Title: 16px, Title → Body: 8px |

---

## Interaction Behaviors

### Search

| Action | Result |
|--------|--------|
| Type in search field | Filter titles in real-time |
| Clear search (X button) | Reset to showing all titles with current filters |
| Empty search | Show all titles |

### Status Filters

| Action | Result |
|--------|--------|
| Tap filter chip | Switch to that status, update grid |
| Tap active chip | No change (always one selected) |
| Default | "Watching" selected on screen load |

### Content Type Toggle

| Action | Result |
|--------|--------|
| Tap segment | Switch to that content type, update grid |
| Tap active segment | No change |
| Default | "All" selected on screen load |

### Library Card

| Action | Result |
|--------|--------|
| Tap card | Navigate to title detail screen |
| Long press | Show context menu (future: quick status change) |

### Pull to Refresh

| Action | Result |
|--------|--------|
| Pull down on grid | Fetch latest library data from API |
| Refresh completes | Update local cache and UI |

---

## Accessibility

### Semantic Labels

```dart
// Search field
Semantics(
  label: 'Search library titles',
  hint: 'Enter title name to search',
  child: TextField(...),
)

// Filter chip
Semantics(
  label: '${status.label} filter${isSelected ? ", selected" : ""}',
  button: true,
  selected: isSelected,
  child: _FilterChip(...),
)

// Library card
Semantics(
  label: '${title.title}, ${title.status.label}${
    title.rating != null ? ", rated ${title.rating}" : ""
  }',
  button: true,
  child: LibraryTitleCard(...),
)
```

### Screen Reader Announcements

| Context | Announcement |
|---------|--------------|
| Filter changed | "Showing [N] titles with status [Status]" |
| Search results | "Found [N] titles matching '[query]'" |
| Empty results | "No titles match your filters" |

---

## Performance Optimizations

### Image Caching

```dart
// Use CachedNetworkImage for all posters
CachedNetworkImage(
  imageUrl: title.posterUrl,
  memCacheWidth: 400, // Limit memory usage
  maxWidthDiskCache: 400, // Limit disk cache size
  // ...
)
```

### List Optimizations

```dart
// GridView.builder for lazy loading
GridView.builder(
  itemCount: titles.length,
  itemBuilder: (context, index) {
    // Only build visible cards
    return LibraryTitleCard(title: titles[index]);
  },
)
```

### Filter Debouncing

```dart
// Debounce search input
Timer? _debounce;

void _onSearchChanged(String query) {
  _debounce?.cancel();
  _debounce = Timer(const Duration(milliseconds: 300), () {
    ref.read(libraryControllerProvider.notifier).setSearchQuery(query);
  });
}
```

---

## File Structure

```
lib/features/library/
├── data/
│   ├── library_repository.dart
│   ├── library_api.dart
│   └── models/
│       ├── library_title.dart
│       ├── library_title.freezed.dart
│       └── library_title.g.dart
│
├── presentation/
│   ├── library_screen.dart
│   ├── library_controller.dart
│   └── library_providers.dart
│
└── widgets/
    ├── status_filter_tabs.dart
    ├── content_type_toggle.dart
    ├── library_title_card.dart
    ├── status_badge.dart
    └── progress_bar.dart
```

---

## Testing Considerations

### Widget Tests

```dart
testWidgets('renders search bar and filters', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp(home: LibraryScreen()),
    ),
  );

  expect(find.byType(TextField), findsOneWidget);
  expect(find.byType(StatusFilterTabs), findsOneWidget);
  expect(find.byType(ContentTypeToggle), findsOneWidget);
});

testWidgets('filters titles by status', (tester) async {
  // Mock library data
  final container = ProviderContainer(
    overrides: [
      libraryTitlesProvider.overrideWith((ref) async => mockTitles),
    ],
  );

  await tester.pumpWidget(
    UncontrolledProviderScope(
      container: container,
      child: MaterialApp(home: LibraryScreen()),
    ),
  );

  // Tap "Completed" filter
  await tester.tap(find.text('Completed'));
  await tester.pumpAndSettle();

  // Verify only completed titles shown
  expect(find.text('Completed Title'), findsWidgets);
  expect(find.text('Watching Title'), findsNothing);
});

testWidgets('search filters titles', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp(home: LibraryScreen()),
    ),
  );

  await tester.enterText(find.byType(TextField), 'Death Note');
  await tester.pumpAndSettle();

  expect(find.text('Death Note'), findsWidgets);
  expect(find.text('Cowboy Bebop'), findsNothing);
});

testWidgets('shows progress bar for watching titles', (tester) async {
  final watchingTitle = LibraryTitle(
    id: '1',
    title: 'Test',
    posterUrl: 'url',
    status: WatchStatus.watching,
    episodesWatched: 5,
    episodesTotal: 10,
    contentType: ContentType.anime,
    updatedAt: DateTime.now(),
  );

  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        body: LibraryTitleCard(title: watchingTitle),
      ),
    ),
  );

  expect(find.byType(_ProgressBar), findsOneWidget);
});

testWidgets('shows empty state when no titles', (tester) async {
  final container = ProviderContainer(
    overrides: [
      libraryTitlesProvider.overrideWith((ref) async => []),
    ],
  );

  await tester.pumpWidget(
    UncontrolledProviderScope(
      container: container,
      child: MaterialApp(home: LibraryScreen()),
    ),
  );

  await tester.pumpAndSettle();

  expect(find.text('Your library is empty.'), findsOneWidget);
});
```

### Integration Tests

```dart
testWidgets('end-to-end library flow', (tester) async {
  await tester.pumpWidget(MyApp());

  // Navigate to library tab
  await tester.tap(find.text('Library'));
  await tester.pumpAndSettle();

  // Verify titles loaded
  expect(find.byType(LibraryTitleCard), findsWidgets);

  // Change filter
  await tester.tap(find.text('Completed'));
  await tester.pumpAndSettle();

  // Verify filter applied
  expect(find.byType(LibraryTitleCard), findsWidgets);

  // Search for title
  await tester.enterText(find.byType(TextField), 'Test');
  await tester.pumpAndSettle();

  // Tap a title
  await tester.tap(find.byType(LibraryTitleCard).first);
  await tester.pumpAndSettle();

  // Verify navigation to detail screen
  expect(find.text('Title Detail'), findsOneWidget);
});
```

---

## Edge Cases

### Unknown Episode Count

```dart
// Handle titles with unknown total episodes
if (title.episodesWatched != null && title.episodesTotal == null) {
  // Show "X episodes watched" instead of progress bar
  Text('${title.episodesWatched} episodes');
}
```

### Very Long Titles

```dart
// Always use maxLines and ellipsis
Text(
  title.title,
  maxLines: 2,
  overflow: TextOverflow.ellipsis,
  // ...
)
```

### Network Errors During Refresh

```dart
// Show snackbar but keep cached data visible
ScaffoldMessenger.of(context).showSnackBar(
  SnackBar(
    content: Text('Failed to refresh library'),
    action: SnackBarAction(
      label: 'Retry',
      onPressed: () => ref.refresh(libraryTitlesProvider),
    ),
  ),
);
```

### No Network on First Load

```dart
// Fall back to empty state with helpful message
Text('Unable to load library. Check your connection.')
```

---

## Future Enhancements

### Quick Actions

Long-press context menu for:
- Change status
- Update progress
- Rate title
- Remove from library

### Sorting Options

- Last updated (default)
- Title (A-Z)
- Rating (high to low)
- Episodes remaining

### Bulk Operations

- Select multiple titles
- Batch status changes
- Export library

### Statistics

- Total titles tracked
- Hours watched
- Average rating
- Completion rate by status

---

## Design Tokens Reference

### Colors

```dart
class MiloColors {
  static const surface = Color(0xFF0E0E0E);
  static const surfaceContainerLow = Color(0xFF131313);
  static const surfaceContainerHigh = Color(0xFF262626);
  static const primary = Color(0xFF84ADFF);
  static const onSurface = Color(0xFFFFFFFF);
  static const onSurfaceVariant = Color(0xFFADAAAA);
  static const outlineVariant = Color(0xFF3D3D3D);
}
```

### Typography

```dart
class MiloTypography {
  static const fontFamilyInter = 'Inter';
  
  static const searchHint = TextStyle(
    fontFamily: fontFamilyInter,
    fontSize: 15,
    fontWeight: FontWeight.w400,
  );
  
  static const filterChip = TextStyle(
    fontFamily: fontFamilyInter,
    fontSize: 13,
    fontWeight: FontWeight.w500,
  );
  
  static const cardTitle = TextStyle(
    fontFamily: fontFamilyInter,
    fontSize: 12,
    fontWeight: FontWeight.w500,
    height: 1.3,
  );
  
  static const cardRating = TextStyle(
    fontFamily: fontFamilyInter,
    fontSize: 11,
    fontWeight: FontWeight.w400,
  );
  
  static const statusBadge = TextStyle(
    fontFamily: fontFamilyInter,
    fontSize: 10,
    fontWeight: FontWeight.w600,
    letterSpacing: 0.2,
  );
}
```

### Spacing

```dart
class MiloSpacing {
  static const xs = 4.0;
  static const sm = 8.0;
  static const md = 12.0;
  static const lg = 16.0;
  static const xl = 24.0;
  static const xxl = 32.0;
}
```

---

## API Integration

### GET /api/library

Fetches user's library titles.

**Response:**

```json
{
  "titles": [
    {
      "id": "unified_123",
      "title": "Death Note",
      "posterUrl": "https://...",
      "status": "watching",
      "episodesWatched": 5,
      "episodesTotal": 37,
      "rating": 8.5,
      "contentType": "anime",
      "updatedAt": "2026-04-05T10:30:00Z"
    }
  ]
}
```

### PATCH /api/library/:id

Updates title tracking information.

**Request:**

```json
{
  "status": "completed",
  "episodesWatched": 37,
  "rating": 9.0
}
```

**Response:**

```json
{
  "title": { /* updated title */ }
}
```

---

## Summary

The Library screen is a comprehensive view of the user's tracked titles with powerful filtering and search capabilities. It follows the "Cinematic Noir" design system with glassmorphic elements, status-coded badges, and a clean 3-column grid layout. The implementation uses Riverpod for state management, Drift for local caching, and provides a smooth, responsive user experience with pull-to-refresh and real-time filtering.

**Total Lines:** 1200+
