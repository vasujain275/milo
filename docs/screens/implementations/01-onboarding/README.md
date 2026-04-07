# 01-Onboarding: User Onboarding Flow Implementation

**Version:** 0.1 (MVP)  
**Status:** Partial Implementation  
**Last Updated:** April 2026

---

## Overview

The onboarding flow guides new users from first launch through authentication, intent selection, taste profiling, and provider connection only when the selected intent requires it. This linear experience establishes the user's identity and initial taste profile before entering the main app.

**Flow Stages:**
1. **Splash Screen** — Brand display and authentication check
2. **Auth Screen** — Google Sign-In authentication
3. **Intent Screen** — One-tap content intent selection
4. **Taste Quiz** — Intent-first conversational quiz to build initial taste profile
5. **Provider Connection Screen** — AniList connection only for users who need it

Upon completion, users land on the **Chat Tab** as their home screen.

**Key Feature: Intent-Based Onboarding**
- Users choose Movies & TV / Anime / A bit of both up front
- Western-only users go straight to the quiz
- Content intent is the source of truth for onboarding routing
- Provider connection is gated by intent, not by a quiz answer or flow-state flag

---

## Flow Diagram

```
┌─────────────────┐
│  App Launch     │
│  (New User)     │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│ Splash Screen   │──────┐
│  - Show branding│      │ Check auth state
│  - Check auth   │      │ & onboarding status
└────────┬────────┘      │
         │               │
         │ Not authenticated
         ▼               │
┌─────────────────┐      │
│  Auth Screen    │      │
│  - Google SSO   │      │
│  - Terms link   │      │
└────────┬────────┘      │
         │               │
         │ Authenticated │
         ▼               │
┌─────────────────┐      │
│ Provider Connect│      │ Conditional step
│ - AniList OAuth │      │ Required for anime_only/mixed
│ - No skip       │      │
└────────┬────────┘      │
         │               │
          │ Connected     │
         ▼               │
┌─────────────────┐      │
│  Taste Quiz     │      │
│  - Adapts based │      │ Quiz changes based
│    on intent    │      │ on selected intent
│  - 7-10 Qs      │      │
│  - No skip      │      │
└────────┬────────┘      │
         │               │
         │ Quiz complete │
         ▼               │
┌─────────────────┐      │
│   Chat Tab      │      │
│  (Main App)     │      │
└─────────────────┘      │
         ▲               │
         │               │
         └───────────────┘
          Returning users
```

**Decision Points:**
- **Splash** → Auth check determines next screen
- **Provider Connect** → Only shown when required by intent
- **Taste Quiz** → Adapts questions based on selected intent
- **Returning users** → Route based on onboarding completion and required AniList connection

---

## Implementation Status

| Screen | Status | File Path | Notes |
|--------|--------|-----------|-------|
| **Splash Screen** | ❌ Not Implemented | `presentation/splash_screen.dart` | Needs creation |
| **Auth Screen** | ✅ Implemented | `presentation/start_screen.dart` | Uses `StartScreen` widget |
| **Provider Connection** | ❌ Not Implemented | `presentation/provider_connection_screen.dart` | Conditional by intent |
| **Taste Quiz** | ❌ Not Implemented | `presentation/taste_quiz_screen.dart` | Intent-first quiz flow |
| **Quiz Complete** | ❌ Not Implemented | `presentation/quiz_complete_screen.dart` | Transition to main app |

**Supporting Widgets:**
| Widget | Status | File Path | Purpose |
|--------|--------|-----------|---------|
| `PosterBackground` | ✅ Exists | `widgets/poster_background.dart` | Cinematic background treatment |
| `GoogleSignInButton` | ✅ Exists | `widgets/google_sign_in_button.dart` | Branded auth button |
| `QuizQuestionCard` | ❌ Needed | `widgets/quiz_question_card.dart` | Question display container |
| `MovieChoiceGrid` | ❌ Needed | `widgets/movie_choice_grid.dart` | Multi-select title picker |
| `MiloReaction` | ❌ Needed | `widgets/milo_reaction.dart` | Animated feedback on answers |

---

## File Structure

**Target directory layout:**

```
app/lib/features/onboarding/
├── presentation/
│   ├── splash_screen.dart          # NEW - Initial brand screen
│   ├── start_screen.dart           # EXISTS - Google Sign-In
│   ├── provider_connection_screen.dart  # NEW - AniList connection
│   ├── taste_quiz_screen.dart      # NEW - Main quiz flow (adapts to anime flag)
│   └── quiz_complete_screen.dart   # NEW - Celebration & transition
├── widgets/
│   ├── poster_background.dart      # EXISTS - Background treatment
│   ├── google_sign_in_button.dart  # EXISTS - Branded auth button
│   ├── quiz_question_card.dart     # NEW - Question container
│   ├── movie_choice_grid.dart      # NEW - Title selection grid
│   └── milo_reaction.dart          # NEW - Feedback animation
├── domain/
│   └── quiz_models.dart            # NEW - Question/Answer models
└── data/
    └── quiz_repository.dart        # NEW - Question data source
```

**Related files outside this feature:**
```
app/lib/features/providers/
└── presentation/
    └── integrations_screen.dart    # EXISTS - Used POST-onboarding only
```

---

## Design Tokens

All onboarding screens follow the **Cinematic Noir** design system with these key tokens:

### Colors (from `MiloColors`)

| Token | Hex | Usage |
|-------|-----|-------|
| `surface` | `#0E0E0E` | Background (The Void) |
| `surfaceContainerLow` | `#131313` | Card backgrounds |
| `surfaceContainerHigh` | `#262626` | Interactive elements (buttons, cards) |
| `primary` | `#84ADFF` | Progress indicators, CTAs |
| `primaryDim` | `#0070EA` | Gradient accents |
| `onSurface` | `#FFFFFF` | Primary text |
| `onSurfaceVariant` | `#ADAAAA` | Secondary text, metadata |
| `outlineVariant` | `#2A2A2A` | Subtle borders (at 15% opacity) |

### Typography

| Element | Font | Weight | Size | Tracking |
|---------|------|--------|------|----------|
| Wordmark (Splash) | Manrope | Bold (700) | 48px | +0.5px |
| Tagline (Auth) | Inter | Regular (400) | 16px | 0 |
| Quiz Questions | Inter | Medium (500) | 20px | 0 |
| Button Labels | Inter | Medium (500) | 16px | +0.02em |
| Terms Text | Inter | Regular (400) | 12px | 0 |

### Spacing & Layout

| Element | Value | Purpose |
|---------|-------|---------|
| Screen Padding (Horizontal) | 16px | Standard content inset |
| Section Spacing | 32px - 48px | Vertical breathing room |
| Button Height | 56px | Standard touch target |
| Button Corner Radius | 28px | Pill shape for primary CTAs |
| Card Corner Radius | 4px | Poster/card corners (0.25rem) |
| Quiz Progress Bar Height | 3px | Top indicator |

### Animation Timings

| Context | Duration | Easing |
|---------|----------|--------|
| Standard Transition | 300ms | `ease-out` |
| Emphasis (Quiz Answer) | 600ms | `ease-in-out` |
| Stagger Delay (Options) | 100ms | Per item |
| Splash → Next Screen | 300ms | Fade cross-dissolve |

### Special Effects

**Glassmorphism (Provider Connect)**
- Background: `surfaceContainerLow` at 60% opacity
- Backdrop Blur: 20px
- Border: `outlineVariant` at 12% opacity

**Button Glow (Primary CTA)**
- Outer Glow: 12px blur, `primaryDim` at 30% opacity
- Applied on hover/active state

**Scrims (Over Imagery)**
- Gradient: Black to transparent, 60% → 0%
- Height: 40% from bottom of image

---

## State Management

All onboarding flows use **Riverpod** for state management:

### Auth State

```dart
// Providers needed:
final authStateProvider = StateNotifierProvider<AuthNotifier, AuthState>(...);
final isAuthenticatedProvider = Provider<bool>(...);
```

**States:**
- `AuthState.initial` → Splash screen
- `AuthState.unauthenticated` → Show Auth screen
- `AuthState.authenticated` → Check onboarding status
- `AuthState.error(message)` → Show error snackbar

### Quiz Progress

```dart
// Providers needed:
final quizProgressProvider = StateNotifierProvider<QuizProgressNotifier, QuizProgress>(...);
final currentQuestionProvider = Provider<QuizQuestion?>(...);
final quizAnswersProvider = StateProvider<Map<String, dynamic>>(...);
```

**States:**
- `QuizProgress(current: 1, total: 10)` → Progress bar display
- `QuizProgress.complete()` → Transition to provider connect

### Provider Connection Status

```dart
// Providers (in providers feature):
final connectedProvidersProvider = StateNotifierProvider<ConnectedProvidersNotifier, List<Provider>>(...);
final onboardingCompleteProvider = Provider<bool>(...);
```

**States:**
- `[]` → No providers connected
- `[Provider(...)]` → One or more providers connected
- Used to determine if user can skip provider connect

---

## Navigation

Onboarding screens use **go_router** for navigation. Routes are isolated from main app navigation.

### Route Definitions

```dart
// In app/lib/app/router/routes.dart
GoRoute(
  path: '/splash',
  name: 'splash',
  builder: (context, state) => const SplashScreen(),
),
GoRoute(
  path: '/auth',
  name: 'auth',
  builder: (context, state) => const StartScreen(),
),
GoRoute(
  path: '/provider-connections',
  name: 'provider-connections',
  builder: (context, state) => const ProviderConnectionScreen(),
),
GoRoute(
  path: '/quiz',
  name: 'quiz',
  builder: (context, state) => const TasteQuizScreen(),
),
GoRoute(
  path: '/quiz-complete',
  name: 'quiz-complete',
  builder: (context, state) => const QuizCompleteScreen(),
),
```

### Navigation Flow

| From | To | Trigger | Method |
|------|-----|---------|--------|
| Splash | Auth | Not authenticated | `context.go('/auth')` |
| Splash | Provider Connect | Authenticated, provider screen not shown | `context.go('/provider-connections')` |
| Splash | Quiz | Authenticated, provider shown, not onboarded | `context.go('/quiz')` |
| Splash | Chat | Authenticated, onboarded | `context.go('/chat')` |
| Auth | Provider Connect | Sign-in success | `context.go('/provider-connections')` |
| Provider Connect | Quiz | Connected | `context.go('/quiz')` |
| Quiz | Quiz Complete | All questions answered | `context.go('/quiz-complete')` |
| Quiz Complete | Chat | Auto-transition (1s delay) | `context.go('/chat')` |

**Special Cases:**
- **Back button disabled** → All onboarding screens prevent back navigation via `WillPopScope`
- **Deep links** → Redirected to splash if user not authenticated/onboarded
- **Error states** → Stay on current screen, show retry option
- **Returning users** → Splash checks `content_intent` to route appropriately

---

## Design References

- **SCREENS.md** Section 2: Onboarding Flow (lines 1-400 cover detailed specs)
- **DESIGN.md**: Cinematic Noir design system principles
- **MOBILE.md** Section 5: Onboarding implementation patterns

---

## Implementation Notes

### Splash Screen

**Requirements:**
- 800ms minimum display time (brand impression)
- 3s maximum before showing error state
- Fade transition to next screen (300ms)
- Check auth + onboarding status in parallel

**Technical approach:**
```dart
// Use Future.delayed + FutureBuilder
// Check authState and onboardingComplete providers
// Route based on combined state
```

### Provider Connection Screen

**Requirements:**
- Show before taste quiz (after Google Auth)
- Explain anime feature gating clearly
- OAuth flow for AniList
- Required AniList connection for anime_only and mixed intents
- Persist `content_intent` after selection

**Technical approach:**
```dart
// Track connection state
final animeEnabled = ref.watch(animeEnabledProvider);

// On connect:
// 1. Launch AniList OAuth
// 2. Store token in provider_tokens
// 3. Set content_intent = anime_only or mixed
// 4. Navigate to quiz

// No skip path for anime_only / mixed intents
// Western_only users do not require AniList
```

### Taste Quiz

**Requirements:**
- Linear flow, no back button
- Progress bar updates on each answer
- **ADAPTS based on selected intent**
- Staggered animation for options (100ms delay)
- Support 3 question types:
  1. Single choice (buttons)
  2. Multi-select grid (title cards)
  3. Slider (preference intensity)

**Intent-First Logic:**
```dart
final intent = ref.watch(onboardingIntentProvider);
final questions = await ref.read(quizRepositoryProvider).fetchQuestions(
  intent: intent,
);
```

**Data model:**
```dart
class QuizQuestion {
  final String id;
  final String text;
  final QuestionType type;
  final List<QuizOption> options;
  final bool required;
  final bool requiresIntent;  // Hide if the selected intent does not match
}
```

**Note:** Provider Connection Screen is a NEW implementation, not reusing IntegrationsScreen (which is used for post-onboarding provider management).

---

## Testing Strategy

### Unit Tests
- Quiz state management (question progression)
- Answer validation
- Onboarding completion logic

### Widget Tests
- Each screen renders correctly
- Navigation triggers on button taps
- Error states display properly

### Integration Tests
- Full onboarding flow from splash → chat
- Required AniList connection flow for anime_only and mixed users
- Connect AniList flow (anime enabled)
- Quiz adaptation based on anime flag
- Auth error handling

**Test files location:**
```
test/features/onboarding/
├── presentation/
│   ├── splash_screen_test.dart
│   ├── start_screen_test.dart
│   ├── taste_quiz_screen_test.dart
│   └── quiz_complete_screen_test.dart
├── widgets/
│   ├── quiz_question_card_test.dart
│   └── movie_choice_grid_test.dart
└── data/
    └── quiz_repository_test.dart
```

---

## Future Enhancements

**Post-MVP:**
- No onboarding skip option
- Quiz answers as conversational messages (chat-like UI)
- Provider connection progress indicator
- Onboarding re-entry for taste profile updates
- A/B test different quiz question sets
- Analytics tracking for drop-off points

---

## Related Documentation

| Document | Section | Purpose |
|----------|---------|---------|
| `SCREENS.md` | Section 2 | Full onboarding specifications |
| `DESIGN.md` | All | Cinematic Noir design system |
| `MOBILE.md` | Section 5 | Implementation patterns |
| `00-layout/README.md` | All | Global chrome (hidden during onboarding) |

---

**Next Steps:**
1. Implement `SplashScreen` with auth check logic
2. Create `ProviderConnectionScreen` with AniList OAuth
3. Update `content_intent` in user state on selection
4. Create quiz data models and repository
5. Build `TasteQuizScreen` with anime-aware question flow
6. Wire up navigation flow in `go_router`
7. Add tests for each component
