# Milo State Flow (Practical Notes)

This doc is for quick understanding, not academic writing.
Goal: explain how state moves in app, what controls what, and why each piece exists.

---

## 0) Big picture (one-minute mental model)

Milo state is split into 4 layers:

1. **Route/Gate state** (who can go where)
2. **Feature state** (onboarding, discover, chat, library, profile, title actions)
3. **Network/auth state** (tokens, refresh, API errors)
4. **Local fallback state** (temp-file snapshots for discover/profile/library)

If you remember one thing:
- **Server is source of truth**
- **Riverpod notifiers/controllers drive UI state**
- **Router redirect is the main gatekeeper**
- **Temp caches keep UI usable on network failure**

---

## 1) App bootstrap + global gating

### Startup path
- `app/lib/main.dart: main()`
  - sets orientation/UI mode
  - wraps app in `ProviderScope`
- `app/lib/app/app.dart: MiloApp.build`
  - reads `routerProvider`
  - builds `MaterialApp.router`

### Main gatekeeper
- `app/lib/app/router.dart: routerProvider`
- `app/lib/app/router.dart: GoRouter.redirect (...)`

Router redirect checks three things:
1. auth (`authProvider`)
2. onboarding status (`onboardingStatusProvider`)
3. provider connections (`providerConnectionsProvider`)

Why this exists:
- prevents user from landing in `/home/*` before minimum setup
- keeps onboarding flow deterministic

### Splash does initial branch
- `app/lib/features/onboarding/presentation/splash_screen.dart: _checkAuthAndOnboarding`

It computes first destination:
- unauth -> `/`
- auth + done onboarding -> `/home/discover`
- missing intent -> `/intent`
- western_only intent -> `/quiz`
- anime/mixed and no AniList -> `/anilist-connect`
- anime/mixed + AniList connected -> `/quiz`

Why both splash + redirect exist:
- splash gives immediate UX decision on launch
- redirect enforces same rules on all later route changes

---

## 2) Global providers that shape most flows

Main file: `app/lib/app/providers.dart`

### Auth
- `authProvider` (`AuthNotifier.build`, `signInWithGoogle`, `signOut`)
- depends on:
  - `tokenStorageProvider`
  - `apiClientProvider`
  - `authApiProvider`
  - `authServiceProvider`

Why:
- central source of logged-in/out truth
- handles refresh and token cleanup behavior

### Provider connections (AniList/Trakt)
- `providerConnectionsProvider` (`ProviderConnectionsNotifier`)
  - `build`
  - `startOAuthFlow`
  - `completeOAuthFlow`
  - `disconnect`
  - `refresh`

Why:
- this is integration gate state
- onboarding and profile both depend on it

### Profile screen state (defined globally)
- `profileScreenProvider` (`ProfileScreenNotifier.build`, `refresh`)
- repository from `profileRepositoryProvider`

Why:
- profile needs shared auth/api/cache context
- stale fallback logic is centralized here

### Connection indicator state
- `app/lib/app/shell/connection_indicator.dart: connectionStatusProvider`

Why:
- tiny global status channel for top-bar connectivity cue

### How Riverpod is actually used in this app (important)

Milo uses Riverpod in a **layered dependency graph**, not random global variables.

#### A) Dependency injection layer (`Provider`)
Used to build app services once and inject everywhere.
Examples:
- `tokenStorageProvider`
- `apiClientProvider`
- `authApiProvider`
- `providerApiProvider`
- `profileRepositoryProvider`
- `discoverRepositoryProvider` (feature file)

Why:
- easy to swap/testing
- clean constructor chains
- no manual singleton plumbing in widgets

#### B) Async source-of-truth layer (`AsyncNotifierProvider` / `FutureProvider`)
Used where state comes from backend and can be loading/error/data.
Examples:
- `authProvider` (`AsyncNotifier<AuthState?>`)
- `providerConnectionsProvider`
- `profileScreenProvider`
- `titleDetailProvider(titleId)` (`FutureProvider.family`)
- `onboardingStatusProvider` (`FutureProvider`)

Why:
- UI can render loading/error/data directly from `AsyncValue`
- retry/invalidate flow is built-in and predictable

#### C) Local feature state-machine layer (`StateNotifierProvider`)
Used where screen has multi-step interaction state.
Examples:
- `quizNotifierProvider` (`QuizNotifier`)
- `discoverControllerProvider` (`DiscoverController`)
- `libraryControllerProvider` (`LibraryController`)
- `chatControllerProvider` (`ChatController`)

Why:
- explicit methods model user actions (`load`, `refresh`, `submit`, `setFilter`, `sendMessage`)
- state transitions are centralized in one class per feature

#### D) Ephemeral UI glue layer (`StateProvider`)
Used for tiny state that does not justify bigger notifier.
Examples:
- `connectionStatusProvider`
- `chatComposerDraftProvider` (handoff draft)

Why:
- lightweight transient state
- avoids over-engineering

#### E) Invalidation pattern (critical in app flow)
This app uses `ref.invalidate(...)` to force recomputation after important transitions.
Examples:
- onboarding intent set -> invalidate `onboardingStatusProvider`
- quiz submit success -> invalidate `onboardingStatusProvider`
- AniList-required submit failure -> invalidate `providerConnectionsProvider`
- profile memory edits -> refresh profile state provider

Why:
- keeps routing and feature gates synced with latest server state
- prevents stale gate decisions after user actions

#### F) Widget usage pattern
Most screens are `ConsumerWidget` / `ConsumerStatefulWidget`:
- read with `ref.watch(...)` for reactive rendering
- write with `ref.read(...notifier)` for actions

Common pattern in app:
- watch AsyncValue/provider in `build`
- call notifier method on button/pull-to-refresh
- notifier updates state -> widget rebuilds

This is why app state feels consistent across features: one Riverpod pattern repeated everywhere.

---

## 3) Onboarding flow (intent -> provider link -> quiz)

### Key files
- `app/lib/features/onboarding/providers/quiz_provider.dart`
- `app/lib/features/onboarding/data/quiz_repository.dart`
- `app/lib/features/onboarding/presentation/intent_screen.dart`
- `app/lib/features/onboarding/presentation/taste_quiz_screen.dart`
- `app/lib/features/onboarding/presentation/anilist_connection_screen.dart`

### State pieces
- `onboardingStatusProvider`
- `setOnboardingIntentProvider`
- `quizNotifierProvider` (`QuizNotifier`)

### Flow
1. User picks intent
   - `IntentScreen._selectIntent`
   - calls `setOnboardingIntentProvider(intent)`
   - invalidates onboarding status
2. If intent needs AniList and not linked
   - go `/anilist-connect`
3. AniList connect
   - `_connectAniList` -> OAuth start + callback complete
4. Quiz
   - `QuizNotifier.loadQuestions`
   - answer steps + nickname
   - `QuizNotifier.submitQuiz`
5. Success
   - invalidate onboarding status
   - go `/home/discover`

### Error/failure behavior
- quiz load fail -> visible retry state
  - `taste_quiz_screen.dart: _buildQuizLoadError`
- submit fail keeps user on quiz with error
- special case: server says AniList required -> route back to `/anilist-connect`

Why flow is shaped like this:
- app needs minimal identity + taste context before discover quality is acceptable

---

## 4) Discover flow (feed + actions + fallback)

### Key files
- `app/lib/features/discover/controller/discover_controller.dart`
- `app/lib/features/discover/data/discover_repository.dart`
- `app/lib/features/discover/data/discover_api.dart`
- `app/lib/features/discover/presentation/discover_screen.dart`
- `app/lib/features/discover/presentation/widgets/discover_card_sheet.dart`
- cache: `app/lib/core/cache/discover_cache.dart`

### State model
- `DiscoverController` owns:
  - `feed: AsyncValue<DiscoverFeed>`
  - `activeAction: DiscoverActionSubmission?`

### Flow
1. controller starts -> `retry()` auto-load feed
2. refresh/pull-to-refresh -> `refresh()`
3. user action (save/hide/block/etc.) -> `submitAction(...)`
4. action success:
   - message returned
   - some actions remove title from current feed (`hide`, `blockTitle`)
5. action failure:
   - error message surfaced

### Offline/stale behavior
Inside `DiscoverRepository._getFeed(...)`:
- network success -> write cache
- network failure only -> try `DiscoverCache.readFeed()`
- if cache exists -> return cached with `isStale: true`
- non-network failure -> rethrow

Why this exists:
- avoid blank discover surface when network drops
- still treat auth/server failures differently from connectivity failures

---

## 5) Title detail + title actions flow

### Key files
- `app/lib/features/titles/data/title_detail_providers.dart`
- `app/lib/features/titles/data/title_detail_repository.dart`
- `app/lib/features/titles/data/title_detail_api.dart`
- `app/lib/features/titles/presentation/title_popup_dialog.dart`
- `app/lib/features/titles/presentation/title_detail_screen.dart`

### State/data fetch
- `titleDetailProvider(titleId)` loads detail asynchronously
- popup/screen use fallback card data while detail fetch is pending

### Action behavior
- title action buttons call discover action pipeline
  - `discoverControllerProvider.notifier.submitAction(...)`

Why this coupling:
- discover and title action semantics must stay consistent
- one submission pipeline = less duplicated logic and consistent feedback

---

## 6) Library flow (history + filters + stale snapshot)

### Key files
- `app/lib/features/library/controller/library_controller.dart`
- `app/lib/features/library/data/watch_history_api.dart`
- `app/lib/features/library/presentation/library_screen.dart`
- cache: `app/lib/core/cache/library_cache.dart`

### State model
- `LibraryController` owns:
  - `items`
  - `isLoading`
  - `isStale`
  - `error`
  - `statusFilter`
  - `domainFilter`

### Flow
1. constructor auto calls `loadLibrary()`
2. repo fetches watch history from API
3. maps DTO -> `LibraryItem`
4. applies in-memory filters for UI chips

### Offline/stale behavior
- network success -> write cache
- network failure -> try cached history
- cached success => `isStale = true` and keep content visible
- if no cached data -> show error state

Why this exists:
- keep library usable in low connectivity
- preserve last known items instead of hard-failing screen

---

## 7) Profile flow (snapshot + memory + provider status)

### Key files
- state provider lives in `app/lib/app/providers.dart`
  - `ProfileScreenNotifier.build`
  - `ProfileScreenNotifier.refresh`
- data:
  - `app/lib/features/profile/data/profile_repository.dart`
  - `app/lib/features/profile/data/profile_api.dart`
- UI:
  - `app/lib/features/profile/presentation/profile_screen.dart`
- cache:
  - `app/lib/core/cache/profile_cache.dart`

### Flow
1. profile notifier loads snapshot (`repo.getProfile()`)
2. UI renders user/profile/memory/provider data
3. pull-to-refresh triggers:
   - profile refresh
   - provider connection refresh
4. memory actions (delete/update) call API then refresh

### Offline/stale behavior
- network failure path in repo returns cached snapshot (`isStale=true`) if available
- refresh failure with existing profile keeps old profile visible and marks stale
- UI shows stale hint banner

Why this exists:
- profile is identity-heavy; stale snapshot is better than blank identity screen

---

## 8) Chat flow (optimistic send + SSE stream)

### Key files
- `app/lib/features/chat/controller/chat_controller.dart`
- `app/lib/features/chat/data/chat_api_repository.dart`
- `app/lib/features/chat/presentation/chat_screen.dart`
- `app/lib/features/chat/widgets/chat_widgets.dart`

### State model
`ChatController` owns:
- `messages`
- `isLoading`
- `isSending`
- `error`

### Flow
1. constructor -> `loadConversation()`
2. send message:
   - optimistic append user message
   - call backend send -> get `runId`
   - open SSE stream (`streamRunEvents`)
   - append assistant deltas/cards progressively
3. user can stop run (`stopSending`)
4. action cards/memory proposals can be confirmed/dismissed

### Handoff flow from other features
- discover/library/title can seed chat draft
- draft provider:
  - `chatComposerDraftProvider` in chat controller file
- chat screen consumes draft one time and clears it

### Offline behavior
- no durable chat snapshot cache found
- failures surface as controller error

Why this exists:
- chat is stream-first interaction; state needs incremental token/card updates

---

## 9) API boundary + auth refresh lifecycle

### Key files
- `app/lib/core/api/api_client.dart`
- `app/lib/core/api/auth_api.dart`
- `app/lib/core/api/provider_api.dart`

### Request lifecycle
`ApiClient` does:
1. resolve base URL
2. add bearer token for protected routes
3. on `401`: attempt refresh once
4. if refresh success -> retry original request
5. if refresh fails -> clear tokens, bubble error

### Error classification helpers
`DioExceptionConnectionClassification` in `api_client.dart`:
- `isNetworkFailure`
- `isAuthFailure`
- `userMessage`

Why this exists:
- one shared error strategy across features
- avoids treating pure network outage like auth expiry

---

## 10) Cache layer details (what is cached exactly)

All three are temp-file JSON caches under system temp directory:
- discover: `milo_discover_feed_cache.json`
- profile: `milo_profile_snapshot_cache.json`
- library: `milo_library_watch_history_cache.json`

Files:
- `app/lib/core/cache/discover_cache.dart`
- `app/lib/core/cache/profile_cache.dart`
- `app/lib/core/cache/library_cache.dart`

Behavior pattern:
- read tolerant (missing/corrupt -> null)
- write best effort
- used only as fallback, not canonical truth

Why this matters for explanation:
- this is **resilience cache**, not full offline-first architecture

---

## 11) Backend tie-ins (high-level state ownership)

Router map entry:
- `api/cmd/api.go: API.setupRouter`

Important domains tied to app state:
- auth: `api/internal/auth/handler.go`
- provider links: `api/internal/providers/handler.go`
- discover: `api/internal/discover/handler.go`, `service.go`
- profile/memory: `api/internal/profile/handler.go`, `service.go`
- watch history/library data: `api/internal/watchhistory/service.go`

Simple way to explain to professor:
- frontend manages interaction state + presentation state
- backend owns user/media/provider truth and recommendation/action recording
- frontend fallback caches soften network failures

---

## 12) Per-feature quick state cheat sheet

### Onboarding
- owner: `quizNotifierProvider` + route guards
- key risk handled: incomplete setup

### Discover
- owner: `DiscoverController`
- key risk handled: feed load/action failures + network drop via stale cache

### Titles
- owner: `titleDetailProvider` + discover action pipeline
- key risk handled: detail fetch lag (fallback card data)

### Library
- owner: `LibraryController`
- key risk handled: network drop via cached history

### Profile
- owner: `ProfileScreenNotifier`
- key risk handled: preserve identity view with stale snapshot

### Chat
- owner: `ChatController`
- key risk handled: streaming lifecycle and action confirmations (no durable offline cache)

---

## 13) Honest limits (important when presenting)

- cache is temp snapshot, not durable offline DB sync
- chat has no equivalent stale cache fallback like discover/profile/library
- some route/provider checks are intentionally strict to keep graded flow stable

---

## 14) Suggested way to explain live (2-3 min)

1. Start with router gate: auth + onboarding + provider link.
2. Show discover as central state loop: load feed -> act -> update feed.
3. Show resilience story: discover/profile/library stale snapshot behavior.
4. Show chat as streaming state machine with SSE.
5. End with clear truth split: backend canonical, frontend reactive + fallback.

That framing usually makes architecture and grading flow easy to understand quickly.
