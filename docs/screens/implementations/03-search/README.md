# 03-Search: Search Functionality Implementation

**Version:** 0.1 (MVP)  
**Status:** Not Implemented  
**Last Updated:** April 2026

---

## 1. Overview

Search functionality is integrated into both the **Discover** and **Library** screens as an inline feature. There is no dedicated search screen—instead, search results replace the current screen content while the search bar is active.

**Key Characteristics:**
- **Inline results** — Search results appear below the search bar, replacing normal content
- **Context-aware scoping** — Discover searches all catalog titles (TMDB), Library searches user's tracked titles only
- **Reusable components** — `SearchBar` widget used in both Discover and Library
- **Dismissible** — Clearing search or tapping outside restores original screen content

**No Separate Search Screen:**  
Unlike traditional apps with a dedicated search view, Milo's search is tightly integrated into existing screens for a seamless, context-aware experience.

---

## 2. Implementation Status

| Component | Status | File Path | Notes |
|-----------|--------|-----------|-------|
| **SearchBar widget** | ❌ Not implemented | `widgets/search_bar.dart` | Reusable component for Discover & Library |
| **Search Results List** | ❌ Not implemented | `widgets/search_result_item.dart` | List item for inline results |
| **Empty Results** | ❌ Not implemented | `widgets/empty_results.dart` | No results state |
| **Search Providers** | ❌ Not implemented | `domain/search_models.dart` | State management for search |
| **TMDB Search Integration** | ❌ Not implemented | `data/search_repository.dart` | API integration for catalog search |
| **Library Search Logic** | ❌ Not implemented | In `library/data/` | Local filtering of tracked titles |

**Current State:**
- No search-related files exist in the codebase
- Discover and Library screens do not have search bars
- No search state management or data layer implemented

---

## 3. File Structure (Target)

Search components are organized as a shared feature with integration points in Discover and Library:

```
app/lib/features/search/
├── presentation/
│   └── search_overlay.dart         # Inline results overlay (replaces screen content)
├── widgets/
│   ├── search_bar.dart             # Reusable search input component
│   ├── search_result_item.dart     # Result list item (poster + title + metadata)
│   └── empty_results.dart          # "No results" state display
├── domain/
│   └── search_models.dart          # SearchQuery, SearchResult models
└── data/
    └── search_repository.dart      # TMDB API integration for catalog search
```

**Integration Points:**

```
app/lib/features/discover/
├── presentation/
│   └── discover_screen.dart        # Includes SearchBar at top, shows SearchOverlay
└── widgets/
    └── discover_search_bar.dart    # Wrapper for SearchBar with Discover scope

app/lib/features/library/
├── presentation/
│   └── library_screen.dart         # Includes SearchBar at top, shows SearchOverlay
└── data/
    └── library_search.dart         # Local search logic for tracked titles
```

**Shared Components:**

```
app/lib/shared/widgets/
└── search_bar.dart                 # Reusable across Discover & Library
```

---

## 4. Design Tokens

All search UI follows the **Cinematic Noir** design system. Specifications from `SCREENS.md` Section 9:

### Search Bar

| Property | Value | Token/Usage |
|----------|-------|-------------|
| **Height** | 48px | Fixed touch target |
| **Horizontal Margin** | 16px | Standard screen inset |
| **Vertical Margin** | 8px | Spacing from top bar |
| **Background** | `#262626` | `surfaceContainerHigh` |
| **Corner Radius** | 24px | Pill shape |
| **Padding** | 16px horizontal | Internal content spacing |

**Contents:**

| Element | Specification | Notes |
|---------|---------------|-------|
| **Search Icon** | 20px, `onSurfaceVariant` @ 50% | Left side, `Icons.search` |
| **Placeholder** | "Search titles..." | Inter Regular, 15px |
| **Placeholder Color** | `onSurfaceVariant` @ 40% | `#ADAAAA` with opacity |
| **Text** | Inter Regular, 15px, white | User input text |
| **Clear Button** | X icon, 20px, appears when text present | Right side, `Icons.close` |

**Focus State:**

| Property | Value | Token/Usage |
|----------|-------|-------------|
| **Border** | `primary` @ 60%, 1.5px | `#84ADFF` with opacity |
| **Background** | `#2E2E2E` | `surfaceContainerHighest` |
| **Keyboard Action** | TextInputAction.search | Triggers search on submit |

### Search Results List

| Property | Value | Notes |
|----------|-------|-------|
| **Position** | Below search bar, full remaining height | Replaces screen content |
| **Background** | Same as parent screen | `surface` (`#0E0E0E`) |
| **Layout** | Vertical list | `ListView.builder` |
| **Item Height** | 72px | Fixed row height |
| **Gap** | 4px between items | Vertical spacing |
| **Divider** | None | Use spacing only |

### Result Item

| Element | Specification | Notes |
|---------|---------------|-------|
| **Poster** | 48px × 72px, 8px corner radius | 2:3 aspect ratio |
| **Title** | Inter SemiBold, 15px, white | `onSurface` |
| **Metadata** | Inter Regular, 13px, `onSurfaceVariant` | Year, type (Movie/TV) |
| **Padding** | 16px horizontal, 8px vertical | Internal spacing |
| **Tap Target** | Full row (72px height) | Opens `TitleDetailSheet` |

### Empty Results

| Element | Specification | Notes |
|---------|---------------|-------|
| **Icon** | `Icons.search`, 48px | `onSurfaceVariant` @ 30% |
| **Message** | "No results for '[query]'" | Inter Regular, 14px |
| **Suggestion** | "Try a different search or ask Milo" | Secondary text |
| **Font Color** | `onSurfaceVariant` | `#ADAAAA` |
| **Alignment** | Center (vertical + horizontal) | Full height of results area |

### Colors (from `MiloColors`)

| Token | Hex | Usage |
|-------|-----|-------|
| `surface` | `#0E0E0E` | Results background |
| `surfaceContainerHigh` | `#262626` | Search bar background (default) |
| `surfaceContainerHighest` | `#2E2E2E` | Search bar background (focus) |
| `primary` | `#84ADFF` | Focus border, search icon accent |
| `onSurface` | `#FFFFFF` | Result title text |
| `onSurfaceVariant` | `#ADAAAA` | Metadata, placeholder, icons |

---

## 5. Search Scoping

Search behavior differs based on the parent screen:

| Screen | Search Scope | Data Source | Provider |
|--------|--------------|-------------|----------|
| **Discover** | All titles in catalog | TMDB API (`/search/multi`) | `discoverSearchProvider` |
| **Library** | User's tracked titles only | Local database (Firestore/cache) | `librarySearchProvider` |

**Discover Search:**
- Queries TMDB for movies and TV shows matching search term
- Returns results with poster, title, year, media type (movie/tv)
- Debounced to avoid excessive API calls (300ms delay)
- Limited to 20 results per query

**Library Search:**
- Filters user's local tracked titles by title name
- Case-insensitive substring matching
- No API calls—instant results
- Respects active filters (status, content type)

---

## 6. State Management

Search uses **Riverpod** for state management with debouncing and result caching.

### Core Providers

```dart
// Current search query (debounced input)
final searchQueryProvider = StateProvider<String>((ref) => '');

// Debounced search query (300ms delay to avoid excessive calls)
final debouncedSearchQueryProvider = Provider<String>((ref) {
  final query = ref.watch(searchQueryProvider);
  // Use debounce logic here
  return query;
});

// Search active state (determines if results overlay is shown)
final isSearchActiveProvider = Provider<bool>((ref) {
  final query = ref.watch(searchQueryProvider);
  return query.trim().isNotEmpty;
});
```

### Discover Search Providers

```dart
// Discover search results (TMDB catalog search)
final discoverSearchProvider = FutureProvider<List<SearchResult>>((ref) async {
  final query = ref.watch(debouncedSearchQueryProvider);
  
  if (query.trim().isEmpty) {
    return [];
  }
  
  final repository = ref.read(searchRepositoryProvider);
  return repository.searchCatalog(query);
});
```

**States:**
- `AsyncValue<List<SearchResult>>` → Loading, data, or error
- Empty list when query is empty
- Maximum 20 results returned

### Library Search Providers

```dart
// Library search results (local tracked titles)
final librarySearchProvider = Provider<List<LibraryTitle>>((ref) {
  final query = ref.watch(searchQueryProvider).trim().toLowerCase();
  
  if (query.isEmpty) {
    return [];
  }
  
  final allTitles = ref.watch(libraryTitlesProvider).value ?? [];
  
  // Filter by search query
  return allTitles.where((title) {
    return title.name.toLowerCase().contains(query);
  }).toList();
});
```

**States:**
- Computed provider (synchronous filtering)
- Returns filtered subset of user's tracked titles
- Respects existing status/content type filters

### Search Behavior Providers

```dart
// Clear search action
final clearSearchProvider = Provider<void Function()>((ref) {
  return () {
    ref.read(searchQueryProvider.notifier).state = '';
  };
});

// Submit search action (keyboard submit)
final submitSearchProvider = Provider<void Function(String)>((ref) {
  return (query) {
    ref.read(searchQueryProvider.notifier).state = query;
    // Optionally track analytics
  };
});
```

---

## 7. Component Specifications

### SearchBar Widget

**Purpose:**  
Reusable search input component for Discover and Library screens.

**Props:**
```dart
class SearchBar extends ConsumerStatefulWidget {
  const SearchBar({
    super.key,
    required this.onChanged,
    this.placeholder = "Search titles...",
    this.autofocus = false,
  });

  final ValueChanged<String> onChanged;
  final String placeholder;
  final bool autofocus;
}
```

**Behavior:**
- Updates `searchQueryProvider` on text change
- Shows clear button (X) when text is present
- Focus state changes background and border
- Keyboard submit triggers search (no need to tap outside)
- Tapping clear button resets input and dismisses results

**Layout:**
```
┌─────────────────────────────────────┐
│  🔍  Search titles...            ❌  │  ← 48px height
└─────────────────────────────────────┘
   ↑                              ↑
 Search icon               Clear button
 (always visible)         (when text present)
```

### SearchResultItem Widget

**Purpose:**  
List item displaying a single search result with poster thumbnail.

**Props:**
```dart
class SearchResultItem extends StatelessWidget {
  const SearchResultItem({
    super.key,
    required this.result,
    required this.onTap,
  });

  final SearchResult result;
  final VoidCallback onTap;
}
```

**Layout:**
```
┌─────────────────────────────────────────┐
│  ┌────┐  Breaking Bad                   │  ← 72px height
│  │    │  2008 • TV Series               │
│  └────┘                                 │
│  48x72px                                │
└─────────────────────────────────────────┘
   ↑      ↑              ↑
 Poster  Title        Metadata
```

**Tap Behavior:**
- Opens `TitleDetailSheet` for the selected title
- Passes TMDB ID to detail view
- Keeps search results visible (user can back out to results)

### EmptyResults Widget

**Purpose:**  
Display when search query returns no results.

**Props:**
```dart
class EmptyResults extends StatelessWidget {
  const EmptyResults({
    super.key,
    required this.query,
  });

  final String query;
}
```

**Layout:**
```
        ┌─────────────────────┐
        │                     │
        │        🔍           │  ← 48px icon
        │                     │
        │  No results for     │
        │   "[query]"         │
        │                     │
        │  Try a different    │
        │  search or ask Milo │
        │                     │
        └─────────────────────┘
```

### SearchOverlay Component

**Purpose:**  
Container that replaces screen content when search is active.

**Props:**
```dart
class SearchOverlay extends ConsumerWidget {
  const SearchOverlay({
    super.key,
    required this.results,
  });

  final AsyncValue<List<SearchResult>> results;
}
```

**States:**
- **Loading:** Show shimmer skeleton (3 placeholder rows)
- **Data (empty):** Show `EmptyResults` widget
- **Data (results):** Show `ListView` of `SearchResultItem`s
- **Error:** Show error message with retry button

---

## 8. Integration with Discover & Library

### Discover Screen Integration

**Placement:**
- Search bar appears **below top bar**, **above carousels**
- Position: Sticky (stays at top when scrolling)

**Implementation:**
```dart
// In DiscoverScreen
CustomScrollView(
  slivers: [
    // Search bar (sticky)
    SliverPersistentHeader(
      pinned: true,
      delegate: SearchBarHeaderDelegate(),
    ),
    
    // Conditional content (search results OR carousels)
    if (isSearchActive)
      SliverFillRemaining(
        child: SearchOverlay(results: discoverSearchResults),
      )
    else
      ...discoverSections, // Normal carousel sections
  ],
)
```

**Behavior:**
- Typing in search bar hides carousels
- Clearing search restores carousels
- Scroll position resets when toggling between search and browse

### Library Screen Integration

**Placement:**
- Search bar appears **below top bar**, **above filter chips**
- Position: Sticky (stays at top when scrolling)

**Implementation:**
```dart
// In LibraryScreen
Column(
  children: [
    // Search bar (sticky)
    SearchBar(onChanged: (query) {
      ref.read(searchQueryProvider.notifier).state = query;
    }),
    
    // Filter chips (hidden when searching)
    if (!isSearchActive)
      StatusFilterTabs(),
    
    // Content (search results OR grid)
    Expanded(
      child: isSearchActive
        ? SearchOverlay(results: librarySearchResults)
        : LibraryGrid(titles: filteredLibraryTitles),
    ),
  ],
)
```

**Behavior:**
- Typing in search bar hides filter chips and grid
- Search results respect active filters (if any)
- Clearing search restores filter chips and grid

---

## 9. Technical Considerations

### Debouncing

To avoid excessive API calls (Discover) or UI updates (Library), search input is debounced:

**Implementation:**
```dart
// Use Timer to debounce search input
Timer? _debounceTimer;

void _onSearchChanged(String query) {
  _debounceTimer?.cancel();
  _debounceTimer = Timer(const Duration(milliseconds: 300), () {
    ref.read(searchQueryProvider.notifier).state = query;
  });
}

@override
void dispose() {
  _debounceTimer?.cancel();
  super.dispose();
}
```

**Delay:** 300ms (balances responsiveness vs. API efficiency)

### TMDB Search API

**Endpoint:** `GET /search/multi`

**Parameters:**
- `query` — Search term (required)
- `page` — Results page (default: 1)
- `include_adult` — Include adult content (default: false)

**Response:**
```json
{
  "results": [
    {
      "id": 1396,
      "media_type": "tv",
      "name": "Breaking Bad",
      "title": null,
      "poster_path": "/ggFHVNu6YYI5L9pCfOacjizRGt.jpg",
      "first_air_date": "2008-01-20",
      "release_date": null
    }
  ]
}
```

**Handling:**
- Use `media_type` to determine if result is movie or TV
- Use `name` (TV) or `title` (movie) for display
- Use `first_air_date` (TV) or `release_date` (movie) for year

### Local Search (Library)

**Approach:**
- Simple case-insensitive substring matching
- No fuzzy search needed for MVP
- Results are instant (no debounce required)

**Filtering:**
```dart
final filteredResults = allTitles.where((title) {
  return title.name.toLowerCase().contains(query.toLowerCase());
}).toList();
```

### Performance Optimization

**Discover Search:**
- Cache results by query (avoid duplicate API calls)
- Cancel in-flight requests when new query starts
- Limit results to 20 items (pagination not needed for MVP)

**Library Search:**
- Compute filtering in provider (reactive)
- No caching needed (local data is fast)
- Filter on every keystroke (instant feedback)

---

## 10. Design References

| Document | Section | Content |
|----------|---------|---------|
| **SCREENS.md** | Section 9 (lines 1790-1889) | Full search specifications |
| **SCREENS.md** | Section 5 | Discover Tab integration |
| **SCREENS.md** | Section 6 | Library Tab integration |
| **DESIGN.md** | All | Cinematic Noir design system |
| **02-home/README.md** | Section 4 | Shared components (SearchBar) |

---

## 11. Implementation Checklist

### Phase 1: Core Components
- [ ] Create `search_bar.dart` widget (reusable)
- [ ] Create `search_result_item.dart` widget
- [ ] Create `empty_results.dart` widget
- [ ] Create `search_overlay.dart` container

### Phase 2: Data Layer
- [ ] Define `SearchResult` model in `search_models.dart`
- [ ] Implement `SearchRepository` with TMDB integration
- [ ] Add local search logic for Library

### Phase 3: State Management
- [ ] Create `searchQueryProvider` with debouncing
- [ ] Create `discoverSearchProvider` (TMDB API)
- [ ] Create `librarySearchProvider` (local filtering)
- [ ] Create `isSearchActiveProvider` (computed state)

### Phase 4: Integration
- [ ] Add SearchBar to Discover screen (sticky header)
- [ ] Add SearchBar to Library screen (above filters)
- [ ] Wire up SearchOverlay in both screens
- [ ] Test search → results → clear flow

### Phase 5: Polish
- [ ] Add loading state (shimmer skeleton)
- [ ] Add error state with retry
- [ ] Add empty state with suggestions
- [ ] Test keyboard behavior (submit, dismiss)
- [ ] Test result tap → detail sheet flow

### Phase 6: Testing
- [ ] Unit tests for search providers
- [ ] Widget tests for SearchBar component
- [ ] Widget tests for SearchResultItem
- [ ] Integration tests for full search flow
- [ ] Test debouncing logic
- [ ] Test API error handling

---

## 12. Testing Strategy

### Unit Tests

**Search Logic:**
- Debouncing delay (300ms)
- Query trimming (ignore whitespace)
- Empty query handling (no results)

**TMDB Integration:**
- API request formatting
- Response parsing (movie vs. TV)
- Error handling (network, 404, rate limit)

**Local Search:**
- Substring matching (case-insensitive)
- Empty results handling
- Special characters in query

### Widget Tests

**SearchBar:**
- Renders with placeholder
- Shows clear button when text present
- Focus state changes background/border
- Tapping clear resets input

**SearchResultItem:**
- Displays poster, title, metadata
- Tap triggers onTap callback
- Handles missing poster (placeholder)

**EmptyResults:**
- Displays query in message
- Shows suggestion text
- Centered layout

### Integration Tests

**Full Search Flow (Discover):**
1. Tap search bar → Focus
2. Type query → Debounce delay
3. Results appear → Carousels hidden
4. Tap result → Detail sheet opens
5. Clear search → Carousels restored

**Full Search Flow (Library):**
1. Tap search bar → Focus
2. Type query → Instant results
3. Tap result → Detail sheet opens
4. Clear search → Grid restored

**Test files location:**
```
test/features/search/
├── presentation/
│   └── search_overlay_test.dart
├── widgets/
│   ├── search_bar_test.dart
│   ├── search_result_item_test.dart
│   └── empty_results_test.dart
├── domain/
│   └── search_models_test.dart
└── data/
    └── search_repository_test.dart
```

---

## 13. Future Enhancements

**Post-MVP:**
- [ ] Search history (recent searches)
- [ ] Search suggestions (autocomplete)
- [ ] Voice search integration
- [ ] Fuzzy matching (typo tolerance)
- [ ] Filter search by type (Movies only, TV only)
- [ ] Filter search by year/genre
- [ ] Search result pagination (load more)
- [ ] Search analytics (track popular queries)
- [ ] "Ask Milo about this" quick action in results
- [ ] Keyboard shortcuts (focus search bar)

---

## 14. Related Documentation

| Document | Purpose |
|----------|---------|
| `SCREENS.md` (Section 9) | Full search specifications |
| `DESIGN.md` | Cinematic Noir design system |
| `02-home/DISCOVER_SCREEN.md` | Discover integration context |
| `02-home/LIBRARY_SCREEN.md` | Library integration context |
| `MOBILE.md` | Implementation patterns |

---

**Next Steps:**

1. **Build SearchBar component** — Reusable widget with focus states
2. **Implement SearchRepository** — TMDB API integration
3. **Add search providers** — Debounced query + results state
4. **Integrate into Discover** — Sticky header + overlay
5. **Integrate into Library** — Local filtering logic
6. **Test thoroughly** — Debouncing, API calls, UI transitions

---

*This README provides a comprehensive overview of the search functionality. Refer to `SCREENS.md` Section 9 for detailed UI specifications and interaction patterns.*
