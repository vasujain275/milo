# Flutter-Code.md (Beginner Map for Milo)

This is **not** an academic report.
This is a practical, noob-friendly code map for understanding Milo Flutter app.

You said you know basic Dart only, so this doc explains:
- what each folder/file does
- which classes/functions matter
- why each piece exists
- how state moves end-to-end
- where to edit if you change behavior

---

## 0) Fast mental model (read first)

Milo frontend architecture is basically:

1. **Bootstrap** (`main.dart`) starts app + Riverpod
2. **Root app** (`app/app.dart`) builds Material router app
3. **Router gate** (`app/lib/app/router.dart`) decides who can open which route
4. **Global providers** (`app/providers.dart`) wire auth, API, profile, provider connections
5. **Feature modules** (`features/*`) do actual UI + behavior
6. **Core infra** (`core/*`) does API/auth/cache/utils

Rule of thumb:
- UI screens are mostly in `features/**/presentation`
- state logic in `controller` or `providers`
- server calls in `data/*_api.dart`
- orchestration/fallback in `data/*_repository.dart`

---

## 1) Folder structure with purpose

## `app/lib/main.dart`
- App entrypoint.
- Calls `runApp(ProviderScope(child: MiloApp()))`.
- Sets system UI and portrait lock.

Why: initialize app before any widgets/providers run.

---

## `app/lib/app/` (app shell + cross-cutting)

### `app/lib/app/app.dart`
- `MiloApp` root widget.
- Uses `routerProvider` to build `MaterialApp.router`.
- Applies `MiloTheme.dark`.

Why: one root place to plug router/theme.

### `app/lib/app/router.dart`
- All route definitions (`/splash`, `/`, `/intent`, `/quiz`, `/anilist-connect`, `/trakt-connect`, `/home/*`).
- Core redirect gate logic using auth + onboarding + provider links.
- Uses `StatefulShellRoute.indexedStack` for tabbed `/home` sections.

Why: central navigation truth, so feature code does not invent random route checks.

### `app/lib/app/providers.dart`
Main dependency + global state graph.
Important providers/classes:
- `tokenStorageProvider`
- `apiClientProvider`
- `authApiProvider`
- `authServiceProvider`
- `authProvider` (`AuthNotifier`)
- `providerApiProvider`
- `providerConnectionsProvider` (`ProviderConnectionsNotifier`)
- `profileApiProvider`
- `profileRepositoryProvider`
- `profileScreenProvider` (`ProfileScreenNotifier`)

Why: one place to wire services and global app state.

### `app/lib/app/shell/*`
- `main_shell.dart`: common scaffold for home tabs.
- `milo_top_bar.dart`: top app bar.
- `milo_bottom_nav.dart`: bottom nav.
- `connection_indicator.dart`: dot showing connection state (`connected/connecting/disconnected/error`).

Why: keep home-screen chrome reusable and consistent.

### `app/lib/app/theme/*`
- `app_theme.dart`: full dark `ThemeData`
- `colors.dart`: color constants
- `typography.dart`: `Manrope + Inter` text theme

Why: centralized design system.

---

## `app/lib/core/` (infra layer)

### `app/lib/core/api/`
- `api_client.dart`: Dio setup + base URL resolution + auth interceptor + 401 refresh + user-facing error classification.
- `auth_api.dart`: `/auth/google`, `/auth/refresh`, logout endpoints.
- `provider_api.dart`: provider OAuth connect/disconnect/list endpoints.
- `provider_models.dart`: provider connection models.

Why: all networking policy in one layer.

### `app/lib/core/auth/`
- `auth_service.dart`: Google sign-in integration.
- `token_storage.dart`: secure local token storage.
- `auth_state.dart`: auth state model.
- `auth_models.dart`: auth payload models.

Why: separate identity/session concerns from UI.

### `app/lib/core/cache/`
- `discover_cache.dart`
- `profile_cache.dart`
- `library_cache.dart`

All are temp-file JSON snapshot caches.

Why: fallback state during network failures.

### `app/lib/core/utils/`
- `string_utils.dart`: HTML cleanup extension (`cleanHtml()`).

Why: small reusable utility logic.

---

## `app/lib/features/` (product modules)

### Onboarding
- files in `features/onboarding/**`
- handles splash decision, intent selection, quiz, AniList connect.

### Discover
- files in `features/discover/**`
- recommendation feed + user actions.

### Titles
- files in `features/titles/**`
- popup + detail screens for title-specific context/actions.

### Chat
- files in `features/chat/**`
- chat screen, message model, SSE streaming run lifecycle, actionable chat cards.

### Library
- files in `features/library/**`
- watch history view, filtering, offline snapshot fallback.

### Profile
- files in `features/profile/**`
- profile snapshot, memory, taste mix, provider linked state UI.

---

## 2) Riverpod in this project (what + why)

Milo uses Riverpod in layered way:

### A) `Provider` for dependency injection
Examples:
- `apiClientProvider`
- `authApiProvider`
- `profileRepositoryProvider`
- `discoverRepositoryProvider`

Why: build reusable objects once and inject cleanly.

### B) `AsyncNotifierProvider` / `FutureProvider` for async truth
Examples:
- `authProvider`
- `providerConnectionsProvider`
- `profileScreenProvider`
- `onboardingStatusProvider`
- `titleDetailProvider(titleId)`

Why: standard loading/error/data model.

### C) `StateNotifierProvider` for feature state machines
Examples:
- `quizNotifierProvider`
- `discoverControllerProvider`
- `libraryControllerProvider`
- `chatControllerProvider`

Why: user actions map to explicit methods (`load`, `refresh`, `submit`, `send`, etc.).

### D) `StateProvider` for tiny ephemeral state
Examples:
- `connectionStatusProvider`
- `chatComposerDraftProvider`

Why: small temporary state, lightweight.

### E) Invalidation pattern
Used a lot:
- `ref.invalidate(onboardingStatusProvider)` after intent/quiz transitions
- invalidate provider connections when required

Why: force recompute after important side effects.

---

## 3) Router + gate flow (critical)

Main file: `app/lib/app/router.dart`

Gate inputs:
- `authProvider`
- `onboardingStatusProvider`
- `providerConnectionsProvider`

Behavior summary:
- unauthenticated users cannot enter protected routes.
- authenticated users are forced through onboarding steps if incomplete.
- home routes (`/home/*`) are allowed only after required setup.

Typical gating chain:
1. auth?
2. content intent selected?
3. if anime/mixed intent: AniList linked?
4. quiz done?
5. then `/home/discover`

Also `SplashScreen._checkAuthAndOnboarding` in onboarding does first UX decision with same logic.

---

## 4) Auth/session flow

Key files:
- `app/lib/app/providers.dart` (`AuthNotifier`)
- `app/lib/core/api/auth_api.dart`
- `app/lib/core/auth/auth_service.dart`
- `app/lib/core/auth/token_storage.dart`

Flow:
1. app starts, `authProvider` builds.
2. if local tokens exist, refresh via `/auth/refresh`.
3. on refresh success -> authenticated.
4. on failure -> clear tokens -> unauthenticated.
5. Google sign-in flow:
   - get Google ID token
   - exchange at `/auth/google`
   - save backend access+refresh token

In `ApiClient` interceptor:
- protected request adds bearer token.
- on 401, tries refresh once and retries original request.

Why design: users don’t need to re-login constantly, and auth logic stays centralized.

---

## 5) Onboarding module deep map

Key files:
- `app/lib/features/onboarding/presentation/splash_screen.dart`
- `app/lib/features/onboarding/presentation/start_screen.dart`
- `app/lib/features/onboarding/presentation/intent_screen.dart`
- `app/lib/features/onboarding/presentation/anilist_connection_screen.dart`
- `app/lib/features/onboarding/presentation/taste_quiz_screen.dart`
- `app/lib/features/onboarding/providers/quiz_provider.dart`
- `app/lib/features/onboarding/data/quiz_repository.dart`
- `app/lib/features/onboarding/data/models/quiz_models.dart`

State pieces:
- `onboardingStatusProvider`
- `setOnboardingIntentProvider`
- `quizNotifierProvider` (`QuizNotifier`)

Flow:
1. Splash checks auth + onboarding + provider connections.
2. Intent screen saves one of: `western_only`, `anime_only`, `mixed`.
3. If AniList required and missing -> connect screen.
4. AniList OAuth start/complete in provider connections notifier.
5. Quiz loads questions, user answers, submits.
6. On submit success -> invalidate onboarding status -> go discover home.

Failure handling:
- quiz load error has retry UI (`_buildQuizLoadError`).
- submit errors surface message.
- if backend says AniList required, route back to connect screen.

Why onboarding exists: collect minimum personalization/context before discover feed.

---

## 6) Discover module deep map

Key files:
- `app/lib/features/discover/controller/discover_controller.dart`
- `app/lib/features/discover/data/discover_repository.dart`
- `app/lib/features/discover/data/discover_api.dart`
- `app/lib/features/discover/data/discover_models.dart`
- `app/lib/features/discover/presentation/discover_screen.dart`
- `app/lib/features/discover/presentation/widgets/discover_card_sheet.dart`

State model (`DiscoverState`):
- `feed: AsyncValue<DiscoverFeed>`
- `activeAction: DiscoverActionSubmission?`

Flow:
1. controller constructor auto `retry()` feed load.
2. refresh uses `AsyncLoading.copyWithPrevious` to preserve old feed while loading.
3. action submit (`save/hide/block/...`) goes through one pipeline.
4. on action success, UI feedback shown; hide/block removes card from feed locally.

Offline fallback:
- in `DiscoverRepository._getFeed`:
  - network success -> write cache
  - network failure -> try cache read -> return stale feed if exists
  - non-network failure -> rethrow

Why design:
- keep discover responsive and resilient.
- action handling centralized, not duplicated in widgets.

---

## 7) Titles module deep map

Key files:
- `app/lib/features/titles/data/title_detail_providers.dart`
- `app/lib/features/titles/data/title_detail_repository.dart`
- `app/lib/features/titles/data/title_detail_api.dart`
- `app/lib/features/titles/data/title_detail_models.dart`
- `app/lib/features/titles/presentation/title_popup_dialog.dart`
- `app/lib/features/titles/presentation/title_detail_screen.dart`

Flow:
1. open title popup from discover/library/related areas.
2. popup/detail fetches async detail via `titleDetailProvider(titleId)`.
3. while detail pending, fallback card metadata is used.
4. title action buttons still call discover action pipeline.

Why design:
- popup and full detail screen share data source.
- single action pipeline avoids mismatch.

---

## 8) Chat module deep map

Key files:
- `app/lib/features/chat/controller/chat_controller.dart`
- `app/lib/features/chat/data/chat_api_repository.dart`
- `app/lib/features/chat/models/chat_models.dart`
- `app/lib/features/chat/presentation/chat_screen.dart`
- `app/lib/features/chat/widgets/chat_widgets.dart`

State model (`ChatState`):
- `messages`
- `isLoading`
- `isSending`
- `error`

Send lifecycle:
1. optimistic user message append.
2. send to backend (`POST /chat/messages`) get `runId`.
3. create assistant placeholder message.
4. open SSE stream (`GET /chat/runs/{runId}/events`).
5. process `message.delta` chunks with small flush timer.
6. finalize on `message.completed`.

Actionable card flows:
- recommendation card actions
- memory proposal confirm/dismiss
- confirm action cards
- title cards open popup and can handoff

Handoff mechanism:
- `chatComposerDraftProvider` carries one-shot draft from discover/library/titles to chat.

Why design:
- chat is stream-first state machine, not static request-response.

---

## 9) Library module deep map

Key files:
- `app/lib/features/library/controller/library_controller.dart`
- `app/lib/features/library/data/watch_history_api.dart`
- `app/lib/features/library/data/library_models.dart`
- `app/lib/features/library/presentation/library_screen.dart`
- `app/lib/core/cache/library_cache.dart`

State (`LibraryState`):
- `items`
- `isLoading`
- `isStale`
- `error`
- `statusFilter`
- `domainFilter`

Flow:
1. controller auto-loads history on construct.
2. repository fetches watch history.
3. local filter chips only change derived view, not source list.
4. pull-to-refresh triggers `loadLibrary`.

Offline fallback:
- network fail + cache exists => stale snapshot shown.
- no cache => error state.

Why design: preserve useful library data even when offline.

---

## 10) Profile module deep map

Key files:
- state wiring: `app/lib/app/providers.dart` (`ProfileScreenNotifier`)
- data: `app/lib/features/profile/data/profile_repository.dart`
- api: `app/lib/features/profile/data/profile_api.dart`
- models: `app/lib/features/profile/data/profile_models.dart`
- ui: `app/lib/features/profile/presentation/profile_screen.dart`
- cache: `app/lib/core/cache/profile_cache.dart`

State (`ProfileScreenState`):
- `profile`
- `isLoading`
- `isRefreshing`
- `isStale`
- `error`

Flow:
1. notifier build fetches profile snapshot.
2. refresh path preserves previous data while loading.
3. memory actions call API then refresh.
4. provider connections are refreshed separately and merged in UI.

Offline fallback:
- profile repo returns cached snapshot on network failure if available.
- UI shows stale snapshot hint.

Why design: identity/profile screen should not go blank during temporary network issues.

---

## 11) API + error policy details (important)

Key file: `app/lib/core/api/api_client.dart`

What it does:
- base URL auto-resolution for emulator/device/web + overrides.
- auth header injection.
- 401 refresh+retry flow.
- exception classification helpers:
  - `isNetworkFailure`
  - `isAuthFailure`
  - `userMessage`

Why this is valuable:
- same error handling style in all features.
- network outage is treated differently from auth expiry.

---

## 12) Cache policy details (truth vs fallback)

Cache files:
- `core/cache/discover_cache.dart`
- `core/cache/profile_cache.dart`
- `core/cache/library_cache.dart`

All follow same pattern:
- serialize JSON snapshot to temp file.
- read tolerant: missing/corrupt returns null.
- used only for fallback.

Important truth statement:
- backend remains canonical source of truth.
- cache is resilience layer, not full offline-first database sync.

---

## 13) Tests you already have (and what they prove)

Key test files:
- `app/test/core/utils/string_utils_test.dart`
- `app/test/features/discover/data/discover_models_test.dart`
- `app/test/features/library/data/library_models_test.dart`
- `app/test/features/titles/data/title_detail_models_test.dart`
- `app/test/features/onboarding/widgets/google_sign_in_button_test.dart`
- `app/test/features/discover/presentation/discover_screen_test.dart`
- `app/test/features/profile/presentation/profile_screen_test.dart`
- `app/test/widget_test.dart`

What this gives you:
- model parsing confidence
- key widget state rendering checks
- onboarding sign-in button state checks
- stale snapshot profile UI verification

Gap to know:
- chat tests not obvious here yet.

---

## 14) How to read this codebase as beginner (recommended order)

Read in this exact order:
1. `main.dart`
2. `app/app.dart`
3. `app/lib/app/router.dart`
4. `app/providers.dart`
5. one feature end-to-end (start with discover):
   - presentation -> controller -> repository -> api -> models
6. then onboarding
7. then profile/library
8. then chat last (most complex due streaming)

When confused, ask 3 questions for any file:
1. Is this UI, state, data, or infra?
2. Who calls this?
3. What state does it read/write?

---

## 15) Where to edit for common changes

### Change onboarding route logic
- `app/lib/app/router.dart`
- `app/lib/features/onboarding/presentation/splash_screen.dart`

### Change discover action behavior/messages
- `app/lib/features/discover/controller/discover_controller.dart`
- `app/lib/features/discover/presentation/widgets/discover_card_sheet.dart`

### Add stale badge in discover UI
- `app/lib/features/discover/presentation/discover_screen.dart`
- (data available in model `DiscoverFeed.isStale`)

### Change profile memory API behavior
- `app/lib/features/profile/data/profile_api.dart`
- `app/lib/features/profile/data/profile_repository.dart`
- `app/lib/features/profile/presentation/profile_screen.dart`

### Change chat stream behavior
- `app/lib/features/chat/controller/chat_controller.dart`
- `app/lib/features/chat/data/chat_api_repository.dart`

### Change theme globally
- `app/lib/app/theme/app_theme.dart`
- `app/lib/app/theme/colors.dart`
- `app/lib/app/theme/typography.dart`

---

## 16) Honest architecture limits (so you explain correctly)

- discover/profile/library offline is snapshot fallback, not full offline sync.
- chat flow is more complex and less test-covered compared to some other modules.
- some global app state still concentrated in `app/providers.dart` (big file).

---

## 17) 2-minute professor explanation script (simple)

“Flutter side starts with ProviderScope and GoRouter. Router enforces auth/onboarding/provider-link gates before user reaches home tabs. State is managed using Riverpod: async notifiers for server-driven state, state notifiers for feature workflows, and lightweight providers for ephemeral glue. Discover/Profile/Library use repository + temp snapshot cache fallback so UI still works on network drop. Chat is stream-based with SSE events and actionable cards. API client centralizes auth headers, 401 refresh retry, and user-facing error mapping. Backend remains source of truth; frontend cache is only resilience layer.”

---

## 18) File index (quick lookup)

### Bootstrap/app
- `app/lib/main.dart`
- `app/lib/app/app.dart`
- `app/lib/app/router.dart`
- `app/lib/app/providers.dart`

### Shell/theme
- `app/lib/app/shell/main_shell.dart`
- `app/lib/app/shell/milo_top_bar.dart`
- `app/lib/app/shell/milo_bottom_nav.dart`
- `app/lib/app/shell/connection_indicator.dart`
- `app/lib/app/theme/app_theme.dart`
- `app/lib/app/theme/colors.dart`
- `app/lib/app/theme/typography.dart`

### Core
- `app/lib/core/api/api_client.dart`
- `app/lib/core/api/auth_api.dart`
- `app/lib/core/api/provider_api.dart`
- `app/lib/core/auth/auth_service.dart`
- `app/lib/core/auth/token_storage.dart`
- `app/lib/core/cache/discover_cache.dart`
- `app/lib/core/cache/profile_cache.dart`
- `app/lib/core/cache/library_cache.dart`
- `app/lib/core/utils/string_utils.dart`

### Features
- `app/lib/features/onboarding/**`
- `app/lib/features/discover/**`
- `app/lib/features/titles/**`
- `app/lib/features/chat/**`
- `app/lib/features/library/**`
- `app/lib/features/profile/**`

### Tests
- `app/test/**`

---

## 19) Deep dive: poster grid on Google auth/start screen

Main files:
- `app/lib/features/onboarding/presentation/start_screen.dart`
- `app/lib/features/onboarding/widgets/poster_background.dart`
- `app/lib/features/onboarding/providers/quiz_provider.dart`
- `app/lib/features/onboarding/data/quiz_repository.dart`
- `app/lib/features/onboarding/data/models/onboarding_poster.dart`

### What user sees
On start screen, background looks like tilted wall of posters with dark scrim on top and CTA text/button in foreground.

### How it is built
In `StartScreen.build`:
- `Stack(fit: StackFit.expand)` builds full-screen layers.
- Back layer:
  - `Transform.scale(scale: 1.15)`
  - `Transform.rotate(angle: -0.05)`
  - `PosterBackground()`
- Front layer:
  - full-screen `Container` with bottom-heavy `LinearGradient` scrim.
- Foreground content:
  - logo, title, subtitle, Google button.

Why: poster wall gives content context instantly; scrim guarantees text readability.

### How poster data comes
`PosterBackground` is `ConsumerWidget` and watches `onboardingPostersProvider`.
Provider chain:
- `onboardingPostersProvider` -> `quizRepositoryProvider` -> `QuizRepository.getPosterFeed()`
- API request: `GET /onboarding/posters` with defaults `intent=mixed`, `limit=24`.
- response mapped into `OnboardingPoster` objects.

### How grid itself works
Inside `PosterBackground.build`:
- opacity wash: `Opacity(opacity: 0.3)`
- `GridView.builder` (non-scrollable)
- grid config:
  - `crossAxisCount: 3`
  - `childAspectRatio: 2/3` (poster ratio)
  - spacing `8 x 8`
- item count logic:
  - if no posters: 24 placeholders
  - else: `posterUrls.length * 2` (repeats list for denser wall)
- each tile:
  - `ClipRRect(borderRadius: 4)`
  - `CachedNetworkImage`
  - placeholder/error solid containers using theme surface colors.

### Is poster wall animated?
No explicit controller animation in poster background.
Motion feel comes from static transforms (scale + rotate), opacity, repetition, and gradient depth.

### What to edit if you want changes
- change poster density/ratio/spacing:
  - `poster_background.dart` (`crossAxisCount`, `childAspectRatio`, spacing, `_gridItemCount`)
- change scrim strength:
  - `start_screen.dart` gradient colors/stops
- change poster source intent/limit:
  - `quiz_repository.dart:getPosterFeed` defaults or provider call site

---

## 20) Deep dive: splash screen internals

Main file:
- `app/lib/features/onboarding/presentation/splash_screen.dart`

### Lifecycle sequence
1. `initState` creates two animation controllers:
   - `_animationController` (main fade+scale)
   - `_dotController` (infinite pulse)
2. starts pulse immediately (`repeat(reverse: true)`).
3. starts main intro animation (`forward()`).
4. calls async `_checkAuthAndOnboarding()`.

### Route decision sequence (`_checkAuthAndOnboarding`)
- waits fixed `2 seconds` first.
- reads `authProvider.future`.
- if authenticated:
  - reads `onboardingStatusProvider.future`
  - reads `providerConnectionsProvider.future`
  - computes next route:
    - completed -> `/home/discover`
    - no intent -> `/intent`
    - western_only -> `/quiz`
    - anime/mixed + AniList connected -> `/quiz`
    - else -> `/anilist-connect`
- any exception fallback route = `/`
- before navigation:
  - checks `mounted`
  - runs `_animationController.reverse()`
  - `context.go(nextRoute)`

### Visual animation details
- fade tween: `0.0 -> 1.0` with interval.
- scale tween: `0.9 -> 1.0`.
- glowing dot tween: `0.3 -> 1.0` affects opacity/shadow blur.
- widget structure uses `AnimatedBuilder + FadeTransition + ScaleTransition`.

### Important note
Splash does first-route UX decision. Router redirect still enforces rules globally later.
So splash is “first branch”, router is “always-on guard.”

### What to edit if you want changes
- splash duration/wait: `_checkAuthAndOnboarding` delay
- splash motion feel: tween values/curves/controllers
- route branching: same method plus router redirect for consistency

---

## 21) Full transition matrix (route + modal + hero)

## A) Router transitions (`app/lib/app/router.dart`)
- `/splash`: fade (`CustomTransitionPage`, ~800ms)
- `/`: fade (`CustomTransitionPage`, ~800ms)
- `/intent`: slide-up + fade (`CustomTransitionPage`, ~800ms)
- `/quiz`: slide-up + fade (`CustomTransitionPage`, ~800ms)
- `/anilist-connect`: slide-up + fade (`CustomTransitionPage`, ~800ms)
- `/trakt-connect`: slide-up + fade (`CustomTransitionPage`, ~800ms)
- `/home/discover`: `NoTransitionPage`
- `/home/library`: `NoTransitionPage`
- `/home/profile`: `NoTransitionPage`
- `/home/chat`: fade transition page

Why mixed strategy:
- onboarding gets directional motion (guided flow)
- stable home tabs mostly avoid transition noise
- chat gets subtle mode-switch emphasis

## B) Shell/tab behavior
Main files:
- `app/lib/app/shell/main_shell.dart`
- `app/lib/app/shell/milo_bottom_nav.dart`

- uses `StatefulShellRoute.indexedStack` to preserve tab state.
- `goBranch` switches tab branch.
- re-tapping active tab resets branch to initial location.
- bottom nav icon uses `AnimatedSwitcher` for selected icon swap.

## C) Title popup/detail transitions
Main files:
- `app/lib/features/titles/presentation/title_popup_dialog.dart`
- `app/lib/features/titles/presentation/title_motion.dart`
- `app/lib/features/titles/presentation/title_detail_screen.dart`

Flow:
1. Open popup via `showGeneralDialog`.
   - transition: fade + small scale.
   - animated blur from route animation.
2. Expand popup to full detail via `PageRouteBuilder`.
   - transition: fade + subtle scale.
3. Dismiss by drag-down or barrier tap.
4. Detail screen can pop on overscroll gesture.

## D) Hero transitions
Shared motion helpers in `title_motion.dart`:
- hero tags:
  - `poster_<titleId>`
  - `backdrop_<titleId>`
- `MaterialRectArcTween` for flight path.
- custom hero shuttle with slight opacity control.

Used by:
- discover hero card/tile
- title popup
- title detail screen

Why: spatial continuity from feed card -> popup -> detail.

---

## 22) Animation inventory by feature (what really animates)

## Onboarding
- splash: explicit controllers + fade/scale + pulsing dot.
- intent: `AnimatedContainer` for selected cards.
- AniList/Trakt connect screens:
  - staged entrance animation
  - slide+fade wrappers
  - press-scale button animation
  - loading spinner states
- taste quiz:
  - `AnimatedSwitcher` question/page transitions
  - animated progress bar
  - animated choice cards and overlays
  - tweened success icon pop

## Discover + Titles
- discover itself mostly static list/rail layout.
- title transitions carry most motion:
  - dialog fade/scale
  - blur animation
  - hero motion for poster/backdrop
  - gesture-driven drag close/expand

## Chat
- message stream behavior is data-dynamic, but UI animation is light.
- composer send button uses animated container based on focus.
- recommendation hidden/blocked state uses `AnimatedOpacity`.
- loading mostly via progress indicators.

## Library
- mostly static UI; state changes are content-level, not fancy motion.
- pull-to-refresh and loading indicators are main feedback.

## Profile
- mostly static.
- stale/refresh indicators and progress bars communicate state.

## Shell
- bottom nav icon swap uses `AnimatedSwitcher`.
- connection indicator pulses only during `connecting`.

### Design takeaway
App uses motion selectively:
- strong motion for onboarding and title transitions
- restrained motion for data-heavy utility surfaces (discover/library/profile/chat)

This keeps app readable and less distracting while still feeling polished.

---

## 23) Deep dive: title card slide-up / slide-down gestures (noob friendly)

Main file:
- `app/lib/features/titles/presentation/title_popup_dialog.dart`

Related file:
- `app/lib/features/titles/presentation/title_detail_screen.dart`

Think of popup like this:
- it is a card floating above dark backdrop
- you can drag card vertically
- drag direction controls intent:
  - **up** => expand to full detail page
  - **down** => dismiss popup

### A) Where gesture is captured
Inside popup build tree, the interactive area is wrapped with:
- `GestureDetector`
- callbacks used:
  - `onVerticalDragUpdate`
  - `onVerticalDragEnd`

Code refs:
- `title_popup_dialog.dart` around `_TitlePopupDialogState.build`
- drag handlers in block around lines where `_dragOffset` is updated and evaluated.

### B) State variables that drive drag behavior
In `_TitlePopupDialogState`, key local fields:
- `_dragOffset` (double): how far user has dragged card
- `_isExpanding` (bool): prevents duplicate expand actions while route push in progress

Mental model:
- `_dragOffset` is “current y movement memory.”
- each drag update adds/subtracts from it.
- UI uses this value to move and fade card in real time.

### C) Drag update logic (while finger is moving)
`onVerticalDragUpdate` does roughly:
1. read `details.delta.dy` (vertical movement since last frame)
2. add to `_dragOffset`
3. clamp value to safe min/max range
4. call `setState` so widget redraws with new transform/opacity

Why clamp?
- prevents absurd offsets
- keeps interaction predictable

### D) How card physically moves on screen
Popup content container uses:
- `Transform.translate(offset: Offset(0, _dragOffset))`

So when `_dragOffset` changes:
- positive offset => card moves down
- negative offset => card moves up

This is why drag feels “attached to finger.”

### E) How opacity changes during drag
Same drag value also drives fade amount (computed percent from absolute offset).
Then wrapped with `Opacity(...)`.

Effect:
- small drag: barely fades
- bigger drag: more fade
- gives natural cue that sheet is leaving current state

### F) Decision on finger release (`onVerticalDragEnd`)
When user lifts finger, code checks thresholds:

1. **If dragged down enough** (example: offset beyond dismiss threshold)
   - call `Navigator.pop(...)`
   - popup closes

2. **If dragged up enough** (offset beyond expand threshold)
   - call `_onExpand()`
   - this pushes `TitleDetailScreen` via `PageRouteBuilder`

3. **If drag not enough**
   - reset `_dragOffset` to 0
   - popup snaps back to original place

Why threshold approach?
- avoids accidental dismiss/expand on tiny scroll noise
- gives clear gesture intent separation

### G) What `_onExpand()` actually does
`_onExpand()` in popup state:
1. guard with `_isExpanding` so it runs once
2. push new route to `TitleDetailScreen`
3. use custom transition from `title_motion.dart` (`buildRouteTransition`)
4. when route completes, reset local expand flag

Result:
- popup gesture hands off into full page transition smoothly

### H) Slide-down from detail screen side
In full detail screen (`title_detail_screen.dart`), there is additional gesture-like escape:
- listens to scroll notifications
- if overscroll upward crosses threshold (e.g., `pixels < -60`), it pops route

This is not the same as popup drag, but gives consistent “pull to close/back” feeling.

### I) Why this implementation is beginner-friendly architecture
- gesture logic lives in popup widget state (local, easy to reason)
- transition logic extracted in `title_motion.dart` (reusable)
- route push/pop still normal Navigator behavior (no custom nav framework)
- thresholds make UX robust

### J) Where to tweak behavior safely
If you want to tune interaction:

1. Drag sensitivity / limits:
- `title_popup_dialog.dart` in `onVerticalDragUpdate`
- adjust clamp and multiplier logic

2. Expand/dismiss thresholds:
- `title_popup_dialog.dart` in `onVerticalDragEnd`

3. Snap-back behavior:
- same handler where `_dragOffset = 0` is set

4. Expand route feel (duration/curve/scale/fade):
- `app/lib/features/titles/presentation/title_motion.dart`
  - `routeTransitionDuration`
  - `routeCurve`
  - `buildRouteTransition(...)`

5. Hero continuity while expanding:
- `title_motion.dart` hero tags + tween/shuttle
- popup/detail hero widgets in:
  - `title_popup_dialog.dart`
  - `title_detail_screen.dart`

### K) Quick pseudo-code (for understanding)

```dart
onVerticalDragUpdate(details) {
  setState(() {
    _dragOffset = (_dragOffset + details.delta.dy).clamp(min, max);
  });
}

onVerticalDragEnd(details) {
  if (_dragOffset > dismissThreshold) {
    Navigator.pop(context);
  } else if (_dragOffset < -expandThreshold) {
    _onExpand();
  } else {
    setState(() => _dragOffset = 0);
  }
}
```

This pseudo-code is the whole idea behind the gesture UX.

---

If you want next, I can add Mermaid diagrams into this same doc for:
- router gate flow
- splash decision flow
- discover action loop
- title popup->detail transition path
- chat send/stream lifecycle
