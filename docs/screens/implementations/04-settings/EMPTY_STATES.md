# Empty States Implementation

**Component:** `MiloEmptyState`  
**Location:** `lib/core/widgets/milo_empty_state.dart`

---

## Design Specification Reference

See [SCREENS.md Section 11: Empty States](../../SCREENS.md#11-empty-states)

---

## Visual Specification

```
┌─────────────────────────────────────────────────────────────┐
│                                                             │
│                                                             │
│                          ◇                                  │
│                       (48px icon)                           │
│                  on-surface-variant @ 30%                   │
│                                                             │
│                        ↓ 16px                               │
│                                                             │
│                 "I'm still learning your                    │
│              taste. Let's chat first, and                   │
│              I'll start curating recommen-                  │
│                dations just for you."                       │
│                                                             │
│              Inter Regular 16px, on-surface-variant         │
│                     Max width: 280px                        │
│                                                             │
│                        ↓ 24px                               │
│                                                             │
│                 ┌──────────────────┐                        │
│                 │  Start a conver- │                        │
│                 │      sation      │                        │
│                 └──────────────────┘                        │
│                   TextButton (optional)                     │
│                                                             │
│                    Centered in container                    │
└─────────────────────────────────────────────────────────────┘
```

---

## Product Philosophy

Per the product spec:

> **Milo speaks first—empty states should feel like Milo talking, not generic placeholders.**

Every empty state is an opportunity for Milo to guide the user naturally, not show generic "no data" messages. The tone is conversational, helpful, and anticipates user needs.

| Principle | Implementation |
|-----------|----------------|
| **Conversational** | Messages use "I" (Milo's voice), never system-speak |
| **Guidance** | Always suggest next action, not just state the problem |
| **Contextual** | Different message for each scenario, not one-size-fits-all |
| **Visual Hierarchy** | Icon (optional) → Message (required) → Action (optional) |

---

## Component Structure

```
MiloEmptyState
└── Center
    └── ConstrainedBox (max width 320px, includes padding)
        └── Padding (20px horizontal)
            └── Column (mainAxisSize: min, center-aligned)
                ├── Icon (optional, 48px @ 30% opacity)
                ├── SizedBox (16px)
                ├── Text (message, max 280px)
                ├── SizedBox (24px, only if action exists)
                └── TextButton (action, optional)
```

---

## Implementation Details

### 1. Main Widget — `MiloEmptyState`

```dart
import 'package:flutter/material.dart';

/// Empty state component that displays Milo's voice.
/// 
/// Per product spec: "Milo speaks first—empty states should feel like
/// Milo talking, not generic placeholders."
/// 
/// Features:
/// - Optional icon (48px @ 30% opacity)
/// - Centered message text (max 280px width)
/// - Optional action button
/// - Centered in available space
class MiloEmptyState extends StatelessWidget {
  const MiloEmptyState({
    super.key,
    this.icon,
    required this.message,
    this.actionLabel,
    this.onAction,
  }) : assert(
          (actionLabel == null && onAction == null) ||
          (actionLabel != null && onAction != null),
          'actionLabel and onAction must both be null or both be non-null',
        );

  /// Optional icon displayed above message (48px)
  final IconData? icon;
  
  /// Message text in Milo's voice
  final String message;
  
  /// Optional action button label
  final String? actionLabel;
  
  /// Callback when action button is tapped
  final VoidCallback? onAction;

  /// Icon size per spec
  static const double iconSize = 48.0;
  
  /// Spacing between icon and message
  static const double iconMessageSpacing = 16.0;
  
  /// Spacing between message and action
  static const double messageActionSpacing = 24.0;
  
  /// Maximum message text width
  static const double maxMessageWidth = 280.0;
  
  /// Container max width (includes horizontal padding)
  static const double maxContainerWidth = 320.0;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: maxContainerWidth),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 20),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.center,
            children: [
              // Icon (optional)
              if (icon != null) ...[
                Icon(
                  icon,
                  size: iconSize,
                  color: MiloColors.onSurfaceVariant.withOpacity(0.30),
                ),
                const SizedBox(height: iconMessageSpacing),
              ],
              
              // Message
              ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: maxMessageWidth),
                child: Text(
                  message,
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 16,
                    fontWeight: FontWeight.w400,
                    color: MiloColors.onSurfaceVariant,
                    height: 1.5, // 24px line height
                  ),
                ),
              ),
              
              // Action button (optional)
              if (actionLabel != null && onAction != null) ...[
                const SizedBox(height: messageActionSpacing),
                TextButton(
                  onPressed: onAction,
                  child: Text(actionLabel!),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}
```

**Typography Specification:**

| Property | Value |
|----------|-------|
| Font Family | Inter |
| Font Weight | Regular (400) |
| Font Size | 16px |
| Line Height | 1.5 (24px) |
| Color | `on-surface-variant` (#ADAAAA) |
| Alignment | Center |
| Max Width | 280px |

**Icon Specification:**

| Property | Value |
|----------|-------|
| Size | 48px |
| Color | `on-surface-variant` @ 30% opacity |
| Position | Centered above message |
| Spacing Below | 16px |

**Action Button Specification:**

| Property | Value |
|----------|-------|
| Style | `TextButton` (Material 3) |
| Spacing Above | 24px |
| Color | `primary` (#84ADFF) |

---

### 2. Factory Constructors for Screen-Specific States

```dart
extension MiloEmptyStateFactories on MiloEmptyState {
  /// Discover screen: No recommendations yet
  static MiloEmptyState discover({
    required VoidCallback onStartConversation,
  }) {
    return MiloEmptyState(
      icon: Icons.explore,
      message: "I'm still learning your taste. Let's chat first, and I'll "
          "start curating recommendations just for you.",
      actionLabel: 'Start a conversation',
      onAction: onStartConversation,
    );
  }

  /// Library screen: No tracked titles
  static MiloEmptyState libraryEmpty({
    required VoidCallback onSearchTitles,
  }) {
    return MiloEmptyState(
      icon: Icons.menu_book,
      message: "Your library is empty. Tell me what you've been watching, "
          "or search to find something to track.",
      actionLabel: 'Search titles',
      onAction: onSearchTitles,
    );
  }

  /// Library screen: Filtered to empty
  static MiloEmptyState libraryFiltered({
    required VoidCallback onClearFilter,
  }) {
    return MiloEmptyState(
      icon: Icons.filter_alt,
      message: "Nothing matches this filter. Try 'All' to see everything "
          "you've tracked.",
      actionLabel: 'Clear filter',
      onAction: onClearFilter,
    );
  }

  /// Search screen: No results for query
  static MiloEmptyState searchNoResults({
    required String query,
    required VoidCallback onAskMilo,
  }) {
    return MiloEmptyState(
      icon: Icons.search,
      message: "No results for '$query'. Try something else, or ask me—"
          "I might know it by another name.",
      actionLabel: 'Ask Milo',
      onAction: onAskMilo,
    );
  }

  /// Taste Memory screen: New user, no data yet
  static MiloEmptyState tasteMemoryNew({
    required VoidCallback onStartChat,
  }) {
    return MiloEmptyState(
      icon: Icons.psychology,
      message: "I haven't learned much about your taste yet. The more we "
          "talk, the better I'll understand you.",
      actionLabel: "Let's chat",
      onAction: onStartChat,
    );
  }

  /// Provider sync: No history found
  static MiloEmptyState providerNoHistory({
    required String providerName,
  }) {
    return MiloEmptyState(
      icon: Icons.sync,
      message: "I connected to $providerName, but didn't find any watch "
          "history. That's okay—we can build your library together.",
      // No action button - dismiss only
    );
  }
}
```

---

## Screen-Specific Empty States

### 1. Discover (No Recommendations Yet)

**Context:** User has just signed up or hasn't chatted enough for Milo to generate recommendations.

**Specification:**

| Element | Content |
|---------|---------|
| **Icon** | `Icons.explore` (compass) |
| **Message** | "I'm still learning your taste. Let's chat first, and I'll start curating recommendations just for you." |
| **Action** | "Start a conversation" → Switch to Chat tab |

**Usage:**

```dart
// In discover_screen.dart
class DiscoverScreen extends ConsumerWidget {
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final recommendations = ref.watch(recommendationsProvider);
    
    return recommendations.when(
      data: (recs) {
        if (recs.isEmpty) {
          return MiloEmptyState.discover(
            onStartConversation: () {
              context.go('/home/chat');
            },
          );
        }
        return _DiscoverContent(recommendations: recs);
      },
      loading: () => const LoadingIndicator(),
      error: (err, stack) => ErrorView(error: err),
    );
  }
}
```

**Icon Reference:**
- Material Icon: `Icons.explore`
- Represents discovery, exploration, compass

---

### 2. Library (No Tracked Titles)

**Context:** User's library is completely empty—they haven't added any titles yet.

**Specification:**

| Element | Content |
|---------|---------|
| **Icon** | `Icons.menu_book` (book/collection) |
| **Message** | "Your library is empty. Tell me what you've been watching, or search to find something to track." |
| **Action** | "Search titles" → Focus search bar |

**Usage:**

```dart
// In library_screen.dart
class LibraryScreen extends ConsumerWidget {
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final library = ref.watch(libraryProvider);
    final searchController = ref.watch(searchControllerProvider);
    
    return library.when(
      data: (titles) {
        if (titles.isEmpty) {
          return MiloEmptyState.libraryEmpty(
            onSearchTitles: () {
              // Focus search field
              searchController.requestFocus();
            },
          );
        }
        return _LibraryContent(titles: titles);
      },
      loading: () => const LoadingIndicator(),
      error: (err, stack) => ErrorView(error: err),
    );
  }
}
```

**Icon Reference:**
- Material Icon: `Icons.menu_book`
- Represents library, collection, books

---

### 3. Library (Filtered to Empty)

**Context:** User applied a filter (e.g., "Watching", "Completed") that returned no results.

**Specification:**

| Element | Content |
|---------|---------|
| **Icon** | `Icons.filter_alt` (filter) |
| **Message** | "Nothing matches this filter. Try 'All' to see everything you've tracked." |
| **Action** | "Clear filter" → Reset to "All" |

**Usage:**

```dart
// In library_screen.dart with filter state
class LibraryScreen extends ConsumerWidget {
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final filteredTitles = ref.watch(filteredLibraryProvider);
    final filterNotifier = ref.read(libraryFilterProvider.notifier);
    
    return filteredTitles.when(
      data: (titles) {
        if (titles.isEmpty) {
          return MiloEmptyState.libraryFiltered(
            onClearFilter: () {
              filterNotifier.resetToAll();
            },
          );
        }
        return _LibraryContent(titles: titles);
      },
      loading: () => const LoadingIndicator(),
      error: (err, stack) => ErrorView(error: err),
    );
  }
}
```

**Icon Reference:**
- Material Icon: `Icons.filter_alt`
- Represents filtering, refining

---

### 4. Search (No Results)

**Context:** User searched for a title and got zero results.

**Specification:**

| Element | Content |
|---------|---------|
| **Icon** | `Icons.search` |
| **Message** | "No results for '[query]'. Try something else, or ask me—I might know it by another name." |
| **Action** | "Ask Milo" → Open chat with "What is [query]?" |

**Usage:**

```dart
// In search_screen.dart
class SearchScreen extends ConsumerWidget {
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final searchQuery = ref.watch(searchQueryProvider);
    final searchResults = ref.watch(searchResultsProvider(searchQuery));
    
    return searchResults.when(
      data: (results) {
        if (results.isEmpty && searchQuery.isNotEmpty) {
          return MiloEmptyState.searchNoResults(
            query: searchQuery,
            onAskMilo: () {
              // Navigate to chat with pre-filled query
              context.go('/home/chat', extra: {
                'initialMessage': 'What is "$searchQuery"?',
              });
            },
          );
        }
        return _SearchResults(results: results);
      },
      loading: () => const LoadingIndicator(),
      error: (err, stack) => ErrorView(error: err),
    );
  }
}
```

**Dynamic Message:** The message includes the user's query. Ensure query is properly escaped/sanitized:

```dart
message: "No results for '${query.replaceAll("'", "\\'")}'. Try something else, "
    "or ask me—I might know it by another name.",
```

**Icon Reference:**
- Material Icon: `Icons.search`
- Represents searching, looking

---

### 5. Taste Memory (New User)

**Context:** User just signed up; Milo hasn't learned their preferences yet.

**Specification:**

| Element | Content |
|---------|---------|
| **Icon** | `Icons.psychology` (brain/lightbulb) |
| **Message** | "I haven't learned much about your taste yet. The more we talk, the better I'll understand you." |
| **Action** | "Let's chat" → Switch to Chat tab |

**Usage:**

```dart
// In taste_memory_screen.dart or profile preferences section
class TasteMemorySection extends ConsumerWidget {
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final preferences = ref.watch(tastePreferencesProvider);
    
    return preferences.when(
      data: (prefs) {
        if (prefs.isEmpty) {
          return MiloEmptyState.tasteMemoryNew(
            onStartChat: () {
              context.go('/home/chat');
            },
          );
        }
        return _TasteMemoryContent(preferences: prefs);
      },
      loading: () => const LoadingIndicator(),
      error: (err, stack) => ErrorView(error: err),
    );
  }
}
```

**Icon Reference:**
- Material Icon: `Icons.psychology`
- Represents brain, learning, intelligence

**Alternative Icons:**
- `Icons.lightbulb` (insight)
- `Icons.emoji_objects` (ideas)

---

### 6. Provider Sync (No History Found)

**Context:** User connected their AniList/Trakt account, but the provider didn't return any watch history.

**Specification:**

| Element | Content |
|---------|---------|
| **Icon** | `Icons.sync` |
| **Message** | "I connected to [Provider], but didn't find any watch history. That's okay—we can build your library together." |
| **Action** | None (dismiss only) |

**Usage:**

```dart
// In provider_sync_result_screen.dart
class ProviderSyncResultScreen extends ConsumerWidget {
  final String providerName;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final syncResult = ref.watch(providerSyncProvider(providerName));
    
    return syncResult.when(
      data: (result) {
        if (result.titlesImported == 0) {
          return Column(
            children: [
              Expanded(
                child: MiloEmptyState.providerNoHistory(
                  providerName: providerName,
                ),
              ),
              Padding(
                padding: const EdgeInsets.all(24),
                child: ElevatedButton(
                  onPressed: () => context.pop(),
                  child: const Text('Got it'),
                ),
              ),
            ],
          );
        }
        return _SyncSuccessContent(result: result);
      },
      loading: () => const LoadingIndicator(),
      error: (err, stack) => ErrorView(error: err),
    );
  }
}
```

**Dynamic Message:** Provider name is interpolated:

```dart
message: "I connected to $providerName, but didn't find any watch history. "
    "That's okay—we can build your library together.",
```

**Icon Reference:**
- Material Icon: `Icons.sync`
- Represents synchronization, connection

---

## Chat Screen (Never Empty)

Per SCREENS.md line 2016:

> **Chat is never empty. Milo always has an opening message.**

The chat screen should **never** show an empty state. Instead, Milo initiates the conversation:

```dart
// In chat_screen.dart initial state
class ChatScreen extends ConsumerWidget {
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final messages = ref.watch(chatMessagesProvider);
    
    return messages.when(
      data: (msgs) {
        // Even when msgs.isEmpty, we show Milo's opening message
        final displayMessages = msgs.isEmpty
            ? [_miloOpeningMessage]
            : msgs;
        
        return _MessageList(messages: displayMessages);
      },
      loading: () => const LoadingIndicator(),
      error: (err, stack) => ErrorView(error: err),
    );
  }
  
  static const _miloOpeningMessage = Message(
    id: 'opening',
    role: 'assistant',
    content: "Hey! I'm Milo. Tell me about something you love, and "
        "I'll help you find more like it.",
    createdAt: /* initial timestamp */,
  );
}
```

---

## Complete Usage Example

### Discover Screen with Empty State

```dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

class DiscoverScreen extends ConsumerWidget {
  const DiscoverScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final recommendations = ref.watch(recommendationsProvider);

    return recommendations.when(
      data: (recs) {
        if (recs.isEmpty) {
          // Show empty state when no recommendations
          return MiloEmptyState.discover(
            onStartConversation: () {
              // Navigate to chat tab
              context.go('/home/chat');
            },
          );
        }

        // Show recommendations content
        return CustomScrollView(
          slivers: [
            const SliverToBoxAdapter(
              child: DiscoverHeader(),
            ),
            SliverList(
              delegate: SliverChildBuilderDelegate(
                (context, index) => RecommendationCard(
                  recommendation: recs[index],
                ),
                childCount: recs.length,
              ),
            ),
          ],
        );
      },
      loading: () => const Center(
        child: CircularProgressIndicator(),
      ),
      error: (error, stack) => ErrorView(
        message: 'Failed to load recommendations',
        onRetry: () => ref.invalidate(recommendationsProvider),
      ),
    );
  }
}
```

### Library Screen with Filter-Aware Empty States

```dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

class LibraryScreen extends ConsumerWidget {
  const LibraryScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final allTitles = ref.watch(libraryProvider);
    final currentFilter = ref.watch(libraryFilterProvider);
    final filteredTitles = ref.watch(filteredLibraryProvider);
    final searchController = ref.watch(searchFocusProvider);

    return filteredTitles.when(
      data: (titles) {
        if (titles.isEmpty) {
          // Check if library is completely empty vs. filtered to empty
          final isCompletelyEmpty = allTitles.valueOrNull?.isEmpty ?? true;
          
          if (isCompletelyEmpty) {
            // No titles at all
            return MiloEmptyState.libraryEmpty(
              onSearchTitles: () {
                searchController.requestFocus();
              },
            );
          } else {
            // Has titles, but current filter returned nothing
            return MiloEmptyState.libraryFiltered(
              onClearFilter: () {
                ref.read(libraryFilterProvider.notifier).resetToAll();
              },
            );
          }
        }

        // Show library content
        return CustomScrollView(
          slivers: [
            SliverToBoxAdapter(
              child: LibraryHeader(
                totalCount: titles.length,
                currentFilter: currentFilter,
              ),
            ),
            SliverList(
              delegate: SliverChildBuilderDelegate(
                (context, index) => LibraryTileCard(
                  title: titles[index],
                ),
                childCount: titles.length,
              ),
            ),
          ],
        );
      },
      loading: () => const Center(
        child: CircularProgressIndicator(),
      ),
      error: (error, stack) => ErrorView(
        message: 'Failed to load library',
        onRetry: () => ref.invalidate(filteredLibraryProvider),
      ),
    );
  }
}
```

### Search Screen with Query-Aware Empty State

```dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

class SearchScreen extends ConsumerWidget {
  const SearchScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final query = ref.watch(searchQueryProvider);
    final results = ref.watch(searchResultsProvider(query));

    return Column(
      children: [
        // Search bar
        SearchBar(
          onQueryChanged: (value) {
            ref.read(searchQueryProvider.notifier).state = value;
          },
        ),
        
        // Results or empty state
        Expanded(
          child: results.when(
            data: (titles) {
              // Only show empty state if user has typed a query
              if (titles.isEmpty && query.isNotEmpty) {
                return MiloEmptyState.searchNoResults(
                  query: query,
                  onAskMilo: () {
                    // Navigate to chat with pre-filled question
                    context.go(
                      '/home/chat',
                      extra: {
                        'initialMessage': 'What is "$query"?',
                      },
                    );
                  },
                );
              }

              if (titles.isEmpty) {
                // No query yet - show search prompt (not an error state)
                return const SearchPrompt();
              }

              // Show results
              return ListView.builder(
                itemCount: titles.length,
                itemBuilder: (context, index) => SearchResultTile(
                  title: titles[index],
                ),
              );
            },
            loading: () => const Center(
              child: CircularProgressIndicator(),
            ),
            error: (error, stack) => ErrorView(
              message: 'Search failed',
              onRetry: () => ref.invalidate(searchResultsProvider(query)),
            ),
          ),
        ),
      ],
    );
  }
}
```

---

## Accessibility

### Semantic Labels

```dart
Semantics(
  label: message,
  hint: actionLabel != null
      ? 'Double tap to $actionLabel'
      : null,
  button: actionLabel != null,
  child: MiloEmptyState(...),
)
```

### Screen Reader Behavior

| Element | Behavior |
|---------|----------|
| **Icon** | Decorative only, excluded from semantics |
| **Message** | Announced as static text |
| **Action button** | Announced as button with label |

### Focus Order

1. Message text (focused first)
2. Action button (if present)

---

## Animation & Transitions

Empty states should fade in smoothly when displayed:

```dart
// In parent widget
AnimatedSwitcher(
  duration: const Duration(milliseconds: 300),
  child: hasContent
      ? ContentWidget(key: ValueKey('content'))
      : MiloEmptyState.discover(
          key: ValueKey('empty'),
          onStartConversation: _navigateToChat,
        ),
)
```

**Animation Specification:**

| Property | Value |
|----------|-------|
| Duration | 300ms |
| Curve | `Curves.easeInOut` |
| Transition | Fade |

---

## Design Tokens Reference

From DESIGN.md:

| Token | Value | Usage |
|-------|-------|-------|
| `on-surface-variant` | `#ADAAAA` | Message text color |
| `on-surface-variant @ 30%` | `#ADAAAA` @ 30% | Icon color |
| `primary` | `#84ADFF` | Action button color |

**Font Tokens:**

| Token | Font | Size | Weight |
|-------|------|------|--------|
| `body-md` | Inter | 16px | Regular (400) |

---

## Testing Considerations

### Widget Tests

```dart
testWidgets('renders message and action button', (tester) async {
  bool actionCalled = false;

  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        body: MiloEmptyState(
          icon: Icons.explore,
          message: 'Test message',
          actionLabel: 'Test action',
          onAction: () => actionCalled = true,
        ),
      ),
    ),
  );

  // Verify message is displayed
  expect(find.text('Test message'), findsOneWidget);

  // Verify icon is displayed
  expect(find.byIcon(Icons.explore), findsOneWidget);

  // Verify action button is displayed
  expect(find.widgetWithText(TextButton, 'Test action'), findsOneWidget);

  // Tap action button
  await tester.tap(find.text('Test action'));
  expect(actionCalled, true);
});

testWidgets('renders without icon when icon is null', (tester) async {
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        body: MiloEmptyState(
          message: 'Test message',
        ),
      ),
    ),
  );

  // Verify no icon is rendered
  expect(find.byType(Icon), findsNothing);

  // Verify message is still displayed
  expect(find.text('Test message'), findsOneWidget);
});

testWidgets('renders without action when action is null', (tester) async {
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        body: MiloEmptyState(
          icon: Icons.explore,
          message: 'Test message',
        ),
      ),
    ),
  );

  // Verify no action button is rendered
  expect(find.byType(TextButton), findsNothing);
});

testWidgets('factory constructor creates correct discover state', (tester) async {
  bool navCalled = false;

  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        body: MiloEmptyState.discover(
          onStartConversation: () => navCalled = true,
        ),
      ),
    ),
  );

  // Verify correct message
  expect(
    find.text(
      "I'm still learning your taste. Let's chat first, and I'll "
      "start curating recommendations just for you.",
    ),
    findsOneWidget,
  );

  // Verify correct action
  expect(find.text('Start a conversation'), findsOneWidget);

  // Tap action
  await tester.tap(find.text('Start a conversation'));
  expect(navCalled, true);
});
```

### Integration Tests

```dart
testWidgets('discover empty state navigates to chat', (tester) async {
  await tester.pumpWidget(MyApp());

  // Navigate to discover tab
  await tester.tap(find.text('Discover'));
  await tester.pumpAndSettle();

  // Should show empty state (new user)
  expect(
    find.text("I'm still learning your taste"),
    findsOneWidget,
  );

  // Tap action button
  await tester.tap(find.text('Start a conversation'));
  await tester.pumpAndSettle();

  // Should navigate to chat tab
  expect(find.text('Chat'), findsOneWidget);
  // Verify chat screen is displayed (check for chat input, etc.)
});
```

---

## Performance Considerations

1. **Static Content:** Empty states are lightweight—just text and an icon. No expensive rendering.

2. **Lazy Loading:** Don't render empty state until data fetch completes:
   ```dart
   asyncValue.when(
     data: (data) => data.isEmpty ? EmptyState() : Content(),
     loading: () => Loading(),
     error: (e, s) => Error(),
   )
   ```

3. **Animation:** Use `AnimatedSwitcher` for smooth transitions between content and empty state.

4. **No Network Calls:** Empty states should never trigger additional network requests. They're purely UI.

---

## Error vs. Empty States

| Scenario | Widget |
|----------|--------|
| **No data (expected)** | `MiloEmptyState` |
| **Network error** | `ErrorView` |
| **Authentication error** | `AuthErrorView` |
| **Loading** | `LoadingIndicator` |

**Example:**

```dart
asyncValue.when(
  data: (data) {
    if (data.isEmpty) {
      // Expected empty state
      return MiloEmptyState.discover(...);
    }
    return Content(data);
  },
  loading: () => LoadingIndicator(),
  error: (err, stack) {
    // Unexpected error
    return ErrorView(error: err);
  },
)
```

---

## File Structure

```
lib/core/widgets/
└── milo_empty_state.dart    # Main widget + factory constructors
```

Or split into multiple files:

```
lib/core/widgets/empty_states/
├── milo_empty_state.dart         # Base widget
└── empty_state_factories.dart    # Factory constructors
```

---

## Common Pitfalls

### ❌ Don't: Use generic messages

```dart
// Bad - generic, not Milo's voice
MiloEmptyState(
  message: 'No items found.',
)
```

### ✅ Do: Use conversational, context-specific messages

```dart
// Good - Milo's voice, contextual guidance
MiloEmptyState.libraryEmpty(
  message: "Your library is empty. Tell me what you've been watching, "
      "or search to find something to track.",
  onSearchTitles: _focusSearch,
)
```

### ❌ Don't: Show empty state while loading

```dart
// Bad - shows empty state during loading
if (data.isEmpty) {
  return MiloEmptyState(...);
}
```

### ✅ Do: Show loading state, then empty state

```dart
// Good - proper loading/empty/content flow
asyncValue.when(
  loading: () => LoadingIndicator(),
  data: (data) => data.isEmpty ? EmptyState() : Content(),
  error: (e, s) => ErrorView(),
)
```

### ❌ Don't: Hard-code provider names

```dart
// Bad - only works for AniList
message: "I connected to AniList, but didn't find any watch history."
```

### ✅ Do: Use dynamic provider name

```dart
// Good - works for any provider
MiloEmptyState.providerNoHistory(
  providerName: provider.displayName, // 'AniList', 'Trakt', etc.
)
```

---

## Related Components

| Component | Purpose | Location |
|-----------|---------|----------|
| `LoadingIndicator` | Show loading state | `lib/core/widgets/loading_indicator.dart` |
| `ErrorView` | Show error state | `lib/core/widgets/error_view.dart` |
| `MiloScaffold` | App-wide scaffold | `lib/core/widgets/milo_scaffold.dart` |

---

## Summary

`MiloEmptyState` is a reusable component that embodies Milo's conversational personality in empty states. Key principles:

1. **Milo speaks first** — Use "I" statements, not generic placeholders
2. **Context-specific** — Different messages for each scenario
3. **Actionable** — Always suggest next step (when appropriate)
4. **Centered design** — Icon (optional) → Message → Action (optional)
5. **Design system compliance** — Follows DESIGN.md tokens and SCREENS.md specs

Use factory constructors (`MiloEmptyState.discover`, `MiloEmptyState.libraryEmpty`, etc.) for consistent messaging across the app.
