# Main Shell Implementation

**Component:** `MainShell`  
**Location:** `lib/app/shell/main_shell.dart`

---

## Overview

The Main Shell is the root scaffold that contains:
- The Milo top bar (wordmark + status)
- The tab content area (via `StatefulNavigationShell`)
- The glassmorphic bottom navigation

It integrates with `go_router`'s `StatefulShellRoute` to provide:
- Persistent navigation chrome across all main tabs
- Independent navigation stacks per tab
- Scroll position preservation per tab
- Conditional chrome visibility

---

## Design Specification Reference

- [SCREENS.md Section 1: Global Layout](../../SCREENS.md#1-global-layout)
- [SCREENS.md Section 3: Main Tab Navigation](../../SCREENS.md#3-main-tab-navigation)
- [MOBILE.md Section 12: Navigation](../../../MOBILE.md#12-navigation)

---

## Visual Layout

```
┌─────────────────────────────────────────────────────────────┐
│                      Status Bar (System)                     │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│                       MiloTopBar                            │
│                        milo •                               │
│                       (56px)                                │
│                                                             │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│                                                             │
│                                                             │
│                   Tab Content Area                          │
│                 (StatefulNavigationShell)                   │
│                                                             │
│                   Content scrolls behind                    │
│                   bottom nav when needed                    │
│                                                             │
│                                                             │
│                                                             │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│                    MiloBottomNav                            │
│        Discover    [Chat]    Library    Profile             │
│                       (72px)                                │
│                                                             │
├─────────────────────────────────────────────────────────────┤
│                   System Navigation Area                     │
└─────────────────────────────────────────────────────────────┘
```

---

## Router Configuration

### Complete Router Setup

```dart
// lib/app/router.dart
import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

part 'router.g.dart'; // If using code generation

/// Navigator keys for each branch
final _rootNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'root');
final _discoverNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'discover');
final _chatNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'chat');
final _libraryNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'library');
final _profileNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'profile');

/// Main router provider
@riverpod
GoRouter router(RouterRef ref) {
  final authState = ref.watch(authStateProvider);
  final onboardingComplete = ref.watch(onboardingCompleteProvider);

  return GoRouter(
    navigatorKey: _rootNavigatorKey,
    initialLocation: '/home/chat',
    debugLogDiagnostics: true,
    
    // Redirect based on auth/onboarding state
    redirect: (context, state) {
      final isLoggedIn = authState.isAuthenticated;
      final isOnboarded = onboardingComplete;
      final location = state.matchedLocation;
      
      // Not logged in → go to auth
      if (!isLoggedIn && !location.startsWith('/onboarding')) {
        return '/onboarding/auth';
      }
      
      // Logged in but not onboarded → go to taste quiz
      if (isLoggedIn && !isOnboarded && !location.startsWith('/onboarding')) {
        return '/onboarding/taste';
      }
      
      // Logged in and onboarded, on onboarding route → go to chat
      if (isLoggedIn && isOnboarded && location.startsWith('/onboarding')) {
        return '/home/chat';
      }
      
      return null; // No redirect
    },
    
    routes: [
      // ═══════════════════════════════════════════════════════════
      // Onboarding routes (NO shell, no nav chrome)
      // ═══════════════════════════════════════════════════════════
      GoRoute(
        path: '/onboarding/auth',
        parentNavigatorKey: _rootNavigatorKey,
        builder: (context, state) => const AuthScreen(),
      ),
      GoRoute(
        path: '/onboarding/taste',
        parentNavigatorKey: _rootNavigatorKey,
        builder: (context, state) => const TasteQuizScreen(),
      ),
      GoRoute(
        path: '/onboarding/providers',
        parentNavigatorKey: _rootNavigatorKey,
        builder: (context, state) => const ProviderConnectScreen(),
      ),
      
      // ═══════════════════════════════════════════════════════════
      // Full-screen modals (NO shell, no nav chrome)
      // ═══════════════════════════════════════════════════════════
      GoRoute(
        path: '/oauth/:provider',
        parentNavigatorKey: _rootNavigatorKey,
        builder: (context, state) => OAuthWebViewScreen(
          provider: state.pathParameters['provider']!,
        ),
      ),
      
      // ═══════════════════════════════════════════════════════════
      // Main app with shell (nav chrome visible)
      // ═══════════════════════════════════════════════════════════
      StatefulShellRoute.indexedStack(
        builder: (context, state, navigationShell) {
          return MainShell(navigationShell: navigationShell);
        },
        branches: [
          // ─────────────────────────────────────────────────────
          // Branch 0: Discover
          // ─────────────────────────────────────────────────────
          StatefulShellBranch(
            navigatorKey: _discoverNavigatorKey,
            routes: [
              GoRoute(
                path: '/home/discover',
                pageBuilder: (context, state) => const NoTransitionPage(
                  child: DiscoverScreen(),
                ),
                routes: [
                  // Title detail opens as modal over discover
                  GoRoute(
                    path: 'title/:id',
                    pageBuilder: (context, state) => BottomSheetPage(
                      child: TitleDetailSheet(
                        titleId: state.pathParameters['id']!,
                      ),
                    ),
                  ),
                ],
              ),
            ],
          ),
          
          // ─────────────────────────────────────────────────────
          // Branch 1: Chat (DEFAULT)
          // ─────────────────────────────────────────────────────
          StatefulShellBranch(
            navigatorKey: _chatNavigatorKey,
            routes: [
              GoRoute(
                path: '/home/chat',
                pageBuilder: (context, state) => const NoTransitionPage(
                  child: ChatScreen(),
                ),
              ),
            ],
          ),
          
          // ─────────────────────────────────────────────────────
          // Branch 2: Library
          // ─────────────────────────────────────────────────────
          StatefulShellBranch(
            navigatorKey: _libraryNavigatorKey,
            routes: [
              GoRoute(
                path: '/home/library',
                pageBuilder: (context, state) => const NoTransitionPage(
                  child: LibraryScreen(),
                ),
                routes: [
                  GoRoute(
                    path: 'title/:id',
                    pageBuilder: (context, state) => BottomSheetPage(
                      child: TitleDetailSheet(
                        titleId: state.pathParameters['id']!,
                      ),
                    ),
                  ),
                ],
              ),
            ],
          ),
          
          // ─────────────────────────────────────────────────────
          // Branch 3: Profile
          // ─────────────────────────────────────────────────────
          StatefulShellBranch(
            navigatorKey: _profileNavigatorKey,
            routes: [
              GoRoute(
                path: '/home/profile',
                pageBuilder: (context, state) => const NoTransitionPage(
                  child: ProfileScreen(),
                ),
                routes: [
                  GoRoute(
                    path: 'settings',
                    builder: (context, state) => const SettingsScreen(),
                  ),
                  GoRoute(
                    path: 'providers',
                    builder: (context, state) => const ProviderManageScreen(),
                  ),
                ],
              ),
            ],
          ),
        ],
      ),
    ],
  );
}
```

---

## Main Shell Widget

### Implementation

```dart
// lib/app/shell/main_shell.dart
import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../theme/colors.dart';
import 'milo_top_bar.dart';
import 'milo_bottom_nav.dart';

/// Main app shell containing top bar, content area, and bottom navigation.
/// 
/// This widget wraps all main tab screens and provides consistent
/// navigation chrome. It uses [StatefulNavigationShell] to preserve
/// tab state across navigation.
class MainShell extends StatelessWidget {
  const MainShell({
    super.key,
    required this.navigationShell,
  });

  /// The navigation shell provided by go_router's StatefulShellRoute
  final StatefulNavigationShell navigationShell;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: MiloColors.surface,
      // Allow content to extend behind bottom nav for scrolling
      extendBody: true,
      // Allow content to extend behind top bar (not typical, but available)
      extendBodyBehindAppBar: false,
      // Resize body when keyboard appears
      resizeToAvoidBottomInset: true,
      body: Column(
        children: [
          // Top bar with safe area handling built-in
          const MiloTopBar(),
          // Tab content area
          Expanded(child: navigationShell),
        ],
      ),
      bottomNavigationBar: MiloBottomNav(
        currentIndex: navigationShell.currentIndex,
        onTap: (index) => _handleTabTap(index),
      ),
    );
  }

  /// Handle tab tap with scroll-to-top on re-tap
  void _handleTabTap(int index) {
    navigationShell.goBranch(
      index,
      // If tapping the current branch, go to its initial location
      // This effectively "resets" the tab and scrolls to top
      initialLocation: index == navigationShell.currentIndex,
    );
  }
}
```

### Key Design Decisions

| Decision | Rationale |
|----------|-----------|
| `extendBody: true` | Allows content to scroll behind the glassmorphic bottom nav |
| `Column` for layout | Gives explicit control over top bar + content arrangement |
| `resizeToAvoidBottomInset: true` | Chat input bar needs to lift above keyboard |
| `initialLocation` on re-tap | Standard iOS/Android behavior for scroll-to-top |

---

## Tab State Preservation

### How StatefulShellRoute.indexedStack Works

```
┌─────────────────────────────────────────────────────────────┐
│                     MainShell                                │
│  ┌─────────────────────────────────────────────────────────┐│
│  │              StatefulNavigationShell                    ││
│  │  ┌─────────────────────────────────────────────────────┐││
│  │  │                IndexedStack                         │││
│  │  │  ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐   │││
│  │  │  │Discover │ │  Chat   │ │ Library │ │ Profile │   │││
│  │  │  │Navigator│ │Navigator│ │Navigator│ │Navigator│   │││
│  │  │  │         │ │         │ │         │ │         │   │││
│  │  │  │ (keeps  │ │ (keeps  │ │ (keeps  │ │ (keeps  │   │││
│  │  │  │  state) │ │  state) │ │  state) │ │  state) │   │││
│  │  │  └─────────┘ └─────────┘ └─────────┘ └─────────┘   │││
│  │  │       ↑           ↑           ↑           ↑        │││
│  │  │       └───────────┴───────────┴───────────┘        │││
│  │  │              Only one visible at a time            │││
│  │  └─────────────────────────────────────────────────────┘││
│  └─────────────────────────────────────────────────────────┘│
└─────────────────────────────────────────────────────────────┘
```

- Each branch has its own `Navigator`
- All branches stay in memory (IndexedStack)
- Switching tabs just changes which Navigator is visible
- Scroll position, text fields, etc. are preserved

### Additional State Preservation

For scrollables that need explicit preservation:

```dart
// In a tab screen
class DiscoverScreen extends StatelessWidget {
  const DiscoverScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return ListView.builder(
      // PageStorageKey preserves scroll position
      key: const PageStorageKey('discover-list'),
      itemBuilder: (context, index) => /* ... */,
    );
  }
}
```

For widgets that need to stay alive when offscreen:

```dart
class _ChatScreenState extends State<ChatScreen>
    with AutomaticKeepAliveClientMixin {
  @override
  bool get wantKeepAlive => true;

  @override
  Widget build(BuildContext context) {
    super.build(context); // Required for keep-alive
    return /* ... */;
  }
}
```

---

## Hiding Navigation Chrome

### Routes Outside Shell (Recommended)

Routes that shouldn't show nav chrome should be defined **outside** the `StatefulShellRoute`:

```dart
// These routes have no shell, no nav chrome
GoRoute(
  path: '/onboarding/auth',
  parentNavigatorKey: _rootNavigatorKey, // Use ROOT navigator
  builder: (context, state) => const AuthScreen(),
),
```

### Conditional Chrome (Alternative)

If a route must be inside the shell but needs hidden chrome:

```dart
class MainShell extends StatelessWidget {
  // ...

  @override
  Widget build(BuildContext context) {
    // Check current route
    final location = GoRouterState.of(context).matchedLocation;
    final hideChrome = _shouldHideChrome(location);

    return Scaffold(
      backgroundColor: MiloColors.surface,
      extendBody: !hideChrome,
      body: Column(
        children: [
          if (!hideChrome) const MiloTopBar(),
          Expanded(child: navigationShell),
        ],
      ),
      bottomNavigationBar: hideChrome ? null : MiloBottomNav(
        currentIndex: navigationShell.currentIndex,
        onTap: (index) => _handleTabTap(index),
      ),
    );
  }

  bool _shouldHideChrome(String location) {
    // Define routes where chrome should be hidden
    const hiddenRoutes = {
      '/home/profile/settings',
    };
    return hiddenRoutes.contains(location);
  }
}
```

---

## Deep Linking

### URI Patterns

| URI | Destination | Notes |
|-----|-------------|-------|
| `milo://chat` | Chat tab | Default home |
| `milo://discover` | Discover tab | |
| `milo://library` | Library tab | |
| `milo://profile` | Profile tab | |
| `milo://title/{id}` | Title detail sheet | Opens over current tab |

### Implementation

```dart
// In router configuration
GoRouter(
  // ...
  
  // Deep link handling
  redirect: (context, state) {
    // Handle milo:// scheme
    if (state.uri.scheme == 'milo') {
      return switch (state.uri.host) {
        'chat' => '/home/chat',
        'discover' => '/home/discover',
        'library' => '/home/library',
        'profile' => '/home/profile',
        'title' => '/home/discover/title/${state.uri.pathSegments.first}',
        _ => null,
      };
    }
    return null;
  },
)
```

---

## System Back Button Handling

| Context | Back Button Behavior |
|---------|----------------------|
| At tab root | Exit app |
| In nested route | Pop to previous route in that tab |
| In modal | Close modal |

This is handled automatically by `StatefulShellRoute` — each branch has its own Navigator that handles its own back stack.

### Custom Back Handling (if needed)

```dart
// Wrap shell with PopScope for custom behavior
PopScope(
  canPop: false,
  onPopInvokedWithResult: (didPop, result) async {
    if (didPop) return;
    
    // Check if current branch can pop
    final navigator = _getCurrentNavigatorKey();
    if (navigator.currentState?.canPop() ?? false) {
      navigator.currentState?.pop();
    } else {
      // At root of tab — show exit confirmation or exit
      await SystemNavigator.pop();
    }
  },
  child: MainShell(...),
)
```

---

## Keyboard Insets

The shell handles keyboard insets via `resizeToAvoidBottomInset: true`. This works well for:
- Chat input bar (lifts above keyboard)
- Search fields
- Any text input

The bottom nav stays in place while the body resizes. If you need the nav to lift:

```dart
bottomNavigationBar: Padding(
  padding: EdgeInsets.only(
    bottom: MediaQuery.viewInsetsOf(context).bottom,
  ),
  child: MiloBottomNav(...),
)
```

---

## Testing Considerations

### Navigation Tests

```dart
testWidgets('tab switching preserves state', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp.router(
        routerConfig: router,
      ),
    ),
  );

  // Start on Chat (default)
  expect(find.byType(ChatScreen), findsOneWidget);

  // Navigate to Discover
  await tester.tap(find.text('Discover'));
  await tester.pumpAndSettle();
  expect(find.byType(DiscoverScreen), findsOneWidget);

  // Navigate back to Chat
  await tester.tap(find.text('Chat'));
  await tester.pumpAndSettle();
  expect(find.byType(ChatScreen), findsOneWidget);

  // Verify Chat state was preserved
  // (e.g., scroll position, draft message, etc.)
});
```

### Deep Link Tests

```dart
testWidgets('deep link to title opens detail sheet', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp.router(
        routerConfig: GoRouter(
          initialLocation: '/home/discover/title/123',
          // ...
        ),
      ),
    ),
  );

  await tester.pumpAndSettle();
  expect(find.byType(TitleDetailSheet), findsOneWidget);
});
```

---

## File Structure

```
lib/app/
├── router.dart               # GoRouter configuration
├── shell/
│   ├── main_shell.dart       # Main scaffold
│   ├── milo_top_bar.dart     # Top bar widget
│   ├── milo_bottom_nav.dart  # Bottom navigation
│   ├── nav_tab.dart          # Tab configuration
│   └── connection_indicator.dart
└── theme/
    ├── colors.dart
    └── typography.dart
```

---

## Migration from Current Router

The current `router.dart` uses basic `GoRouter` without shell routes. Migration steps:

1. Add `StatefulShellRoute.indexedStack` wrapping main tabs
2. Move dashboard/main screen to `/home/chat` branch
3. Add other tab branches (discover, library, profile)
4. Move onboarding routes outside shell with `parentNavigatorKey: _rootNavigatorKey`
5. Update `DashboardScreen` to be `ChatScreen` (or rename)
6. Create `MainShell` widget
7. Update redirects for new route structure

### Before (Current)

```dart
routes: [
  GoRoute(path: '/', builder: StartScreen),
  GoRoute(path: '/integrations', builder: IntegrationsScreen),
  GoRoute(path: '/dashboard', builder: DashboardScreen),
]
```

### After (With Shell)

```dart
routes: [
  // Onboarding (outside shell)
  GoRoute(path: '/onboarding/auth', parentNavigatorKey: root, ...),
  GoRoute(path: '/onboarding/taste', parentNavigatorKey: root, ...),
  GoRoute(path: '/onboarding/providers', parentNavigatorKey: root, ...),
  
  // Main app (inside shell)
  StatefulShellRoute.indexedStack(
    builder: (_, __, shell) => MainShell(navigationShell: shell),
    branches: [
      StatefulShellBranch(routes: [GoRoute(path: '/home/discover', ...)]),
      StatefulShellBranch(routes: [GoRoute(path: '/home/chat', ...)]),
      StatefulShellBranch(routes: [GoRoute(path: '/home/library', ...)]),
      StatefulShellBranch(routes: [GoRoute(path: '/home/profile', ...)]),
    ],
  ),
]
```
