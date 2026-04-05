# Splash Screen Implementation

**Component:** `SplashScreen`  
**Location:** `lib/features/onboarding/presentation/splash_screen.dart`

---

## Design Specification Reference

See [SCREENS.md Section 2.1: Splash Screen](../../SCREENS.md#21-splash-screen)

---

## Overview

### Purpose

The Splash Screen serves as the initial loading experience for Milo:
- **Brand Moment:** Creates a premium first impression with the Milo wordmark
- **Auth State Check:** Determines authentication and onboarding status
- **Smart Routing:** Navigates users to the appropriate screen based on state

### Display Duration

| Scenario | Duration | Behavior |
|----------|----------|----------|
| Minimum display | 800ms | Ensures brand impression, even on fast loads |
| Auth check in progress | Up to 3s | Shows while checking authentication state |
| Timeout fallback | 3s | Shows error state if auth check takes too long |

### Routing Logic

| Auth State | Onboarding State | Destination |
|------------|------------------|-------------|
| Authenticated | Completed | Chat Tab (main app) |
| Authenticated | Not Completed | Taste Quiz Flow |
| Not Authenticated | N/A | Auth Screen (Google Sign-In) |
| Error | N/A | Error state with retry |

---

## Visual Specification

```
┌─────────────────────────────────────────────────────────────┐
│                                                             │
│                                                             │
│                                                             │
│                                                             │
│                        milo                                 │
│                    (fade-in 600ms)                          │
│                                                             │
│                                                             │
│                                                             │
│                                                             │
│                                                             │
└─────────────────────────────────────────────────────────────┘
       Rich Black Background (#0D0D0D or #0E0E0E)
```

---

## Component Structure

```
SplashScreen (ConsumerStatefulWidget)
└── Scaffold
    └── Container (Rich Black background)
        └── Center
            └── AnimatedOpacity / FadeTransition
                └── Text ("milo" wordmark at 48px)
```

---

## Implementation Details

### 1. Main Widget — `SplashScreen`

Uses `ConsumerStatefulWidget` for Riverpod integration and lifecycle management.

```dart
/// Initial loading screen with Milo branding and auth state check.
/// 
/// This screen:
/// - Displays the Milo logo with a fade-in animation
/// - Checks authentication state
/// - Ensures a minimum 800ms display time for brand impression
/// - Routes to appropriate screen based on auth/onboarding state
/// - Has a 3s timeout fallback for slow auth checks
class SplashScreen extends ConsumerStatefulWidget {
  const SplashScreen({super.key});

  @override
  ConsumerState<SplashScreen> createState() => _SplashScreenState();
}

class _SplashScreenState extends ConsumerState<SplashScreen>
    with SingleTickerProviderStateMixin {
  late final AnimationController _fadeController;
  late final Animation<double> _fadeAnimation;
  late final DateTime _startTime;
  bool _hasNavigated = false;

  @override
  void initState() {
    super.initState();
    _startTime = DateTime.now();
    _setupAnimation();
    _checkAuthStateAndNavigate();
  }

  void _setupAnimation() {
    _fadeController = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 600),
    );

    _fadeAnimation = CurvedAnimation(
      parent: _fadeController,
      curve: Curves.easeIn,
    );

    // Start fade-in immediately
    _fadeController.forward();
  }

  Future<void> _checkAuthStateAndNavigate() async {
    // Set up timeout fallback
    final timeoutFuture = Future.delayed(
      const Duration(seconds: 3),
      () => _navigateToError('Connection timeout'),
    );

    try {
      // Listen to auth state changes
      final authStateSubscription = ref.listen(
        authStateProvider,
        (previous, next) {
          next.when(
            authenticated: (user) => _handleAuthenticated(user),
            unauthenticated: () => _navigateToAuth(),
            error: (message) => _navigateToError(message),
            loading: () {}, // Still checking
            initial: () {}, // Still initializing
          );
        },
      );

      // Wait for timeout or auth completion
      await timeoutFuture;
    } catch (e) {
      _navigateToError('An error occurred during startup');
    }
  }

  Future<void> _handleAuthenticated(User user) async {
    if (_hasNavigated) return;

    // Check onboarding status
    final onboardingComplete = ref.read(onboardingStatusProvider);

    await onboardingComplete.when(
      data: (isComplete) async {
        if (isComplete) {
          await _navigateToDashboard();
        } else {
          await _navigateToTasteQuiz();
        }
      },
      loading: () async {
        // Wait for onboarding status check
        await Future.delayed(const Duration(milliseconds: 100));
        _handleAuthenticated(user);
      },
      error: (_, __) async {
        // Assume onboarding not complete on error
        await _navigateToTasteQuiz();
      },
    );
  }

  Future<void> _navigateToAuth() async {
    await _ensureMinimumDisplayTime();
    if (!mounted || _hasNavigated) return;

    _hasNavigated = true;
    context.go('/auth');
  }

  Future<void> _navigateToDashboard() async {
    await _ensureMinimumDisplayTime();
    if (!mounted || _hasNavigated) return;

    _hasNavigated = true;
    context.go('/chat'); // Chat is the home screen
  }

  Future<void> _navigateToTasteQuiz() async {
    await _ensureMinimumDisplayTime();
    if (!mounted || _hasNavigated) return;

    _hasNavigated = true;
    context.go('/onboarding/taste-quiz');
  }

  Future<void> _navigateToError(String message) async {
    await _ensureMinimumDisplayTime();
    if (!mounted || _hasNavigated) return;

    _hasNavigated = true;
    // Show error state (could be a retry screen or dialog)
    // For MVP, navigate to auth with error message
    context.go('/auth', extra: {'error': message});
  }

  /// Ensures the splash screen is displayed for at least 800ms
  Future<void> _ensureMinimumDisplayTime() async {
    final elapsed = DateTime.now().difference(_startTime);
    const minDuration = Duration(milliseconds: 800);

    if (elapsed < minDuration) {
      final remaining = minDuration - elapsed;
      await Future.delayed(remaining);
    }
  }

  @override
  void dispose() {
    _fadeController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: MiloColors.surface, // #0E0E0E (Rich Black)
      body: Center(
        child: FadeTransition(
          opacity: _fadeAnimation,
          child: Text(
            'milo',
            style: GoogleFonts.manrope(
              fontSize: 48,
              fontWeight: FontWeight.w700,
              color: MiloColors.onSurface, // #FFFFFF
              letterSpacing: 0.5,
            ),
          ),
        ),
      ),
    );
  }
}
```

---

## Design Tokens

### Colors

| Element | Token | Hex | Usage |
|---------|-------|-----|-------|
| Background | `MiloColors.surface` | `#0E0E0E` | The Void — deep obsidian background |
| Logo Text | `MiloColors.onSurface` | `#FFFFFF` | Pure white for maximum contrast |

### Typography

| Property | Value | Notes |
|----------|-------|-------|
| Text | `milo` | Lowercase only, matches top bar branding |
| Font | Manrope | Via `google_fonts` package |
| Weight | Bold (700) | `FontWeight.w700` |
| Size | 48px | Larger than top bar (22px) for brand moment |
| Color | `#FFFFFF` | Pure white |
| Letter Spacing | +0.5px | Generous spacing for premium feel |

### Animation

| Property | Value |
|----------|-------|
| Type | Fade-in |
| Duration | 600ms |
| Curve | `Curves.easeIn` |
| Range | 0% → 100% opacity |

---

## Auth State Check Logic

### State Flow

```
┌─────────────────────────────────────────────────────────────────────┐
│                       Splash Screen Flow                             │
│                                                                     │
│  initState()                                                        │
│     │                                                               │
│     ├─ Record start time (for 800ms minimum)                       │
│     ├─ Start fade-in animation (600ms)                             │
│     └─ Start auth check + timeout                                  │
│            │                                                        │
│            ├─ Listen to authStateProvider                          │
│            │     │                                                  │
│            │     ├─ Authenticated → Check onboarding status        │
│            │     │     │                                            │
│            │     │     ├─ Complete → Navigate to /chat             │
│            │     │     └─ Not Complete → Navigate to /taste-quiz   │
│            │     │                                                  │
│            │     ├─ Unauthenticated → Navigate to /auth            │
│            │     └─ Error → Navigate to error state                │
│            │                                                        │
│            └─ Timeout after 3s → Navigate to error                 │
│                                                                     │
│  All navigation waits for 800ms minimum display time               │
└─────────────────────────────────────────────────────────────────────┘
```

### Auth State Provider

```dart
/// Provider for authentication state
/// 
/// Emits auth state changes that the splash screen listens to
@riverpod
class AuthState extends _$AuthState {
  @override
  Future<AuthStateValue> build() async {
    // Check secure storage for refresh token
    final tokenStorage = ref.watch(tokenStorageProvider);
    final refreshToken = await tokenStorage.getRefreshToken();

    if (refreshToken == null) {
      // Try Google silent sign-in
      return _tryGoogleSilentSignIn();
    }

    // Try refreshing with backend
    return _refreshSession(refreshToken);
  }

  Future<AuthStateValue> _tryGoogleSilentSignIn() async {
    // Implementation from auth service
  }

  Future<AuthStateValue> _refreshSession(String refreshToken) async {
    // Implementation from auth service
  }
}

@freezed
sealed class AuthStateValue with _$AuthStateValue {
  const factory AuthStateValue.initial() = AuthInitial;
  const factory AuthStateValue.loading() = AuthLoading;
  const factory AuthStateValue.authenticated(User user) = Authenticated;
  const factory AuthStateValue.unauthenticated() = Unauthenticated;
  const factory AuthStateValue.error(String message) = AuthError;
}
```

### Onboarding Status Provider

```dart
/// Provider for onboarding completion status
/// 
/// Returns true if user has completed taste quiz and provider setup
@riverpod
Future<bool> onboardingStatus(OnboardingStatusRef ref) async {
  final db = ref.watch(appDatabaseProvider);
  final user = ref.watch(authStateProvider).valueOrNull;

  if (user == null) return false;

  // Check if taste quiz is complete
  final preferences = await db.preferencesDao.getAll();
  final hasTasteData = preferences.isNotEmpty;

  // Onboarding is complete if user has taste preferences
  // Provider connection is optional and can be done later
  return hasTasteData;
}
```

---

## Navigation Integration

### Route Definition

Add to `lib/app/router.dart`:

```dart
GoRoute(
  path: '/splash',
  name: 'splash',
  builder: (context, state) => const SplashScreen(),
),
```

### Initial Route

The splash screen should be the `initialLocation` in `GoRouter`:

```dart
final router = GoRouter(
  initialLocation: '/splash',
  routes: [
    GoRoute(
      path: '/splash',
      name: 'splash',
      builder: (context, state) => const SplashScreen(),
    ),
    GoRoute(
      path: '/auth',
      name: 'auth',
      builder: (context, state) => const AuthScreen(),
    ),
    GoRoute(
      path: '/onboarding/taste-quiz',
      name: 'taste-quiz',
      builder: (context, state) => const TasteQuizScreen(),
    ),
    StatefulShellRoute.indexedStack(
      builder: (context, state, navigationShell) {
        return MainShell(navigationShell: navigationShell);
      },
      branches: [
        // Main app branches (Discover, Chat, Library, Profile)
      ],
    ),
  ],
);
```

### Navigation Methods

| Method | Route | When |
|--------|-------|------|
| `context.go('/auth')` | Auth Screen | User not authenticated |
| `context.go('/onboarding/taste-quiz')` | Taste Quiz | Authenticated but not onboarded |
| `context.go('/chat')` | Chat Tab | Authenticated and onboarded |

---

## Timeout & Error Handling

### Timeout Behavior

```dart
// In _checkAuthStateAndNavigate()
final timeoutFuture = Future.delayed(
  const Duration(seconds: 3),
  () {
    if (!_hasNavigated) {
      _navigateToError('Connection timeout. Please check your internet.');
    }
  },
);
```

### Error States

| Error Type | User Message | Action |
|------------|--------------|--------|
| Timeout (3s) | "Connection timeout. Please check your internet." | Navigate to auth with retry |
| Auth failed | "Authentication failed. Please try again." | Navigate to auth |
| Network error | "Unable to connect. Check your connection." | Navigate to auth with retry |
| Unknown | "An error occurred during startup." | Navigate to auth |

---

## Optional Enhancement: Subtle Particle Effect

Per the design spec, a subtle particle/grain effect can be added for polish. This is **optional for MVP** but can be implemented as follows:

```dart
// In build() method, wrap the logo with a Stack
Stack(
  children: [
    // Optional grain texture
    Positioned.fill(
      child: Opacity(
        opacity: 0.03, // Very subtle
        child: Image.asset(
          'assets/images/grain_texture.png',
          repeat: ImageRepeat.repeat,
          fit: BoxFit.none,
        ),
      ),
    ),
    
    // Logo (existing)
    Center(
      child: FadeTransition(
        opacity: _fadeAnimation,
        child: Text('milo', ...),
      ),
    ),
  ],
)
```

---

## Accessibility

| Aspect | Implementation |
|--------|----------------|
| Semantics | Logo has `semanticsLabel: "Milo, Loading"` |
| Screen reader | Announces "Loading Milo" on screen entry |
| Reduced motion | Skip fade animation if `MediaQuery.disableAnimations` |

```dart
// Respect reduced motion preference
final disableAnimations = MediaQuery.of(context).disableAnimations;

final opacity = disableAnimations
    ? 1.0 // Show immediately
    : _fadeAnimation; // Animate

FadeTransition(
  opacity: AlwaysStoppedAnimation(opacity is double ? opacity : null) 
    ?? opacity as Animation<double>,
  child: Text('milo', ...),
)
```

---

## Testing Considerations

### Unit Tests
- Minimum display time enforced (800ms)
- Navigation logic based on auth state
- Onboarding status check
- Timeout triggers after 3s

### Widget Tests
- Splash screen renders logo
- Fade-in animation completes
- Background color is correct
- Logo typography matches spec

### Integration Tests
- **Authenticated + Onboarded:** Routes to `/chat`
- **Authenticated + Not Onboarded:** Routes to `/onboarding/taste-quiz`
- **Unauthenticated:** Routes to `/auth`
- **Timeout:** Shows error after 3s
- **Minimum Display:** Never navigates before 800ms

### Example Test

```dart
testWidgets('Splash screen shows for at least 800ms', (tester) async {
  final startTime = DateTime.now();
  
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authStateProvider.overrideWith((ref) => 
          const AsyncValue.data(AuthStateValue.authenticated(mockUser))
        ),
      ],
      child: const MaterialApp(home: SplashScreen()),
    ),
  );

  // Fast-forward through animation
  await tester.pumpAndSettle();

  final elapsed = DateTime.now().difference(startTime);
  expect(elapsed.inMilliseconds, greaterThanOrEqualTo(800));
});
```

---

## File Structure

```
lib/features/onboarding/
├── presentation/
│   ├── splash_screen.dart          # Main SplashScreen widget
│   ├── auth_screen.dart            # Next screen (unauthenticated)
│   └── taste_quiz_screen.dart      # Next screen (authenticated, not onboarded)
└── data/
    └── onboarding_repository.dart  # Onboarding status checks
```

---

## Dependencies

```yaml
# pubspec.yaml
dependencies:
  flutter_riverpod: ^2.5.0
  google_fonts: ^6.1.0
  go_router: ^13.0.0
  riverpod_annotation: ^2.3.0

dev_dependencies:
  riverpod_generator: ^2.3.0
  build_runner: ^2.4.0
```

---

## Design System Alignment

Per **DESIGN.md — Cinematic Noir**:

| Principle | Implementation |
|-----------|----------------|
| **The Digital Auteur** | Minimalist, cinema-inspired splash with large-format wordmark |
| **The Void** | `#0E0E0E` background creates infinite depth |
| **Typography as Editorial** | Manrope Bold at 48px with generous letter spacing (+0.5px) |
| **Intentional Asymmetry** | Centered logo breaks from rigid grid, feels curated |
| **No-Line Rule** | No borders, no dividers — pure tonal simplicity |

---

## Performance Considerations

| Aspect | Strategy |
|--------|----------|
| Animation | Single `FadeTransition` — lightweight, GPU-accelerated |
| Auth check | Runs in background, doesn't block UI |
| Minimum display | `Future.delayed` — no busy loops |
| Memory | No image assets (unless grain texture added) |
| Frame budget | 60fps maintained — simple widget tree |

---

## Summary

The Splash Screen is the first touchpoint of the Milo experience. It:
- Creates a **premium brand moment** with the Milo wordmark
- **Intelligently routes** users based on auth and onboarding state
- **Respects timing** with an 800ms minimum and 3s timeout
- **Handles errors gracefully** with retry options
- **Aligns with Cinematic Noir** design principles

This screen sets the tone for the entire app — minimal, intentional, and user-focused.
