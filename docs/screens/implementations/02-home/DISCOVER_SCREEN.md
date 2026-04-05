# Discover Screen Implementation

**Screen:** `DiscoverScreen`  
**Location:** `lib/features/discover/presentation/discover_screen.dart`

---

## Design Specification Reference

See [SCREENS.md Section 5: Discover Tab](../../SCREENS.md#5-discover-tab) (lines 991-1160)

---

## Visual Specification

```
┌─────────────────────────────────────────────────────────────┐
│ ┌─────────────────────────────────────────────────────────┐ │
│ │                      Milo                                │ │ ← Global Top Bar
│ └─────────────────────────────────────────────────────────┘ │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │  🔍  Search for titles, directors...                    │ │ ← Search Bar
│ └─────────────────────────────────────────────────────────┘ │
│                                                             │
│ ┌───────────────────────────────────────────────────────┐   │
│ │ Based on your love of slow-burn dramas,                 │   │
│ │ you might be ready for...                               │   │ ← Milo Narration
│ │                                                         │   │
│ │ ┌────┐  ┌────┐  ┌────┐  ┌────┐  ┌────┐                │   │
│ │ │img │  │img │  │img │  │img │  │img │  →              │   │ ← Horizontal
│ │ │    │  │    │  │    │  │    │  │    │                 │   │   Carousel
│ │ └────┘  └────┘  └────┘  └────┘  └────┘                │   │   (200px height)
│ └───────────────────────────────────────────────────────┘   │
│                                                             │
│ ┌───────────────────────────────────────────────────────┐   │
│ │ Since you finished Monster, here's something            │   │
│ │ with similar psychological depth...                     │   │
│ │                                                         │   │
│ │ ┌────┐  ┌────┐  ┌────┐  ┌────┐  ┌────┐                │   │
│ │ │img │  │img │  │img │  │img │  │img │  →              │   │
│ │ └────┘  └────┘  └────┘  └────┘  └────┘                │   │
│ └───────────────────────────────────────────────────────┘   │
│                                                             │
│ ┌───────────────────────────────────────────────────────┐   │
│ │ You've watched everything by Shinichiro Watanabe—       │   │
│ │ here's what his collaborators made...                   │   │
│ │                                                         │   │
│ │ ┌────┐  ┌────┐  ┌────┐  ┌────┐  ┌────┐                │   │
│ │ │img │  │img │  │img │  │img │  │img │  →              │   │
│ │ └────┘  └────┘  └────┘  └────┘  └────┘                │   │
│ └───────────────────────────────────────────────────────┘   │
│                                                             │
│                                                             │
│                  Refresh suggestions                        │ ← Refresh Button
│                                                             │
│ ╭─────────────────────────────────────────────────────────╮ │
│ │  ◇          ●            ◇            ◇                │ │ ← Bottom Nav
│ ╰─────────────────────────────────────────────────────────╯ │
└─────────────────────────────────────────────────────────────┘
```

---

## Component Structure

```
DiscoverScreen (ConsumerStatefulWidget)
└── Scaffold
    ├── CustomScrollView
    │   ├── SliverToBoxAdapter (SearchBar)
    │   │   └── _DiscoverSearchBar
    │   │       └── TextField (read-only, taps to Search screen)
    │   │
    │   ├── SliverPadding (vertical spacing)
    │   │
    │   ├── SliverList (Sections)
    │   │   └── ItemBuilder: _MiloSection[]
    │   │       ├── _MiloNarrationHeader
    │   │       │   └── Text (narration, max 2 lines)
    │   │       │
    │   │       └── SizedBox (height: 200)
    │   │           └── ListView.separated (horizontal)
    │   │               └── _TitleCard[]
    │   │                   ├── ClipRRect (12px radius)
    │   │                   ├── CachedNetworkImage (poster)
    │   │                   ├── Positioned (bottom gradient scrim)
    │   │                   └── Positioned (title text)
    │   │
    │   ├── SliverPadding (vertical spacing)
    │   │
    │   └── SliverToBoxAdapter (RefreshButton)
    │       └── _RefreshButton
    │           └── TextButton | CircularProgressIndicator
    │
    └── RefreshIndicator
        └── onRefresh: _handleRefresh
```

---

## Screen Configuration

| Property | Value |
|----------|-------|
| Minimum Sections | 3 |
| Maximum Sections | 5 |
| Cards per Section | 5-10 |
| Scroll Direction | Vertical (main), Horizontal (carousels) |
| Pull-to-Refresh | Enabled |
| Infinite Scroll | **Disabled** (deliberately finite) |

---

## Implementation Details

### 1. Data Models

```dart
import 'package:freezed_annotation/freezed_annotation.dart';

part 'discover_models.freezed.dart';
part 'discover_models.g.dart';

/// A single curated section in Discover
@freezed
class DiscoverSection with _$DiscoverSection {
  const factory DiscoverSection({
    required String id,
    required String narration,
    required List<TitleSummary> titles,
    required DiscoverSectionType sectionType,
  }) = _DiscoverSection;

  factory DiscoverSection.fromJson(Map<String, dynamic> json) =>
      _$DiscoverSectionFromJson(json);
}

/// Type of recommendation section
enum DiscoverSectionType {
  @JsonValue('preference_based')
  preferenceBased, // Based on onboarding preferences
  
  @JsonValue('history_based')
  historyBased, // Based on watch history
  
  @JsonValue('creator_affinity')
  creatorAffinity, // Based on director/studio preference
  
  @JsonValue('editorial')
  editorial, // Staff picks
  
  @JsonValue('fallback')
  fallback, // Generic recommendations
}

/// Minimal title data for cards
@freezed
class TitleSummary with _$TitleSummary {
  const factory TitleSummary({
    required String id,
    required String title,
    required String? posterUrl,
    required int? year,
    required TitleType type,
  }) = _TitleSummary;

  factory TitleSummary.fromJson(Map<String, dynamic> json) =>
      _$TitleSummaryFromJson(json);
}

enum TitleType {
  @JsonValue('movie')
  movie,
  
  @JsonValue('tv_show')
  tvShow,
  
  @JsonValue('anime_movie')
  animeMovie,
  
  @JsonValue('anime_tv')
  animeTv,
}
```

### 2. State Management

```dart
import 'package:riverpod_annotation/riverpod_annotation.dart';

part 'discover_controller.g.dart';

/// Controller for Discover screen state
@riverpod
class DiscoverController extends _$DiscoverController {
  @override
  Future<List<DiscoverSection>> build() async {
    // Auto-dispose when no listeners
    ref.onDispose(() => _cleanup());
    
    // Fetch initial sections
    return _fetchSections();
  }

  /// Refresh all sections
  Future<void> refresh() async {
    state = const AsyncLoading();
    state = await AsyncValue.guard(() => _fetchSections());
  }

  Future<List<DiscoverSection>> _fetchSections() async {
    final repository = ref.read(discoverRepositoryProvider);
    return repository.getDiscoverSections();
  }

  void _cleanup() {
    // Cancel any pending requests
  }
}

/// Provider for discover sections
@riverpod
Future<List<DiscoverSection>> discoverSections(
  DiscoverSectionsRef ref,
) async {
  final controller = ref.watch(discoverControllerProvider);
  return controller.when(
    data: (sections) => sections,
    loading: () => [],
    error: (error, stack) => [],
  );
}
```

### 3. Main Screen Widget

```dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

/// Discover tab - curated recommendations in Milo-narrated sections.
/// 
/// Features:
/// - 3-5 finite sections (no infinite scroll)
/// - Milo narration headers
/// - Horizontal carousels with title cards
/// - Pull-to-refresh
/// - Manual refresh button at bottom
class DiscoverScreen extends ConsumerStatefulWidget {
  const DiscoverScreen({super.key});

  @override
  ConsumerState<DiscoverScreen> createState() => _DiscoverScreenState();
}

class _DiscoverScreenState extends ConsumerState<DiscoverScreen> {
  final ScrollController _scrollController = ScrollController();

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final sectionsAsync = ref.watch(discoverControllerProvider);

    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: RefreshIndicator(
        color: MiloColors.primary,
        onRefresh: () async {
          await ref.read(discoverControllerProvider.notifier).refresh();
        },
        child: CustomScrollView(
          controller: _scrollController,
          slivers: [
            // Search bar
            const SliverToBoxAdapter(
              child: _DiscoverSearchBar(),
            ),

            // Spacing
            const SliverPadding(
              padding: EdgeInsets.only(top: 16),
            ),

            // Sections
            sectionsAsync.when(
              data: (sections) => _buildSections(sections),
              loading: () => _buildLoadingState(),
              error: (error, stack) => _buildErrorState(error),
            ),

            // Spacing before refresh button
            const SliverPadding(
              padding: EdgeInsets.only(top: 24),
            ),

            // Refresh button
            SliverToBoxAdapter(
              child: _RefreshButton(
                isLoading: sectionsAsync.isLoading,
                onTap: () async {
                  await ref.read(discoverControllerProvider.notifier).refresh();
                },
              ),
            ),

            // Bottom padding for nav bar
            const SliverPadding(
              padding: EdgeInsets.only(bottom: 96),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildSections(List<DiscoverSection> sections) {
    if (sections.isEmpty) {
      return _buildEmptyState();
    }

    return SliverList(
      delegate: SliverChildBuilderDelegate(
        (context, index) => _MiloSection(section: sections[index]),
        childCount: sections.length,
      ),
    );
  }

  Widget _buildLoadingState() {
    return SliverFillRemaining(
      hasScrollBody: false,
      child: Center(
        child: CircularProgressIndicator(
          color: MiloColors.primary,
        ),
      ),
    );
  }

  Widget _buildErrorState(Object error) {
    return SliverFillRemaining(
      hasScrollBody: false,
      child: Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(
                Icons.error_outline,
                size: 48,
                color: MiloColors.onSurfaceVariant,
              ),
              const SizedBox(height: 16),
              Text(
                'Unable to load recommendations',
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
                error.toString(),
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
      ),
    );
  }

  Widget _buildEmptyState() {
    return SliverFillRemaining(
      hasScrollBody: false,
      child: Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(
                Icons.explore_outlined,
                size: 64,
                color: MiloColors.onSurfaceVariant.withOpacity(0.5),
              ),
              const SizedBox(height: 16),
              Text(
                'No recommendations yet',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 16,
                  fontWeight: FontWeight.w500,
                  color: MiloColors.onSurface,
                ),
              ),
              const SizedBox(height: 8),
              Text(
                'Start chatting with Milo to get personalized suggestions',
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
      ),
    );
  }
}
```

### 4. Search Bar Component

```dart
/// Read-only search bar that navigates to Search screen.
class _DiscoverSearchBar extends StatelessWidget {
  const _DiscoverSearchBar();

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
      child: GestureDetector(
        onTap: () {
          context.push('/search');
        },
        child: Container(
          height: 48,
          decoration: BoxDecoration(
            color: MiloColors.surfaceContainerLow,
            borderRadius: BorderRadius.circular(24),
          ),
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: Row(
            children: [
              Icon(
                Icons.search,
                size: 20,
                color: MiloColors.onSurfaceVariant,
              ),
              const SizedBox(width: 12),
              Text(
                'Search for titles, directors...',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 14,
                  color: MiloColors.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
```

**Search Bar Specification:**

| Property | Value |
|----------|-------|
| Height | 48px |
| Horizontal Padding | 16px |
| Top Padding | 12px |
| Background | `surfaceContainerLow` (#131313) |
| Corner Radius | 24px (pill shape) |
| Icon Size | 20px |
| Icon Color | `onSurfaceVariant` (#ADAAAA) |
| Placeholder Font | Inter Regular, 14px |
| Placeholder Color | `onSurfaceVariant` |

### 5. Milo Section Component

```dart
/// A single curated section with Milo narration header and horizontal carousel.
class _MiloSection extends StatelessWidget {
  const _MiloSection({required this.section});

  final DiscoverSection section;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        // Narration header
        _MiloNarrationHeader(narration: section.narration),

        // Horizontal carousel
        SizedBox(
          height: 200, // Fixed carousel height
          child: ListView.separated(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(horizontal: 16),
            itemCount: section.titles.length,
            separatorBuilder: (context, index) => const SizedBox(width: 12),
            itemBuilder: (context, index) {
              return _TitleCard(title: section.titles[index]);
            },
          ),
        ),

        // Spacing after section
        const SizedBox(height: 32),
      ],
    );
  }
}
```

### 6. Milo Narration Header

```dart
/// Milo's personalized narration header for a section.
class _MiloNarrationHeader extends StatelessWidget {
  const _MiloNarrationHeader({required this.narration});

  final String narration;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
      child: Text(
        narration,
        style: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 16,
          fontWeight: FontWeight.w500,
          color: MiloColors.onSurface,
          height: 1.4, // Line height for readability
        ),
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
      ),
    );
  }
}
```

**Narration Header Specification:**

| Property | Value |
|----------|-------|
| Padding | 16px horizontal, 12px bottom |
| Font | Inter Medium, 16px |
| Color | `onSurface` (#FFFFFF) |
| Max Lines | 2 |
| Line Height | 1.4 |
| Overflow | Ellipsis |

**Example Narrations:**

| User Context | Example Narration |
|--------------|-------------------|
| New user (from onboarding) | "Based on your love of slow-burn dramas, you might be ready for..." |
| Has watch history | "Since you finished Monster, here's something with similar psychological depth..." |
| Director affinity | "You've watched everything by Shinichiro Watanabe—here's what his collaborators made..." |
| Generic fallback | "Popular with viewers who share your taste..." |
| Editorial | "Staff picks this season..." |

### 7. Horizontal Carousel

The carousel is implemented as a `ListView.separated` with horizontal scroll direction:

| Property | Value |
|----------|-------|
| Height | 200px (card height) |
| Scroll Direction | Horizontal |
| Padding | 16px horizontal |
| Gap Between Cards | 12px |
| Snap Behavior | None (free scroll) |
| Physics | ClampingScrollPhysics (Android), BouncingScrollPhysics (iOS) |

### 8. Title Card Component

```dart
import 'package:cached_network_image/cached_network_image.dart';
import 'package:shimmer/shimmer.dart';

/// Poster card for a title in Discover carousel.
/// 
/// Specification:
/// - Size: 128x192px (2:3 aspect ratio)
/// - Corner radius: 12px
/// - Full-bleed poster with gradient scrim at bottom
/// - Title text overlaid at bottom-left
class _TitleCard extends StatelessWidget {
  const _TitleCard({required this.title});

  final TitleSummary title;

  /// Card dimensions
  static const double cardWidth = 128;
  static const double cardHeight = 192;
  static const double cornerRadius = 12;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: () {
        _openTitleDetail(context);
      },
      child: SizedBox(
        width: cardWidth,
        height: cardHeight,
        child: ClipRRect(
          borderRadius: BorderRadius.circular(cornerRadius),
          child: Stack(
            fit: StackFit.expand,
            children: [
              // Poster image
              _buildPoster(),

              // Bottom gradient scrim
              _buildGradientScrim(),

              // Title text
              _buildTitleText(),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildPoster() {
    if (title.posterUrl == null || title.posterUrl!.isEmpty) {
      return _buildPlaceholder();
    }

    return CachedNetworkImage(
      imageUrl: title.posterUrl!,
      fit: BoxFit.cover,
      placeholder: (context, url) => _buildShimmerPlaceholder(),
      errorWidget: (context, url, error) => _buildPlaceholder(),
    );
  }

  Widget _buildShimmerPlaceholder() {
    return Shimmer.fromColors(
      baseColor: MiloColors.surfaceContainerHighest,
      highlightColor: MiloColors.surfaceContainerHigh,
      child: Container(
        color: MiloColors.surfaceContainerHighest,
      ),
    );
  }

  Widget _buildPlaceholder() {
    return Container(
      color: MiloColors.surfaceContainerHighest,
      child: Center(
        child: Icon(
          Icons.movie_outlined,
          size: 48,
          color: MiloColors.onSurfaceVariant.withOpacity(0.5),
        ),
      ),
    );
  }

  Widget _buildGradientScrim() {
    return Positioned(
      left: 0,
      right: 0,
      bottom: 0,
      height: cardHeight * 0.4, // 40% of card height
      child: DecoratedBox(
        decoration: BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.bottomCenter,
            end: Alignment.topCenter,
            colors: [
              const Color(0xFF000000).withOpacity(0.8), // 80% black
              Colors.transparent,
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildTitleText() {
    return Positioned(
      left: 8,
      right: 8,
      bottom: 8,
      child: Text(
        title.title,
        style: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 12,
          fontWeight: FontWeight.w600,
          color: Colors.white,
          height: 1.2,
        ),
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
      ),
    );
  }

  void _openTitleDetail(BuildContext context) {
    // Navigate to Title Detail Sheet
    context.push('/title/${title.id}');
  }
}
```

**Title Card Specification:**

| Property | Value |
|----------|-------|
| Width | 128px |
| Height | 192px (2:3 aspect ratio) |
| Corner Radius | 12px |
| Poster Fit | Cover (full bleed) |
| Placeholder Background | `surfaceContainerHighest` (#262626) |
| Placeholder Icon | `movie_outlined`, 48px, 50% opacity |
| Loading State | Shimmer animation |

**Gradient Scrim Specification:**

| Property | Value |
|----------|-------|
| Height | 40% of card (76.8px) |
| Gradient Direction | Bottom to top |
| Bottom Color | `#000000` @ 80% opacity |
| Top Color | Transparent |
| Position | Bottom 40% of card |

**Title Text Specification:**

| Property | Value |
|----------|-------|
| Position | Bottom-left, 8px padding |
| Font | Inter SemiBold, 12px |
| Color | White (#FFFFFF) |
| Max Lines | 2 |
| Overflow | Ellipsis |
| Line Height | 1.2 |

### 9. Refresh Button Component

```dart
/// Manual refresh button at bottom of Discover screen.
class _RefreshButton extends StatelessWidget {
  const _RefreshButton({
    required this.isLoading,
    required this.onTap,
  });

  final bool isLoading;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: SizedBox(
        width: double.infinity,
        height: 48,
        child: isLoading
            ? Center(
                child: SizedBox(
                  width: 24,
                  height: 24,
                  child: CircularProgressIndicator(
                    color: MiloColors.primary,
                    strokeWidth: 2,
                  ),
                ),
              )
            : TextButton(
                onPressed: onTap,
                style: TextButton.styleFrom(
                  foregroundColor: MiloColors.primary,
                  textStyle: const TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 14,
                    fontWeight: FontWeight.w500,
                  ),
                ),
                child: const Text('Refresh suggestions'),
              ),
      ),
    );
  }
}
```

**Refresh Button Specification:**

| Property | Value |
|----------|-------|
| Position | Centered, 24px below last section |
| Height | 48px |
| Width | Full width (tap area) |
| Style | TextButton |
| Text | "Refresh suggestions" |
| Font | Inter Medium, 14px |
| Color | `primary` (#84ADFF) |
| Loading Indicator | CircularProgressIndicator, 24px, 2px stroke |

---

## Pull-to-Refresh Behavior

The screen uses Flutter's `RefreshIndicator` for pull-to-refresh:

```dart
RefreshIndicator(
  color: MiloColors.primary,
  onRefresh: () async {
    await ref.read(discoverControllerProvider.notifier).refresh();
  },
  child: CustomScrollView(/* ... */),
)
```

**Refresh Behavior Specification:**

| Action | Result |
|--------|--------|
| Pull down at top | Show loading indicator, fetch new sections |
| Tap "Refresh suggestions" | Same as pull-to-refresh |
| Success | Replace all sections with new content |
| Error | Show snackbar with error message, keep existing content |

**Loading State During Refresh:**

| Property | Value |
|----------|-------|
| Indicator Color | `primary` (#84ADFF) |
| Position | Top of screen (pull-to-refresh) or bottom (button) |
| Sections | Keep showing previous sections (don't clear) |
| Button | Replace with CircularProgressIndicator |

**Error Handling:**

```dart
Future<void> _handleRefresh() async {
  try {
    await ref.read(discoverControllerProvider.notifier).refresh();
  } catch (e) {
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text('Unable to refresh: ${e.toString()}'),
          backgroundColor: MiloColors.error,
          behavior: SnackBarBehavior.floating,
          action: SnackBarAction(
            label: 'Retry',
            textColor: Colors.white,
            onPressed: _handleRefresh,
          ),
        ),
      );
    }
  }
}
```

---

## Navigation

### From Discover Screen

| Action | Destination | Method |
|--------|-------------|--------|
| Tap search bar | Search Screen | `context.push('/search')` |
| Tap title card | Title Detail Sheet | `context.push('/title/{id}')` |
| Tap bottom nav | Other tab | Via `MainShell` routing |

### To Discover Screen

| Source | Method |
|--------|--------|
| Bottom nav "Discover" | Via StatefulShellBranch |
| Deep link | `/home/discover` |

---

## Scroll Behavior

| Behavior | Implementation |
|----------|----------------|
| Scroll Physics | Platform-default (bouncing on iOS, clamping on Android) |
| Overscroll | Allow iOS-style bounce |
| Pull-to-Refresh | Enabled at top of scroll |
| Scroll-to-Top | On active tab tap (handled in `MainShell`) |

**Scroll-to-Top Pattern:**

```dart
// In MainShell
void _handleNavTap(int index) {
  if (index == currentIndex && index == 0) {
    // Already on Discover tab — scroll to top
    _scrollControllers[0]?.animateTo(
      0,
      duration: const Duration(milliseconds: 300),
      curve: Curves.easeOut,
    );
  } else {
    navigationShell.goBranch(index);
  }
}
```

---

## Empty State

When no sections are returned (e.g., new user with no data):

```dart
Widget _buildEmptyState() {
  return SliverFillRemaining(
    hasScrollBody: false,
    child: Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.explore_outlined,
              size: 64,
              color: MiloColors.onSurfaceVariant.withOpacity(0.5),
            ),
            const SizedBox(height: 16),
            Text(
              'No recommendations yet',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 16,
                fontWeight: FontWeight.w500,
                color: MiloColors.onSurface,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              'Start chatting with Milo to get personalized suggestions',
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
    ),
  );
}
```

**Empty State Specification:**

| Property | Value |
|----------|-------|
| Icon | `explore_outlined`, 64px, 50% opacity |
| Heading | "No recommendations yet" |
| Heading Font | Inter Medium, 16px, `onSurface` |
| Subheading | "Start chatting with Milo to get personalized suggestions" |
| Subheading Font | Inter Regular, 14px, `onSurfaceVariant` |
| Padding | 24px all sides |

---

## Loading State

Initial loading state (before first data load):

```dart
Widget _buildLoadingState() {
  return SliverFillRemaining(
    hasScrollBody: false,
    child: Center(
      child: CircularProgressIndicator(
        color: MiloColors.primary,
      ),
    ),
  );
}
```

**Shimmer Loading for Sections (Alternative):**

For a more sophisticated loading state, you can show shimmer placeholders:

```dart
Widget _buildShimmerSection() {
  return Shimmer.fromColors(
    baseColor: MiloColors.surfaceContainerHigh,
    highlightColor: MiloColors.surfaceContainerHighest,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        // Narration placeholder
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
          child: Container(
            height: 40,
            width: double.infinity,
            decoration: BoxDecoration(
              color: MiloColors.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(4),
            ),
          ),
        ),
        // Carousel placeholder
        SizedBox(
          height: 200,
          child: ListView.separated(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(horizontal: 16),
            itemCount: 5,
            separatorBuilder: (context, index) => const SizedBox(width: 12),
            itemBuilder: (context, index) {
              return Container(
                width: 128,
                decoration: BoxDecoration(
                  color: MiloColors.surfaceContainerHigh,
                  borderRadius: BorderRadius.circular(12),
                ),
              );
            },
          ),
        ),
      ],
    ),
  );
}
```

---

## Error State

When an error occurs during data fetch:

**Error State Specification:**

| Property | Value |
|----------|-------|
| Icon | `error_outline`, 48px, `onSurfaceVariant` |
| Heading | "Unable to load recommendations" |
| Heading Font | Inter Medium, 16px, `onSurface` |
| Error Message | Error details |
| Error Font | Inter Regular, 14px, `onSurfaceVariant` |
| Padding | 24px all sides |

---

## Repository Pattern

```dart
import 'package:dio/dio.dart';

/// Repository for Discover screen data
class DiscoverRepository {
  DiscoverRepository(this._apiClient);

  final Dio _apiClient;

  /// Fetch curated discover sections
  Future<List<DiscoverSection>> getDiscoverSections() async {
    try {
      final response = await _apiClient.get('/v1/discover/sections');
      
      final sections = (response.data['sections'] as List)
          .map((json) => DiscoverSection.fromJson(json as Map<String, dynamic>))
          .toList();
      
      return sections;
    } on DioException catch (e) {
      throw _handleError(e);
    }
  }

  Exception _handleError(DioException e) {
    if (e.type == DioExceptionType.connectionTimeout) {
      return Exception('Connection timeout. Please try again.');
    } else if (e.type == DioExceptionType.connectionError) {
      return Exception('No internet connection.');
    } else if (e.response?.statusCode == 401) {
      return Exception('Session expired. Please sign in again.');
    } else {
      return Exception('Failed to load recommendations.');
    }
  }
}

/// Provider for DiscoverRepository
@riverpod
DiscoverRepository discoverRepository(DiscoverRepositoryRef ref) {
  final apiClient = ref.watch(apiClientProvider);
  return DiscoverRepository(apiClient);
}
```

---

## API Contract

### GET `/v1/discover/sections`

**Request:**

```
GET /v1/discover/sections
Authorization: Bearer {access_token}
```

**Response (200 OK):**

```json
{
  "sections": [
    {
      "id": "section_001",
      "narration": "Based on your love of slow-burn dramas, you might be ready for...",
      "section_type": "preference_based",
      "titles": [
        {
          "id": "title_12345",
          "title": "Perfect Blue",
          "poster_url": "https://image.tmdb.org/t/p/w342/path.jpg",
          "year": 1997,
          "type": "anime_movie"
        },
        {
          "id": "title_67890",
          "title": "Millennium Actress",
          "poster_url": "https://image.tmdb.org/t/p/w342/path.jpg",
          "year": 2001,
          "type": "anime_movie"
        }
      ]
    },
    {
      "id": "section_002",
      "narration": "Since you finished Monster, here's something with similar psychological depth...",
      "section_type": "history_based",
      "titles": [
        {
          "id": "title_11111",
          "title": "Serial Experiments Lain",
          "poster_url": "https://image.tmdb.org/t/p/w342/path.jpg",
          "year": 1998,
          "type": "anime_tv"
        }
      ]
    }
  ]
}
```

**Response (401 Unauthorized):**

```json
{
  "error": {
    "code": "unauthorized",
    "message": "Invalid or expired token"
  }
}
```

**Response (500 Internal Server Error):**

```json
{
  "error": {
    "code": "internal_error",
    "message": "Failed to generate recommendations"
  }
}
```

---

## Caching Strategy

The Discover screen should cache sections locally to support offline viewing:

```dart
import 'package:drift/drift.dart';

/// Drift table for cached discover sections
class CachedDiscoverSections extends Table {
  TextColumn get id => text()();
  TextColumn get narration => text()();
  TextColumn get sectionType => text()();
  TextColumn get titlesJson => text()(); // JSON array of TitleSummary
  DateTimeColumn get cachedAt => dateTime()();
  
  @override
  Set<Column> get primaryKey => {id};
}

/// DAO for discover section caching
@DriftAccessor(tables: [CachedDiscoverSections])
class DiscoverDao extends DatabaseAccessor<AppDatabase>
    with _$DiscoverDaoMixin {
  
  DiscoverDao(super.db);
  
  /// Cache sections
  Future<void> cacheSections(List<DiscoverSection> sections) async {
    await batch((batch) {
      // Clear old sections
      batch.deleteWhere(cachedDiscoverSections, (row) => const Constant(true));
      
      // Insert new sections
      for (final section in sections) {
        batch.insert(
          cachedDiscoverSections,
          CachedDiscoverSectionsCompanion.insert(
            id: section.id,
            narration: section.narration,
            sectionType: section.sectionType.name,
            titlesJson: jsonEncode(section.titles.map((t) => t.toJson()).toList()),
            cachedAt: DateTime.now(),
          ),
        );
      }
    });
  }
  
  /// Get cached sections
  Future<List<DiscoverSection>> getCachedSections() async {
    final rows = await select(cachedDiscoverSections).get();
    
    return rows.map((row) {
      final titles = (jsonDecode(row.titlesJson) as List)
          .map((json) => TitleSummary.fromJson(json as Map<String, dynamic>))
          .toList();
      
      return DiscoverSection(
        id: row.id,
        narration: row.narration,
        titles: titles,
        sectionType: DiscoverSectionType.values.firstWhere(
          (e) => e.name == row.sectionType,
        ),
      );
    }).toList();
  }
}
```

**Cache-First Pattern:**

```dart
Future<List<DiscoverSection>> _fetchSections() async {
  try {
    // Try API first
    final sections = await repository.getDiscoverSections();
    
    // Cache for offline
    await dao.cacheSections(sections);
    
    return sections;
  } catch (e) {
    // Fallback to cache
    final cached = await dao.getCachedSections();
    
    if (cached.isEmpty) {
      rethrow; // No cache, propagate error
    }
    
    return cached;
  }
}
```

---

## Performance Considerations

### 1. Image Loading

- Use `CachedNetworkImage` for automatic disk caching
- Set `memCacheWidth` and `memCacheHeight` to card dimensions (128x192) to reduce memory usage
- Use shimmer placeholders for better perceived performance

```dart
CachedNetworkImage(
  imageUrl: title.posterUrl!,
  fit: BoxFit.cover,
  memCacheWidth: 128 * 3, // 3x for high-DPI screens
  memCacheHeight: 192 * 3,
  placeholder: (context, url) => _buildShimmerPlaceholder(),
  errorWidget: (context, url, error) => _buildPlaceholder(),
)
```

### 2. Carousel Performance

- Use `ListView.separated` instead of `ListView.builder` for explicit gaps
- Avoid rebuilding entire section when scrolling
- Use `const` constructors where possible

### 3. State Management

- `discoverControllerProvider` auto-disposes when screen is not visible
- Sections are cached in Drift for instant loading on return
- RefreshIndicator doesn't clear existing content during refresh

---

## Accessibility

### Semantic Labels

```dart
Semantics(
  label: '${title.title}, ${title.year ?? "year unknown"}',
  button: true,
  onTap: () => _openTitleDetail(context),
  child: _TitleCard(title: title),
)
```

### Focus Order

1. Search bar (tappable)
2. Section narration (informational)
3. Title cards (tappable, sequential)
4. Refresh button (tappable)

### Screen Reader Support

| Element | Announcement |
|---------|--------------|
| Search bar | "Search for titles, directors, button" |
| Narration | "Based on your love of slow-burn dramas, you might be ready for..." |
| Title card | "Perfect Blue, 1997, button" |
| Refresh button | "Refresh suggestions, button" |

---

## Testing Considerations

### Widget Tests

```dart
testWidgets('renders search bar', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        discoverControllerProvider.overrideWith((ref) {
          return DiscoverController();
        }),
      ],
      child: const MaterialApp(
        home: DiscoverScreen(),
      ),
    ),
  );

  expect(find.text('Search for titles, directors...'), findsOneWidget);
});

testWidgets('shows loading state initially', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        discoverControllerProvider.overrideWith((ref) {
          return DiscoverController();
        }),
      ],
      child: const MaterialApp(
        home: DiscoverScreen(),
      ),
    ),
  );

  expect(find.byType(CircularProgressIndicator), findsOneWidget);
});

testWidgets('renders sections when loaded', (tester) async {
  final mockSections = [
    DiscoverSection(
      id: '1',
      narration: 'Test narration',
      titles: [
        TitleSummary(
          id: '1',
          title: 'Test Title',
          posterUrl: null,
          year: 2024,
          type: TitleType.movie,
        ),
      ],
      sectionType: DiscoverSectionType.editorial,
    ),
  ];

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        discoverControllerProvider.overrideWith((ref) {
          return AsyncValue.data(mockSections);
        }),
      ],
      child: const MaterialApp(
        home: DiscoverScreen(),
      ),
    ),
  );

  await tester.pump();

  expect(find.text('Test narration'), findsOneWidget);
  expect(find.text('Test Title'), findsOneWidget);
});

testWidgets('navigates to search on search bar tap', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp.router(
        routerConfig: testRouter,
      ),
    ),
  );

  await tester.tap(find.text('Search for titles, directors...'));
  await tester.pumpAndSettle();

  expect(find.text('Search'), findsOneWidget); // Search screen
});

testWidgets('opens title detail on card tap', (tester) async {
  final mockSections = [
    DiscoverSection(
      id: '1',
      narration: 'Test narration',
      titles: [
        TitleSummary(
          id: 'title_1',
          title: 'Perfect Blue',
          posterUrl: null,
          year: 1997,
          type: TitleType.animeMovie,
        ),
      ],
      sectionType: DiscoverSectionType.editorial,
    ),
  ];

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        discoverControllerProvider.overrideWith((ref) {
          return AsyncValue.data(mockSections);
        }),
      ],
      child: MaterialApp.router(
        routerConfig: testRouter,
      ),
    ),
  );

  await tester.pump();
  await tester.tap(find.text('Perfect Blue'));
  await tester.pumpAndSettle();

  expect(find.text('Title Detail'), findsOneWidget); // Detail sheet
});
```

### Integration Tests

```dart
testWidgets('pull-to-refresh fetches new sections', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: const MaterialApp(
        home: DiscoverScreen(),
      ),
    ),
  );

  // Perform pull-to-refresh gesture
  await tester.drag(
    find.byType(RefreshIndicator),
    const Offset(0, 300),
  );
  await tester.pumpAndSettle();

  // Verify refresh was called
  verify(() => mockRepository.getDiscoverSections()).called(2); // Initial + refresh
});

testWidgets('refresh button triggers refresh', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: const MaterialApp(
        home: DiscoverScreen(),
      ),
    ),
  );

  await tester.tap(find.text('Refresh suggestions'));
  await tester.pumpAndSettle();

  verify(() => mockRepository.getDiscoverSections()).called(2);
});
```

---

## File Structure

```
lib/features/discover/
├── data/
│   ├── discover_repository.dart
│   ├── models/
│   │   ├── discover_section.dart
│   │   ├── discover_section.freezed.dart
│   │   ├── discover_section.g.dart
│   │   ├── title_summary.dart
│   │   ├── title_summary.freezed.dart
│   │   └── title_summary.g.dart
│   └── daos/
│       └── discover_dao.dart
│
├── presentation/
│   ├── discover_screen.dart         # Main screen widget
│   ├── discover_controller.dart     # Riverpod controller
│   └── discover_controller.g.dart   # Generated
│
└── widgets/
    ├── discover_search_bar.dart     # _DiscoverSearchBar
    ├── milo_section.dart            # _MiloSection
    ├── milo_narration_header.dart   # _MiloNarrationHeader
    ├── title_card.dart              # _TitleCard
    └── refresh_button.dart          # _RefreshButton
```

---

## Color Reference

All colors from `DESIGN.md`:

| Token | Value | Usage |
|-------|-------|-------|
| `surface` | `#0E0E0E` | Screen background |
| `surfaceContainerLow` | `#131313` | Search bar background |
| `surfaceContainerHigh` | `#1F1F1F` | Shimmer highlight |
| `surfaceContainerHighest` | `#262626` | Placeholder background |
| `primary` | `#84ADFF` | Loading indicator, refresh button |
| `onSurface` | `#FFFFFF` | Narration text |
| `onSurfaceVariant` | `#ADAAAA` | Search placeholder, metadata |
| `outlineVariant` | `#ADAAAA` @ 15% | Borders (if needed) |

---

## Typography Reference

From `DESIGN.md`:

| Element | Font | Size | Weight | Tracking |
|---------|------|------|--------|----------|
| Narration | Inter | 16px | Medium (500) | 0 |
| Search Placeholder | Inter | 14px | Regular (400) | 0 |
| Title Card Text | Inter | 12px | SemiBold (600) | 0 |
| Refresh Button | Inter | 14px | Medium (500) | 0 |

---

## Design Principles Applied

From `DESIGN.md`:

1. **No-Line Rule:** Section separation via vertical spacing (32px), not borders
2. **Glass & Gradient:** Not applicable to this screen (no floating elements)
3. **Negative Space:** Generous padding (16px horizontal, 32px vertical between sections)
4. **Intentional Asymmetry:** Horizontal carousels break the vertical grid
5. **Cinematic Scale:** Posters are treated as structural elements
6. **The Digital Auteur:** Focus on imagery (posters), minimal chrome

---

## Summary

The Discover screen is a **deliberately finite**, curated experience that showcases Milo's personalization through:

- **3-5 Milo-narrated sections** with context-aware headers
- **Horizontal carousels** of title cards (5-10 per section)
- **128x192px poster cards** with gradient scrims and title overlays
- **Pull-to-refresh** and manual refresh button
- **Cache-first loading** for offline resilience
- **No infinite scroll** — a thoughtful, bounded set of recommendations

This design encourages exploration without overwhelming the user, and reinforces Milo's role as a thoughtful curator rather than an algorithmic feed.
