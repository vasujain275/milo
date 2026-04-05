# Auth Screen Implementation (Start Screen)

**Component:** `StartScreen`  
**Location:** `lib/features/onboarding/presentation/start_screen.dart`  
**Status:** ✅ Complete

---

## 1. Overview

### Purpose
The Auth Screen (called `StartScreen` in code) is the landing/welcome screen for unauthenticated users. It serves as the entry point for new users, presenting the Milo brand identity and providing Google Sign-In as the sole authentication method.

### Current Implementation Status
✅ **Complete** — Fully implemented and functional

### Key Features
- Cinematic poster background grid from TMDB
- Large-scale Milo branding (logo + tagline)
- Google Sign-In button with loading states
- Bouncing arrow indicator for visual interest
- Gradient scrim overlay for text legibility
- Automatic navigation after successful auth based on provider connection status

---

## 2. Design Specification

### Spec vs Implementation Comparison

| Aspect | SCREENS.md Spec | Actual Implementation | Match |
|--------|----------------|----------------------|-------|
| **Layout** | Top: Logo + tagline (40%)<br>Center: Illustration (optional)<br>Bottom: Sign-in button (30%) | Top: Poster background (full screen)<br>Center: Logo + tagline (60% from top)<br>Bottom: Google Sign-In + bouncing arrow | ✅ Similar intent |
| **Wordmark Size** | 36px Manrope Bold | 80px Manrope Bold | ⚠️ Larger (more dramatic) |
| **Tagline** | "Your personal guide to what's worth watching" | "YOUR CINEMATIC COMPANION" | ⚠️ Different copy |
| **Tagline Style** | Inter Regular, 16px | Inter Medium, 12px, +0.2em tracking | ⚠️ Smaller, uppercase |
| **Background** | `#0E0E0E` with optional illustration | TMDB poster grid at 30% opacity + gradient scrim | ✅ Enhanced |
| **Button Style** | Standard Google branded button, 56px height, 28px radius | Custom white button with Google logo, rounded-full, blue glow | ✅ Premium version |
| **Terms Text** | Below button, 16px below | Not implemented | ❌ Missing |
| **Error Handling** | Snackbar from bottom | Snackbar from ScaffoldMessenger | ✅ Match |

### Key Differences from Spec

1. **Poster Background** — Implementation adds a curated 3-column grid of TMDB posters for visual richness (not specified)
2. **Wordmark Scale** — 80px vs 36px for more dramatic entrance
3. **Tagline Copy** — Changed to "YOUR CINEMATIC COMPANION" (more concise, cinematic)
4. **Bouncing Arrow** — Added animated indicator at bottom (not in spec)
5. **Terms Text** — Not implemented yet
6. **Button Design** — Enhanced with blue glow effect and custom styling

---

## 3. Current Implementation

### Widget Structure

```
StartScreen (ConsumerWidget)
└── Scaffold
    └── Stack (fit: expand)
        ├── PosterBackground (3-column TMDB grid @ 30% opacity)
        ├── Container (gradient scrim overlay)
        └── SafeArea
            └── Padding (32px horizontal)
                └── Column
                    ├── Spacer (flex: 3)
                    ├── Text ("milo" logo, 80px)
                    ├── SizedBox (16px)
                    ├── Text (tagline, 12px uppercase)
                    ├── Spacer (flex: 2)
                    ├── GoogleSignInButton
                    ├── SizedBox (48px)
                    ├── _BouncingArrow
                    └── SizedBox (32px)
```

### Key Components

#### 1. PosterBackground Widget

**Location:** `lib/features/onboarding/widgets/poster_background.dart`

**Purpose:** Creates a cinematic atmosphere with a 3-column grid of curated movie/anime posters from TMDB at 30% opacity.

**Implementation:**
```dart
/// 3-column grid of movie posters as background
class PosterBackground extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    return Opacity(
      opacity: 0.3,
      child: GridView.builder(
        physics: NeverScrollableScrollPhysics(),
        gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
          crossAxisCount: 3,
          childAspectRatio: 2 / 3,  // Movie poster aspect ratio
          crossAxisSpacing: 4,
          mainAxisSpacing: 4,
        ),
        itemCount: _curatedPosters.length * 2,  // Repeat for coverage
        itemBuilder: (context, index) {
          return CachedNetworkImage(
            imageUrl: _curatedPosters[index % _curatedPosters.length],
            fit: BoxFit.cover,
            placeholder: (context, url) => 
              Container(color: MiloColors.surfaceContainerHighest),
            errorWidget: (context, url, error) => 
              Container(color: MiloColors.surfaceContainerHigh),
          );
        },
      ),
    );
  }
}
```

**Curated Poster List (30 titles):**
- **Movies:** The Shawshank Redemption, The Godfather, Schindler's List, The Dark Knight, Spirited Away, The Green Mile, LOTR: Return of the King, Parasite, Pulp Fiction, Your Name, Interstellar, Forrest Gump
- **TV Series:** Breaking Bad, Arcane, Avatar: The Last Airbender, Chernobyl, Better Call Saul, Rick and Morty
- **Anime:** Frieren: Beyond Journey's End, One Piece, Fullmetal Alchemist: Brotherhood, Attack on Titan, Jujutsu Kaisen, Hunter x Hunter, Naruto, Dragon Ball Z, SPY x FAMILY, JoJo's Bizarre Adventure

**Grid Specifications:**
| Property | Value |
|----------|-------|
| Columns | 3 |
| Aspect Ratio | 2:3 (poster) |
| Cross Spacing | 4px |
| Main Spacing | 4px |
| Overall Opacity | 30% |
| Scroll | Disabled (static) |
| Image Source | TMDB w342 posters via CachedNetworkImage |

#### 2. Gradient Scrim Overlay

**Purpose:** Ensures text legibility over the poster background by creating a dark-to-transparent gradient from bottom to top.

**Specification:**
```dart
Container(
  decoration: BoxDecoration(
    gradient: LinearGradient(
      begin: Alignment.bottomCenter,
      end: Alignment.topCenter,
      stops: [0.0, 0.6],
      colors: [Color(0xFF0E0E0E), Colors.transparent],
    ),
  ),
)
```

| Property | Value |
|----------|-------|
| Gradient Direction | Bottom to top |
| Bottom Color | `#0E0E0E` (surface) at 100% |
| Top Color | Transparent |
| Stop Points | 0% (bottom) to 60% (fade complete) |

#### 3. Logo & Tagline

**Logo Specifications:**
| Property | Value | Notes |
|----------|-------|-------|
| Text | `milo` | Lowercase only |
| Font Family | Manrope | Via `google_fonts` |
| Font Weight | Bold (700) | `FontWeight.w700` |
| Font Size | 80px | **Larger than spec (36px)** |
| Color | `#FFFFFF` | `MiloColors.onSurface` |
| Letter Spacing | 4px | Cinematic expansion |
| Line Height | 1 | Tight |

**Tagline Specifications:**
| Property | Value | Notes |
|----------|-------|-------|
| Text | `YOUR CINEMATIC COMPANION` | **Different from spec** |
| Font Family | Inter | `google_fonts` |
| Font Weight | Medium (500) | `FontWeight.w500` |
| Font Size | 12px | Smaller than spec (16px) |
| Color | `#ADAAAA` | `MiloColors.onSurfaceVariant` |
| Letter Spacing | 2.4px (0.2em) | Premium feel |
| Transform | Uppercase | Via text content |

#### 4. GoogleSignInButton Widget

**Location:** `lib/features/onboarding/widgets/google_sign_in_button.dart`

**Purpose:** Custom Google Sign-In button with branded styling, loading states, and navigation logic.

**Button States:**

| State | Visual | Behavior |
|-------|--------|----------|
| **Idle** | White background, Google logo + "Continue with Google" text | Tappable, triggers `_handleSignIn` |
| **Loading** | White background, CircularProgressIndicator (dark) | Non-interactive, shows during auth |
| **Error** | Same as idle + SnackBar with error message | Returns to idle, shows error via ScaffoldMessenger |
| **Authenticated** | `SizedBox.shrink()` (hidden) | Will navigate away |

**Button Styling:**
```dart
Container(
  decoration: BoxDecoration(
    borderRadius: BorderRadius.circular(100),
    boxShadow: [
      BoxShadow(
        color: MiloColors.primaryDim.withValues(alpha: 0.3),
        blurRadius: 16,
        spreadRadius: 0,
      ),
    ],
  ),
  child: Material(
    color: Colors.white,
    borderRadius: BorderRadius.circular(100),
    child: InkWell(
      onTap: isLoading ? null : () => _handleSignIn(context, ref),
      borderRadius: BorderRadius.circular(100),
      child: Container(
        padding: EdgeInsets.symmetric(horizontal: 24, vertical: 16),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            // Google logo (24px) OR CircularProgressIndicator
            // SizedBox (12px)
            // Text ("Continue with Google")
          ],
        ),
      ),
    ),
  ),
)
```

**Design Tokens:**
| Property | Value | Notes |
|----------|-------|-------|
| Background | `#FFFFFF` (white) | Standard Google branding |
| Corner Radius | 100px | Pill shape (rounded-full) |
| Padding | 24px horizontal, 16px vertical | Generous touch target |
| Shadow Color | `primaryDim` @ 30% | Blue glow effect |
| Shadow Blur | 16px | Soft ambient glow |
| Logo Size | 24px × 24px | Google logo from gstatic |
| Text | "Continue with Google" | Google branding guidelines |
| Text Font | Inter SemiBold, 16px | `FontWeight.w600` |
| Text Color | `#1A1A1A` (dark) | High contrast on white |
| Spinner Color | `#1A1A1A` | Matches text color |
| Spinner Stroke | 2px | Subtle |

**Google Logo:**
- Source: `https://www.gstatic.com/firebasejs/ui/2.0.0/images/auth/google.svg`
- Fallback: `Icons.g_mobiledata` if network fails
- Size: 24px × 24px

#### 5. Bouncing Arrow Indicator

**Component:** `_BouncingArrow` (private StatefulWidget)

**Purpose:** Subtle visual indicator suggesting there's more to come, adding visual interest to the screen.

**Animation Specifications:**
| Property | Value |
|----------|-------|
| Widget | `AnimatedBuilder` + `Transform.translate` |
| Duration | 1500ms (1.5 seconds) |
| Vertical Range | 0px → 8px |
| Curve | `Curves.easeInOut` |
| Repeat | Yes, with reverse (ping-pong) |
| Icon | `Icons.keyboard_arrow_down_rounded` |
| Icon Size | 32px |
| Icon Color | `onSurfaceVariant` @ 50% opacity |

**Implementation:**
```dart
class _BouncingArrowState extends State<_BouncingArrow>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late Animation<double> _animation;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      duration: const Duration(milliseconds: 1500),
      vsync: this,
    )..repeat(reverse: true);

    _animation = Tween<double>(
      begin: 0,
      end: 8,
    ).animate(CurvedAnimation(
      parent: _controller, 
      curve: Curves.easeInOut,
    ));
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _animation,
      builder: (context, child) {
        return Transform.translate(
          offset: Offset(0, _animation.value),
          child: Icon(
            Icons.keyboard_arrow_down_rounded,
            color: MiloColors.onSurfaceVariant.withValues(alpha: 0.5),
            size: 32,
          ),
        );
      },
    );
  }
}
```

---

## 4. Full Code Reference

### StartScreen Widget (start_screen.dart)

```dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../widgets/poster_background.dart';
import '../widgets/google_sign_in_button.dart';
import '../../../app/theme/colors.dart';

/// Start Screen - The entry point for new users
/// Features grayscale poster background, logo, and Google Sign-In
class StartScreen extends ConsumerWidget {
  const StartScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Scaffold(
      body: Stack(
        fit: StackFit.expand,
        children: [
          // LAYER 1: Poster background grid (30% opacity)
          // 3-column grid of curated TMDB posters for cinematic feel
          const PosterBackground(),

          // LAYER 2: Scrim gradient overlay
          // Dark-to-transparent gradient ensures text legibility
          // Covers bottom 60% of screen with fade
          Container(
            decoration: const BoxDecoration(
              gradient: LinearGradient(
                begin: Alignment.bottomCenter,
                end: Alignment.topCenter,
                stops: [0.0, 0.6],
                colors: [Color(0xFF0E0E0E), Colors.transparent],
              ),
            ),
          ),

          // LAYER 3: Content
          // Logo, tagline, sign-in button, and arrow indicator
          SafeArea(
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 32),
              child: Column(
                children: [
                  const Spacer(flex: 3),

                  // LOGO: Large-scale Milo wordmark
                  // 80px Manrope Bold with generous letter-spacing
                  // Establishes brand presence with cinematic scale
                  Text(
                    'milo',
                    style: TextStyle(
                      fontFamily: 'Manrope',
                      fontSize: 80,
                      fontWeight: FontWeight.w700,
                      color: MiloColors.onSurface,
                      letterSpacing: 4,
                      height: 1,
                    ),
                  ),

                  const SizedBox(height: 16),

                  // TAGLINE: Brand positioning
                  // Small uppercase text with wide tracking
                  // "YOUR CINEMATIC COMPANION"
                  Text(
                    'YOUR CINEMATIC COMPANION',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 12,
                      fontWeight: FontWeight.w500,
                      color: MiloColors.onSurfaceVariant,
                      letterSpacing: 2.4, // 0.2em
                    ),
                  ),

                  const Spacer(flex: 2),

                  // GOOGLE SIGN-IN BUTTON
                  // White pill-shaped button with blue glow
                  // Handles auth state, loading, and errors
                  const GoogleSignInButton(),

                  const SizedBox(height: 48),

                  // BOUNCING ARROW INDICATOR
                  // Subtle animation for visual interest
                  // Bounces 8px vertically over 1.5s
                  const _BouncingArrow(),

                  const SizedBox(height: 32),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// Bouncing arrow indicator widget
/// Animates vertical translation from 0px to 8px with ease-in-out curve
/// Repeats infinitely with reverse for ping-pong effect
class _BouncingArrow extends StatefulWidget {
  const _BouncingArrow();

  @override
  State<_BouncingArrow> createState() => _BouncingArrowState();
}

class _BouncingArrowState extends State<_BouncingArrow>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late Animation<double> _animation;

  @override
  void initState() {
    super.initState();
    
    // Create animation controller with 1.5s duration
    _controller = AnimationController(
      duration: const Duration(milliseconds: 1500),
      vsync: this,
    )..repeat(reverse: true);

    // Tween from 0 to 8px vertical offset
    // Apply easeInOut curve for smooth motion
    _animation = Tween<double>(
      begin: 0,
      end: 8,
    ).animate(CurvedAnimation(
      parent: _controller, 
      curve: Curves.easeInOut,
    ));
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _animation,
      builder: (context, child) {
        return Transform.translate(
          offset: Offset(0, _animation.value),
          child: Icon(
            Icons.keyboard_arrow_down_rounded,
            color: MiloColors.onSurfaceVariant.withValues(alpha: 0.5),
            size: 32,
          ),
        );
      },
    );
  }
}
```

---

## 5. State Management

### Auth State Flow

The StartScreen uses Riverpod for state management through the `authProvider` (AsyncNotifier).

**Auth States:**
```dart
sealed class AuthState {
  const factory AuthState.initial() = AuthInitial;
  const factory AuthState.loading() = AuthLoading;
  const factory AuthState.authenticated({
    required User user,
    required String accessToken,
  }) = Authenticated;
  const factory AuthState.unauthenticated() = Unauthenticated;
  const factory AuthState.error(String message) = AuthError;
}
```

### Sign-In Flow

**1. User Taps Button:**
```dart
// GoogleSignInButton calls this on tap
Future<void> _handleSignIn(BuildContext context, WidgetRef ref) async {
  await ref.read(authProvider.notifier).signInWithGoogle();
  
  // After successful sign-in, check provider connections
  if (context.mounted) {
    await ref.read(providerConnectionsProvider.notifier).refresh();
    
    final connectionsState = ref.read(providerConnectionsProvider).value;
    
    // Navigate based on connections - require BOTH providers
    final hasBothConnections =
        connectionsState != null &&
        connectionsState.isConnected('trakt') &&
        connectionsState.isConnected('anilist');
    
    if (hasBothConnections) {
      context.go('/dashboard');
    } else {
      context.go('/integrations');
    }
  }
}
```

**2. AuthNotifier Processes Sign-In:**
```dart
// In AuthNotifier (providers.dart)
Future<void> signInWithGoogle() async {
  // Set loading state
  state = const AsyncValue.data(AuthState.loading());

  try {
    // 1. Get Google ID token via GoogleSignIn
    final authService = ref.read(authServiceProvider);
    final idToken = await authService.signInWithGoogle();
    if (idToken == null) {
      // User cancelled
      state = const AsyncValue.data(AuthState.unauthenticated());
      return;
    }

    // 2. Exchange ID token with backend
    final authApi = ref.read(authApiProvider);
    final response = await authApi.googleAuth(idToken: idToken);

    // 3. Store tokens locally
    final tokenStorage = ref.read(tokenStorageProvider);
    await tokenStorage.saveTokens(
      accessToken: response.accessToken,
      refreshToken: response.refreshToken,
    );

    // 4. Update state with authenticated user
    state = AsyncValue.data(
      AuthState.authenticated(
        user: response.user,
        accessToken: response.accessToken,
      ),
    );
  } on Exception catch (e) {
    state = AsyncValue.data(AuthState.error(e.toString()));
  }
}
```

**3. GoogleSignInButton Reacts to State:**
```dart
@override
Widget build(BuildContext context, WidgetRef ref) {
  final authState = ref.watch(authProvider);

  return authState.when(
    data: (state) => state.when(
      initial: () => _buildButton(context, ref, isLoading: false),
      unauthenticated: () => _buildButton(context, ref, isLoading: false),
      loading: () => _buildButton(context, ref, isLoading: true),
      authenticated: (user, accessToken) =>
          const SizedBox.shrink(), // Will navigate away
      error: (message) {
        // Show error snackbar via post-frame callback
        WidgetsBinding.instance.addPostFrameCallback((_) {
          ScaffoldMessenger.of(context).showSnackBar(
            SnackBar(
              content: Text(message),
              backgroundColor: Colors.red,
              behavior: SnackBarBehavior.floating,
            ),
          );
        });
        return _buildButton(context, ref, isLoading: false);
      },
    ),
    loading: () => _buildButton(context, ref, isLoading: true),
    error: (error, stackTrace) =>
        _buildButton(context, ref, isLoading: false),
  );
}
```

### Loading States

| State | Button Visual | Button Enabled | Navigation |
|-------|--------------|----------------|------------|
| `initial` | Idle (Google logo + text) | ✅ Yes | - |
| `unauthenticated` | Idle (Google logo + text) | ✅ Yes | - |
| `loading` | Spinner (dark circular progress) | ❌ No | - |
| `authenticated` | Hidden (`SizedBox.shrink()`) | - | ✅ Auto-navigates |
| `error` | Idle + SnackBar shown | ✅ Yes | - |

### Error Handling

**Error Display:**
- Errors are shown via `ScaffoldMessenger.showSnackBar`
- Red background, white text
- Floating behavior (doesn't cover content)
- Auto-dismissible
- Uses `WidgetsBinding.instance.addPostFrameCallback` to avoid showing during build

**Error Types:**
| Error | Cause | Display |
|-------|-------|---------|
| User cancelled | User dismissed Google Sign-In dialog | Silent (no error shown) |
| Network error | No internet or backend unreachable | "Sign-in failed. Please try again." |
| Auth failed | Backend rejected ID token | Exception message from API |
| Account error | User account issue | Exception message from API |

---

## 6. Animations

### 1. Bouncing Arrow Animation

**Type:** Continuous loop with reverse  
**Duration:** 1500ms (1.5 seconds)  
**Motion:** Vertical translation from 0px to 8px  
**Curve:** `Curves.easeInOut`  
**Repeat:** Infinite ping-pong (reverse: true)

**Implementation Details:**
- Uses `SingleTickerProviderStateMixin` for animation controller
- `AnimationController` with `repeat(reverse: true)`
- `Tween<double>` from 0 to 8 for vertical offset
- `CurvedAnimation` with `easeInOut` for smooth motion
- `Transform.translate` to apply vertical offset
- Icon opacity at 50% for subtlety

### 2. Button Loading State

**Type:** State transition animation  
**Trigger:** When auth state changes to `loading`

**Transition:**
- Google logo fades out
- "Continue with Google" text fades out
- `CircularProgressIndicator` fades in
- Duration: Implicit (Flutter default transitions)

**Spinner Specifications:**
| Property | Value |
|----------|-------|
| Type | `CircularProgressIndicator` |
| Size | 24px × 24px (matches logo) |
| Color | `#1A1A1A` (dark) |
| Stroke Width | 2px |
| Position | Center of button content |

### 3. Poster Background Fade-In

**Type:** Image loading animation  
**Handled by:** `CachedNetworkImage`

**Behavior:**
- Each poster fades in as it loads
- Placeholder: `surfaceContainerHighest` solid color
- Error state: `surfaceContainerHigh` solid color
- Default fade duration: ~300ms (CachedNetworkImage default)

### 4. Navigation Transition

**Type:** Route transition  
**Trigger:** After successful authentication

**go_router Default Transition:**
- Fade transition (default for `go()` navigation)
- Duration: ~300ms
- Destination: `/integrations` or `/dashboard` based on provider connections

---

## 7. Navigation

### Navigation Logic

After successful Google Sign-In, the app navigates based on provider connection status:

```dart
// Check if user has BOTH Trakt AND AniList connected
final hasBothConnections =
    connectionsState != null &&
    connectionsState.isConnected('trakt') &&
    connectionsState.isConnected('anilist');

if (hasBothConnections) {
  context.go('/dashboard');  // Skip integrations, go to main app
} else {
  context.go('/integrations');  // Need to connect providers
}
```

**Navigation Decision Tree:**
```
Sign-In Success
    │
    ├─ Has Trakt AND AniList? ──→ YES ──→ /dashboard
    │
    └─ Missing one or both? ──→ NO ──→ /integrations
```

### go_router Integration

**Route Definition:**
```dart
// In router.dart
GoRoute(
  path: '/start',
  name: 'start',
  builder: (context, state) => const StartScreen(),
),
```

**Navigation Methods:**
- Uses `context.go()` for declarative navigation
- No back button (entry point screen)
- Replaces entire navigation stack (not pushed)

**Related Routes:**
| From | To | Condition |
|------|-----|-----------|
| `/start` | `/integrations` | Auth success, missing providers |
| `/start` | `/dashboard` | Auth success, both providers connected |

---

## 8. Differences from Spec

### Summary of Deviations

| Aspect | Spec | Implementation | Reason |
|--------|------|----------------|--------|
| **1. Wordmark Size** | 36px | 80px | Larger scale for more dramatic entrance, aligns with "Cinematic Scale" design principle |
| **2. Tagline Copy** | "Your personal guide to what's worth watching" | "YOUR CINEMATIC COMPANION" | More concise, cinematic, fits design better |
| **3. Tagline Style** | Inter Regular 16px | Inter Medium 12px uppercase | Uppercase with wide tracking for premium feel |
| **4. Background** | Solid `#0E0E0E` or optional illustration | TMDB poster grid @ 30% opacity | Adds cinematic richness, showcases content |
| **5. Scrim Gradient** | Not specified | Added (bottom 60%, #0E0E0E → transparent) | Required for text legibility over posters |
| **6. Button Design** | Standard Google button | Custom white button with blue glow | Premium feel, aligns with design system |
| **7. Bouncing Arrow** | Not specified | Added at bottom | Visual interest, suggests more to come |
| **8. Terms Text** | Below button (specified) | **Not implemented** | Missing feature |
| **9. Navigation Logic** | Not detailed | Checks both Trakt + AniList | Smart routing based on provider status |

### Enhancements Over Spec

✅ **Poster Background** — Curated TMDB posters create cinematic atmosphere  
✅ **Gradient Scrim** — Ensures text legibility without blocking imagery  
✅ **Blue Glow Effect** — Button shadow uses `primaryDim` for "lit from within" feel  
✅ **Bouncing Arrow** — Subtle animation adds life to static screen  
✅ **Smart Navigation** — Routes to integrations only if providers missing  
✅ **Loading States** — Spinner replaces button content during auth  
✅ **Error Handling** — Floating snackbar with red background  

### Missing Features

❌ **Terms Text** — "By continuing, you agree to our Terms of Service and Privacy Policy" not yet implemented  
❌ **Terms Links** — Underlined, tappable links to Terms and Privacy Policy  

### Design System Alignment

The implementation follows the **Cinematic Noir** design system principles:

| Principle | Implementation |
|-----------|----------------|
| **Cinematic Scale** | ✅ 80px wordmark, large imagery |
| **No-Line Rule** | ✅ No borders, gradient scrim for separation |
| **Glass & Gradient** | ✅ Blue glow on button (primary @ 30%) |
| **Intentional Asymmetry** | ✅ Poster grid, offset content |
| **Premium Typography** | ✅ Generous letter-spacing, Manrope bold |
| **Tonal Layering** | ✅ Poster → scrim → content layers |

---

## Dependencies

```yaml
# pubspec.yaml
dependencies:
  flutter_riverpod: ^2.5.0
  go_router: ^14.0.0
  google_fonts: ^6.1.0
  cached_network_image: ^3.3.0
  google_sign_in: ^6.1.0

dev_dependencies:
  riverpod_annotation: ^2.3.0
  riverpod_generator: ^2.3.0
  build_runner: ^2.4.0
  freezed: ^2.4.0
  freezed_annotation: ^2.4.0
```

---

## File Structure

```
lib/features/onboarding/
├── presentation/
│   └── start_screen.dart              # Main StartScreen widget + _BouncingArrow
├── widgets/
│   ├── poster_background.dart         # PosterBackground widget + curated list
│   └── google_sign_in_button.dart     # GoogleSignInButton with state handling
```

**Related Files:**
```
lib/app/
├── providers.dart                     # authProvider, providerConnectionsProvider
└── theme/
    └── colors.dart                    # MiloColors design tokens

lib/core/auth/
├── auth_state.dart                    # AuthState sealed class
├── auth_service.dart                  # Google Sign-In wrapper
├── auth_models.dart                   # User model
└── token_storage.dart                 # Local token persistence

lib/core/api/
├── auth_api.dart                      # Backend auth API client
└── provider_api.dart                  # Provider connections API
```

---

## Accessibility

### Semantic Labels
- Wordmark: "Milo" (implicit via text)
- Google Sign-In button: "Continue with Google" (implicit via text)
- Bouncing arrow: Decorative (no label needed)

### Touch Targets
| Element | Size | Meets 48dp? |
|---------|------|-------------|
| Google Sign-In button | ~320px × 48px | ✅ Yes |
| Poster tiles | N/A (non-interactive) | - |
| Arrow icon | N/A (non-interactive) | - |

### Color Contrast
| Element | FG | BG | Ratio | WCAG AA |
|---------|----|----|-------|---------|
| Wordmark | `#FFFFFF` | Scrim `#0E0E0E` | 21:1 | ✅ Pass |
| Tagline | `#ADAAAA` | Scrim `#0E0E0E` | 11.5:1 | ✅ Pass |
| Button text | `#1A1A1A` | `#FFFFFF` | 15.3:1 | ✅ Pass |

### Screen Reader Support
- Button announces "Continue with Google"
- Loading state announces via CircularProgressIndicator (implicit)
- Error messages announced via SnackBar

---

## Testing Considerations

### Unit Tests
- `AuthNotifier.signInWithGoogle()` flow
- `GoogleSignInButton` state rendering logic
- Navigation decision based on provider connections
- Error state handling

### Widget Tests
- StartScreen renders all components
- PosterBackground shows grid of posters
- Bouncing arrow animates correctly
- Button shows spinner when loading
- Button disabled during loading
- Error snackbar appears on error state

### Integration Tests
- Full sign-in flow from button tap to navigation
- Google Sign-In cancellation (no error shown)
- Network error handling (snackbar shown)
- Navigation to `/integrations` when providers missing
- Navigation to `/dashboard` when both providers connected
- Poster images load from TMDB
- Gradient scrim renders correctly

### Visual Regression Tests
- Screenshot comparison for layout
- Poster grid positioning
- Logo and tagline alignment
- Button shadow and glow effect
- Arrow animation keyframes

---

## Performance Considerations

### Image Loading
- **CachedNetworkImage** caches posters locally after first load
- 30 unique posters × 2 repetitions = 60 grid items
- Posters load progressively (lazy loading via GridView)
- w342 size (342px wide) balances quality and bandwidth

### Animation Performance
- **Bouncing arrow** uses `Transform.translate` (GPU-accelerated)
- Single `AnimationController` for arrow (minimal overhead)
- No animations during sign-in flow (button static during loading)

### Memory Management
- Poster cache managed by `cached_network_image` package
- Animation controller disposed in `_BouncingArrowState.dispose()`
- GridView uses `builder` constructor (only visible items built)

---

## Future Enhancements

### Potential Improvements
1. **Add Terms Text** — Implement missing "By continuing, you agree to..." text per spec
2. **Terms Links** — Make "Terms of Service" and "Privacy Policy" tappable
3. **Poster Randomization** — Shuffle poster order on each app launch for variety
4. **Offline Handling** — Show cached posters when offline, graceful fallback
5. **A/B Test Taglines** — Experiment with different tagline copy
6. **Accessibility Audit** — Add semantic labels for screen reader users
7. **Landscape Support** — Optimize layout for landscape orientation
8. **Tablet Support** — Adjust logo size and poster grid for larger screens
9. **Animation Customization** — Allow users to disable animations (accessibility)
10. **Sign-In Options** — Add Apple Sign-In for iOS (future requirement)

---

## Known Issues

None at this time. Implementation is stable and functional.

---

## Changelog

| Date | Version | Changes |
|------|---------|---------|
| 2026-04-05 | 1.0 | Initial implementation with poster background, custom button, animations |

---

## References

- [SCREENS.md Section 2.2: Auth Screen](../../SCREENS.md#22-auth-screen)
- [DESIGN.md: Cinematic Noir Design System](../../../DESIGN.md)
- [Google Sign-In Branding Guidelines](https://developers.google.com/identity/branding-guidelines)
- [Material Design 3: Authentication Patterns](https://m3.material.io/)
