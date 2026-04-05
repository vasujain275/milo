# 02-Home: Main App Dashboard & Tab Navigation

**Version:** 0.1 (MVP)  
**Status:** Not Implemented  
**Last Updated:** April 2026

---

## 1. Overview

The home/dashboard area comprises the 4-tab main app structure that users access after completing onboarding. This is where users spend the majority of their time interacting with Milo.

**The 4-Tab Structure:**

1. **Discover Tab** (Index 0) — Curated recommendations in Milo-narrated carousels
2. **Chat Tab** (Index 1) — Primary conversational interface with Milo *(Default home screen)*
3. **Library Tab** (Index 2) — User's watch history and tracked titles
4. **Profile Tab** (Index 3) — User settings, taste memory, and provider connections

**Shared Chrome:**
- All tabs share the **MiloTopBar** (wordmark + connection status dot)
- All tabs share the **Bottom Navigation Bar** (glassmorphic 4-tab nav)
- Each tab maintains independent scroll position and state

**Default Tab:**  
**Chat (Index 1)** is the home screen — users land here after onboarding and when opening the app.

---

## 2. Implementation Status

| Screen | Status | Notes |
|--------|--------|-------|
| **Main Shell** | ❌ Not implemented | See `00-layout/MAIN_SHELL.md` for full spec |
| **Chat Tab** | ❌ Not implemented | Primary Milo conversation interface |
| **Discover Tab** | ❌ Not implemented | Curated carousels with Milo narration |
| **Library Tab** | ❌ Not implemented | Watch history grid with filters |
| **Profile Tab** | ❌ Not implemented | Settings & provider management |
| **Title Detail Sheet** | ❌ Not implemented | Bottom sheet modal (peek + expand) |
| **Search (Discover/Library)** | ❌ Not implemented | Inline search with results list |

**Current State:**
- Only a placeholder `DashboardScreen` exists at `app/lib/features/dashboard/presentation/dashboard_screen.dart`
- No tab navigation implemented
- No shared chrome (top bar, bottom nav) implemented
- No feature-specific screens exist

---

## 3. File Structure (Target)

The home area is organized by feature, with each tab having its own module:

```
app/lib/features/
├── chat/                           # Chat Tab (Default home)
│   ├── presentation/
│   │   └── chat_screen.dart            # Main chat interface
│   ├── widgets/
│   │   ├── message_bubble.dart         # User & assistant message bubbles
│   │   ├── recommendation_card.dart    # Inline title recommendations
│   │   ├── graph_snippet.dart          # Knowledge graph context cards
│   │   └── chat_input_bar.dart         # Bottom text input + send button
│   ├── domain/
│   │   └── message_models.dart         # Message, RecommendationCard models
│   └── data/
│       └── chat_repository.dart        # SSE streaming, message persistence
│
├── discover/                       # Discover Tab
│   ├── presentation/
│   │   └── discover_screen.dart        # Main discover interface
│   ├── widgets/
│   │   ├── milo_section.dart           # Narrated section header + carousel
│   │   ├── title_carousel.dart         # Horizontal scrolling title row
│   │   └── title_card.dart             # Reusable poster card (128px × 192px)
│   └── data/
│       └── discover_repository.dart    # Fetch curated sections
│
├── library/                        # Library Tab
│   ├── presentation/
│   │   └── library_screen.dart         # Main library interface
│   ├── widgets/
│   │   ├── status_filter_tabs.dart     # Watching/Completed/Plan to Watch chips
│   │   ├── content_type_toggle.dart    # All/Anime/Western segmented control
│   │   └── library_title_card.dart     # Card with status badge + progress bar
│   └── data/
│       └── library_repository.dart     # User's tracked titles + filtering
│
├── profile/                        # Profile Tab
│   ├── presentation/
│   │   └── profile_screen.dart         # Main profile interface
│   └── widgets/
│       ├── user_header.dart            # Avatar + name section
│       ├── taste_memory_section.dart   # What Milo knows about user
│       └── connected_providers_section.dart # AniList/Trakt status
│
├── title_detail/                   # Title Detail Modals
│   ├── presentation/
│   │   └── title_detail_sheet.dart     # Bottom sheet (peek + expand)
│   └── widgets/
│       ├── title_header.dart           # Poster + metadata + synopsis
│       ├── action_buttons.dart         # Ask Milo, Add to List, Share
│       └── related_titles_carousel.dart # Similar titles horizontal scroll
│
└── search/                         # Search (Discover & Library)
    ├── presentation/
    │   └── search_results_screen.dart  # Inline results overlay
    └── widgets/
        ├── search_bar.dart             # Sticky search input
        └── search_result_item.dart     # Result row (poster + title + meta)
```

**Shared components** (used across multiple tabs):
```
app/lib/shared/widgets/
├── title_card.dart                 # Base title card (used in Discover, Library, Chat)
├── search_bar.dart                 # Reusable search input (Discover, Library)
└── pull_to_refresh_wrapper.dart    # Consistent refresh behavior
```

**Layout components** (global chrome):
```
app/lib/features/layout/
├── presentation/
│   └── main_shell.dart             # StatefulShellRoute container
├── widgets/
│   ├── milo_top_bar.dart           # Wordmark + connection dot
│   └── bottom_nav_bar.dart         # 4-tab glassmorphic navigation
```

---

## 4. Shared Components Needed

These components are reusable across multiple tabs and should be built once:

### TitleCard (Base Component)

**Usage:** Discover, Library, Chat recommendations, Related titles

**Specifications:**
- **Width:** Configurable (128px in Discover, calculated in Library grid)
- **Aspect Ratio:** 2:3 (poster)
- **Corner Radius:** 12px
- **Structure:**
  - Poster image (full bleed)
  - Gradient scrim (bottom 40%, black @ 80% → transparent)
  - Title text (bottom-left, 8px padding, Inter SemiBold 12px)
- **Tap behavior:** Opens `TitleDetailSheet`

**Variants:**
- **DiscoverTitleCard** — No additional metadata, just poster + title
- **LibraryTitleCard** — Adds status badge (top-left) + progress bar (bottom)
- **RecommendationCard** — Horizontal layout with rationale text

### SearchBar Component

**Usage:** Discover, Library

**Specifications:**
- **Height:** 48px
- **Background:** `surfaceContainerHigh` (`#262626`)
- **Corner Radius:** 24px
- **Padding:** 16px horizontal
- **Contents:**
  - Search icon (left, `onSurfaceVariant` @ 50%, 20px)
  - Placeholder: "Search titles..." (Inter Regular 15px)
  - Clear button (right, X icon, appears when text present)
- **Focus state:**
  - Border: `primary` @ 60%, 1.5px
  - Background: `surfaceContainerHighest`
- **Behavior:** Opens inline search results overlay

### PullToRefreshWrapper

**Usage:** Discover, Library, Chat

**Specifications:**
- Wraps scrollable content
- iOS-style bounce overscroll
- `primary` color refresh indicator
- Triggers data refresh on pull

---

## 5. Design Tokens

All screens follow the **Cinematic Noir** design system. Key tokens from `DESIGN.md`:

### Colors (from `MiloColors`)

| Token | Hex | Usage in Home Screens |
|-------|-----|------------------------|
| `surface` | `#0E0E0E` | Screen background (The Void) |
| `surfaceContainerLow` | `#131313` | Section backgrounds, bottom nav backdrop |
| `surfaceContainerHigh` | `#262626` | Message bubbles (assistant), cards, input fields |
| `surfaceContainerHighest` | `#2E2E2E` | Elevated modals, title detail sheet |
| `primary` | `#84ADFF` | Active nav icon, progress bars, CTAs, user message bubbles |
| `primaryDim` | `#0070EA` | Button gradients, glow effects |
| `onSurface` | `#FFFFFF` | Primary text, titles |
| `onSurfaceVariant` | `#ADAAAA` | Metadata, timestamps, secondary text |
| `outlineVariant` | `#2A2A2A` | Ghost borders (at 15% opacity) |

### Typography

| Element | Font | Weight | Size | Usage |
|---------|------|--------|------|-------|
| **Milo Wordmark (Top Bar)** | Manrope | Bold (700) | 22px | Top bar centered |
| **Section Headers (Discover)** | Inter | Medium (500) | 16px | Milo narration |
| **Chat Messages** | Inter | Regular (400) | 15px | All message text |
| **Title Text (Cards)** | Inter | SemiBold (600) | 12-15px | Title names |
| **Metadata** | Inter | Regular (400) | 12-13px | Year, type, episodes |
| **Button Labels** | Inter | Medium (500) | 14px | CTAs, filter chips |

### Spacing & Layout

| Element | Value | Usage |
|---------|-------|-------|
| **Screen Padding (Horizontal)** | 16px | Standard content inset |
| **Section Spacing (Vertical)** | 24px | Between Discover sections |
| **Message Bubble Spacing** | 8px | Between chat messages |
| **Card Gap (Grid)** | 12px | Library grid spacing |
| **Card Corner Radius** | 12px | All title cards, modals |
| **Message Bubble Radius** | 18px | Chat message bubbles |
| **Bottom Nav Height** | 72px | (excluding safe area) |
| **Top Bar Height** | 56px | (excluding safe area) |

### Special Effects

**Glassmorphism (Bottom Nav):**
- Background: `surfaceContainerLow` @ 70% opacity
- Backdrop Blur: 18px
- Border: `outlineVariant` @ 12% opacity (top edge only)

**Message Bubble Shadows:**
- None (flat design per "No-Line" rule)
- Depth via tonal layering only

**Card Scrims (Discover/Library):**
- Gradient: Black @ 80% (bottom) → transparent (40% up)
- Height: 40% of card height

**Active Nav Indicator:**
- Shape: Pill (rounded rectangle)
- Background: `primary` @ 18% opacity
- Corner Radius: 20px
- Size: Icon + 28px horizontal padding, icon + 8px vertical

---

## 6. State Management

All home screens use **Riverpod** for state management. Key providers needed:

### Chat Providers

```dart
// Chat messages (persistent + streaming)
final chatMessagesProvider = StateNotifierProvider<ChatNotifier, List<Message>>(...);

// Current streaming message (SSE)
final streamingMessageProvider = StateProvider<Message?>(...);

// Chat input text
final chatInputProvider = StateProvider<String>(...);

// Send message action
final sendMessageProvider = Provider<Future<void> Function(String)>(...);
```

**States:**
- `List<Message>` → Display all messages in chat list
- `Message?` (streaming) → Show typing indicator + partial content
- `String` → Input field state

### Discover Providers

```dart
// Curated sections (3-5 sections)
final discoverSectionsProvider = FutureProvider<List<DiscoverSection>>(...);

// Refresh trigger
final discoverRefreshProvider = StateProvider<int>(...);
```

**States:**
- `AsyncValue<List<DiscoverSection>>` → Loading, data, or error state
- Manual refresh via incrementing `discoverRefreshProvider`

### Library Providers

```dart
// User's tracked titles
final libraryTitlesProvider = FutureProvider<List<LibraryTitle>>(...);

// Active filters
final libraryStatusFilterProvider = StateProvider<LibraryStatus>(...); // All, Watching, etc.
final libraryContentTypeProvider = StateProvider<ContentType>(...); // All, Anime, Western

// Filtered titles (computed)
final filteredLibraryTitlesProvider = Provider<List<LibraryTitle>>((ref) {
  final titles = ref.watch(libraryTitlesProvider).value ?? [];
  final statusFilter = ref.watch(libraryStatusFilterProvider);
  final typeFilter = ref.watch(libraryContentTypeProvider);
  
  // Apply filters and return
  return titles.where((title) => /* filter logic */).toList();
});
```

**States:**
- `LibraryStatus` → Enum: `all`, `watching`, `completed`, `planToWatch`, `onHold`, `dropped`
- `ContentType` → Enum: `all`, `anime`, `western`

### Profile Providers

```dart
// User data
final userProfileProvider = FutureProvider<UserProfile>(...);

// Taste memory (what Milo knows)
final tasteMemoryProvider = FutureProvider<TasteMemory>(...);

// Connected providers (AniList, Trakt)
final connectedProvidersProvider = StateNotifierProvider<ConnectedProvidersNotifier, List<Provider>>(...);
```

**States:**
- `UserProfile` → Avatar, name, email, preferences
- `TasteMemory` → Categories (genres, themes, pacing, creators, dislikes)
- `List<Provider>` → Connection status for each provider

### Tab State (Navigation)

```dart
// Active tab index
final activeTabProvider = StateProvider<int>((ref) => 1); // Default to Chat (index 1)

// Tab scroll positions (preserve on switch)
final tabScrollControllers = Provider<Map<int, ScrollController>>(...);
```

---

## 7. Navigation

The home area uses **StatefulShellRoute** (go_router) to manage tab navigation with state persistence.

### Route Configuration

```dart
// In app/lib/app/router/routes.dart
StatefulShellRoute.indexedStack(
  builder: (context, state, navigationShell) {
    return MainShell(navigationShell: navigationShell);
  },
  branches: [
    // Branch 0: Discover
    StatefulShellBranch(
      routes: [
        GoRoute(
          path: '/discover',
          name: 'discover',
          pageBuilder: (context, state) => const NoTransitionPage(
            child: DiscoverScreen(),
          ),
        ),
      ],
    ),
    
    // Branch 1: Chat (Default)
    StatefulShellBranch(
      routes: [
        GoRoute(
          path: '/chat',
          name: 'chat',
          pageBuilder: (context, state) => const NoTransitionPage(
            child: ChatScreen(),
          ),
        ),
      ],
    ),
    
    // Branch 2: Library
    StatefulShellBranch(
      routes: [
        GoRoute(
          path: '/library',
          name: 'library',
          pageBuilder: (context, state) => const NoTransitionPage(
            child: LibraryScreen(),
          ),
        ),
      ],
    ),
    
    // Branch 3: Profile
    StatefulShellBranch(
      routes: [
        GoRoute(
          path: '/profile',
          name: 'profile',
          pageBuilder: (context, state) => const NoTransitionPage(
            child: ProfileScreen(),
          ),
        ),
      ],
    ),
  ],
),
```

### Deep Link Mapping

| URI Pattern | Destination | Behavior |
|-------------|-------------|----------|
| `milo://discover` | Discover Tab | Switch to tab 0 |
| `milo://chat` | Chat Tab | Switch to tab 1 (default) |
| `milo://library` | Library Tab | Switch to tab 2 |
| `milo://profile` | Profile Tab | Switch to tab 3 |
| `milo://title/{id}` | Title Detail Sheet | Open modal over current tab |
| `milo://chat?message={text}` | Chat Tab with pre-filled message | Switch to chat + populate input |

### Tab Switching Behavior

| Action | Behavior |
|--------|----------|
| **Tap inactive tab** | Switch to tab, restore scroll position |
| **Tap active tab** | Scroll to top of current tab |
| **System back button** | Exit app (or close modal if open) |
| **App launch (authenticated)** | Navigate to `/chat` (default tab) |

### State Persistence

**Per-tab state:**
- Scroll position maintained via `IndexedStack` (no disposal on switch)
- Providers scoped to tab lifecycle
- Search state cleared on tab switch

**Modal state:**
- Title detail sheets appear over current tab
- Closing modal returns to tab in same state

---

## 8. Screen-Specific Notes

### Chat Tab

**Key features:**
- Reverse scroll (newest messages at bottom)
- Auto-scroll on new message (unless user scrolled up)
- "New message" floating indicator when scrolled up
- SSE streaming with word-level batching (50-100ms updates)
- Blinking cursor during streaming
- Recommendation cards + graph snippets inline in messages

**Technical considerations:**
- Use `ListView.builder` with `reverse: true`
- Implement SSE client with reconnection logic (exponential backoff: 1s, 2s, 4s, 8s, max 15s)
- Use `Last-Event-ID` header for resumable streams
- Handle keyboard appearing (scroll to show latest message)

### Discover Tab

**Key features:**
- 3-5 finite sections (no infinite scroll)
- Milo-narrated section headers (personalized explanations)
- Horizontal carousels (5-10 titles per section)
- Manual refresh button at bottom
- Pull-to-refresh support

**Technical considerations:**
- Use `CustomScrollView` with `SliverList`
- Each section is a horizontal `ListView` inside a sliver
- Refresh replaces all sections atomically

### Library Tab

**Key features:**
- 3-column grid layout
- Status filter chips (All, Watching, Completed, Plan to Watch, On Hold, Dropped)
- Content type toggle (All, Anime, Western)
- Status badges on cards (top-left corner)
- Progress bars for "Watching" status (bottom of poster)
- Search bar (sticky at top)

**Technical considerations:**
- Use `GridView.builder` with 3 columns
- Filter logic in computed provider (reactive filtering)
- Preserve filter state on tab switch

### Profile Tab

**Key features:**
- User header (avatar + name + email)
- Taste memory section (category cards with chips)
- Connected providers section (AniList, Trakt status)
- Account section (Settings, Help, About, Sign Out)

**Technical considerations:**
- Scrollable column layout
- Provider connection triggers OAuth flow
- Sign out shows confirmation dialog

---

## 9. Design References

| Document | Section | Content |
|----------|---------|---------|
| **SCREENS.md** | Section 3 | Main Tab Navigation overview |
| **SCREENS.md** | Section 4 | Chat Tab full specification |
| **SCREENS.md** | Section 5 | Discover Tab full specification |
| **SCREENS.md** | Section 6 | Library Tab full specification |
| **SCREENS.md** | Section 7 | Profile Tab full specification |
| **DESIGN.md** | All | Cinematic Noir design system |
| **00-layout/MAIN_SHELL.md** | All | StatefulShellRoute implementation |
| **00-layout/TOP_BAR.md** | All | MiloTopBar specifications |
| **00-layout/BOTTOM_NAV.md** | All | Bottom navigation bar specifications |

---

## 10. Implementation Checklist

### Phase 1: Foundation (Main Shell)
- [ ] Implement `MainShell` with `StatefulShellRoute`
- [ ] Create `MiloTopBar` widget
- [ ] Create `BottomNavBar` widget with glassmorphism
- [ ] Set up tab navigation with state persistence
- [ ] Configure deep linking

### Phase 2: Chat Tab (Default Home)
- [ ] Create `ChatScreen` layout
- [ ] Implement message list (reverse scroll)
- [ ] Build `MessageBubble` widget (user + assistant variants)
- [ ] Build `RecommendationCard` widget
- [ ] Build `GraphSnippet` widget
- [ ] Create `ChatInputBar` with send button
- [ ] Implement SSE streaming client
- [ ] Add auto-scroll logic + "New message" indicator
- [ ] Set up chat providers (messages, streaming, input)

### Phase 3: Discover Tab
- [ ] Create `DiscoverScreen` layout
- [ ] Build `MiloSection` widget (header + carousel)
- [ ] Build `TitleCarousel` horizontal scroll
- [ ] Implement `TitleCard` base component
- [ ] Add pull-to-refresh
- [ ] Add manual refresh button
- [ ] Set up discover providers (sections, refresh)

### Phase 4: Library Tab
- [ ] Create `LibraryScreen` layout
- [ ] Build `StatusFilterTabs` widget
- [ ] Build `ContentTypeToggle` widget
- [ ] Build `LibraryTitleCard` (with status badge + progress)
- [ ] Implement 3-column grid layout
- [ ] Add filtering logic (status + content type)
- [ ] Set up library providers (titles, filters)

### Phase 5: Profile Tab
- [ ] Create `ProfileScreen` layout
- [ ] Build `UserHeader` widget
- [ ] Build `TasteMemorySection` (category cards + chips)
- [ ] Build `ConnectedProvidersSection` (AniList, Trakt)
- [ ] Add account section (Settings, Help, About, Sign Out)
- [ ] Set up profile providers (user, taste memory, providers)

### Phase 6: Supporting Screens
- [ ] Implement `TitleDetailSheet` (bottom sheet peek + expand)
- [ ] Build title detail header (poster + metadata + synopsis)
- [ ] Build action buttons (Ask Milo, Add to List, Share)
- [ ] Add related titles carousel
- [ ] Implement search functionality (Discover + Library)
- [ ] Build `SearchBar` component
- [ ] Build `SearchResultItem` widget

### Phase 7: Testing & Polish
- [ ] Add unit tests for providers
- [ ] Add widget tests for each tab
- [ ] Test tab switching + state persistence
- [ ] Test deep linking
- [ ] Test SSE streaming + reconnection
- [ ] Accessibility review (tap targets, labels)
- [ ] Performance optimization (lazy loading, caching)

---

## 11. Testing Strategy

### Unit Tests

**Chat:**
- SSE streaming logic (reconnection, backoff)
- Message list ordering
- Auto-scroll conditions

**Library:**
- Filter logic (status + content type combinations)
- Grid layout calculations

**Discover:**
- Refresh logic
- Section data parsing

**Profile:**
- Provider connection state
- Sign out confirmation flow

### Widget Tests

**Each tab screen:**
- Renders correctly with mock data
- Handles loading state
- Handles error state
- Handles empty state

**Shared components:**
- `TitleCard` tap opens detail sheet
- `SearchBar` focus state
- `BottomNavBar` active indicator

### Integration Tests

**Full navigation flow:**
- Launch → Chat Tab (default)
- Switch between all tabs
- Scroll position preserved on switch
- Deep link navigation

**Chat flow:**
- Send message → Streaming response → Card appears
- Auto-scroll on new message
- "New message" indicator when scrolled up

**Test files location:**
```
test/features/
├── chat/
│   ├── presentation/chat_screen_test.dart
│   ├── widgets/message_bubble_test.dart
│   └── data/chat_repository_test.dart
├── discover/
│   ├── presentation/discover_screen_test.dart
│   └── widgets/title_carousel_test.dart
├── library/
│   ├── presentation/library_screen_test.dart
│   └── widgets/library_title_card_test.dart
└── profile/
    └── presentation/profile_screen_test.dart
```

---

## 12. Future Enhancements

**Post-MVP:**
- [ ] Chat message search/filtering
- [ ] Discover section customization (hide/reorder)
- [ ] Library sorting options (recent, alphabetical, rating)
- [ ] Profile taste memory editing (remove preferences)
- [ ] Offline support (cached messages, titles)
- [ ] Push notifications (new recommendations)
- [ ] Share conversation snippets
- [ ] Export library data
- [ ] Dark/light theme toggle (if expanding beyond Cinematic Noir)

---

## 13. Related Documentation

| Document | Purpose |
|----------|---------|
| `SCREENS.md` (Sections 3-7) | Full specifications for all home screens |
| `DESIGN.md` | Cinematic Noir design system |
| `00-layout/README.md` | Global chrome (top bar, bottom nav, main shell) |
| `01-onboarding/README.md` | Pre-home onboarding flow |
| `MOBILE.md` | Implementation patterns and best practices |

---

**Next Steps:**

1. **Start with Phase 1** (Main Shell) — See `00-layout/MAIN_SHELL.md` for implementation guide
2. **Implement Chat Tab** (Phase 2) — Default home screen, highest priority
3. **Build shared components** (`TitleCard`, `SearchBar`) — Reusable across tabs
4. **Add remaining tabs** (Phases 3-5) — Discover, Library, Profile
5. **Wire up data layer** — Riverpod providers + repositories
6. **Test thoroughly** — Navigation, state persistence, streaming

---

*This README provides a comprehensive overview of the home/dashboard area. Refer to `SCREENS.md` sections 3-7 for detailed specifications of each screen component.*
