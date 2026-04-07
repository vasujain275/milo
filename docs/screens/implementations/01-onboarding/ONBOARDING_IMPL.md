# Onboarding Implementation Plan

**Version:** 0.1  
**Status:** Ready for Implementation  
**Last Updated:** April 2026

---

## 1. Purpose

This document is the implementation plan for replacing Milo's current universal AniList-first onboarding flow with an intent-based flow:

1. `western_only`
2. `anime_only`
3. `mixed`

This plan is intentionally implementation-heavy. It is meant to be used while changing the app and API, not as a high-level product brief.

It complements:

1. `docs/screens/implementations/01-onboarding/README.md`
2. `docs/screens/implementations/00-layout/README.md`
3. `docs/screens/implementations/02-home/README.md`
4. `MILO.md`
5. `docs/ARCHITECTURE.md`

---

## 2. Locked Decisions

These decisions are already settled and should be treated as requirements:

1. Onboarding is intent-based.
2. Intent source of truth lives on the `users` table.
3. `anime_only` and `mixed` require AniList before the quiz.
4. `western_only` must never be forced through AniList during onboarding.
5. Server-side metadata fetching remains the only supported model.
6. AniList is canonical for anime metadata.
7. TMDB is canonical for western movie and TV metadata.
8. Trakt remains history import and sync only.
9. There is no legacy-user migration requirement.
10. Redundant onboarding code should be removed rather than preserved.

---

## 3. Current State

### 3.1 App Flow Today

Current effective onboarding flow:

1. `/splash`
2. `/`
3. `/anilist-connect`
4. `/quiz`
5. `/home/chat`

Relevant files:

1. `app/lib/app/router.dart`
2. `app/lib/features/onboarding/presentation/splash_screen.dart`
3. `app/lib/features/onboarding/presentation/start_screen.dart`
4. `app/lib/features/onboarding/presentation/anilist_connection_screen.dart`
5. `app/lib/features/onboarding/presentation/taste_quiz_screen.dart`
6. `app/lib/features/onboarding/data/quiz_repository.dart`
7. `app/lib/features/onboarding/data/models/quiz_models.dart`
8. `app/lib/features/onboarding/providers/anime_enabled_provider.dart`
9. `app/lib/app/providers.dart`

Current behavior details:

1. `SplashScreen._checkAuthAndOnboarding()` routes by `completed` and `providerConnectionsShown`.
2. `GoogleSignInButton` currently drives authenticated users toward AniList onboarding.
3. `AniListConnectionScreen` is dual-purpose and allows skipping in onboarding mode.
4. Anime availability is still modeled as "AniList connected" instead of explicit user intent.

### 3.2 API Flow Today

Relevant files:

1. `api/cmd/api.go`
2. `api/internal/onboarding/handler.go`
3. `api/internal/onboarding/service.go`
4. `api/internal/onboarding/types.go`
5. `api/internal/onboarding/quiz_data.go`
6. `api/internal/adapters/postgres/migrations/00003_onboarding.sql`
7. `api/internal/adapters/postgres/queries/users.sql`
8. `api/internal/adapters/postgres/users.sql.go`
9. `api/internal/adapters/postgres/models.go`

Current onboarding contract:

1. `GET /onboarding/status`
2. `PUT /onboarding/nickname`
3. `POST /onboarding/provider-connections-shown`
4. `GET /onboarding/quiz/questions`
5. `GET /onboarding/quiz/content/:genre?content_intent=western_only|anime_only|mixed`
6. `POST /onboarding/quiz/submit`

Current backend gaps:

1. `OnboardingStatusResponse` does not include content intent.
2. `SubmitQuizRequest` does not persist content intent.
3. Quiz still contains a `content_type` concept even though it is now a first-class onboarding decision.
4. Anime onboarding options must come from AniList in `GetAnimeOptions()`.
5. `provider_connections_shown` is acting as flow state instead of real business state.

### 3.3 Redundant State To Remove

These should be removed as part of the first pass:

1. `users.provider_connections_shown`
2. `POST /onboarding/provider-connections-shown`
3. `users.anime_enabled`
4. App logic that treats AniList connection as the source of onboarding intent
5. Quiz-level `content_type` question if intent is already collected separately

---

## 4. Target Flow

### 4.1 New App Flow

Unauthenticated path:

1. `/splash`
2. `/`
3. Google sign-in
4. `/intent`
5. conditional branch:
6. `western_only` -> `/quiz`
7. `anime_only` -> `/anilist-connect` -> `/quiz`
8. `mixed` -> `/anilist-connect` -> `/quiz`
9. `/home/chat`

Authenticated but incomplete path:

1. `/splash`
2. fetch onboarding status
3. fetch provider connections
4. route by `content_intent` and AniList connection state

Completed path:

1. `/splash`
2. `/home/chat`

### 4.2 Routing Rules

1. If unauthenticated, go to `/`.
2. If authenticated and onboarding is complete, go to `/home/chat`.
3. If authenticated and `content_intent` is not set, go to `/intent`.
4. If authenticated and `content_intent == western_only`, go to `/quiz`.
5. If authenticated and `content_intent` is `anime_only` or `mixed`:
6. If AniList is connected, go to `/quiz`.
7. If AniList is not connected, go to `/anilist-connect`.

### 4.3 UX Goals

1. Western-only users should never see anime gating during onboarding.
2. Anime users should feel that anime is a first-class path, not an optional add-on.
3. Mixed users should be fully configured before quiz begins.
4. Route transitions should feel continuous, not like a sequence of hard redirects.
5. Back navigation should not dump users into stale splash or auth states.

---

## 5. Data Model Changes

### 5.1 Users Table

Update the onboarding schema in:

1. `api/internal/adapters/postgres/migrations/00003_onboarding.sql`

Target user fields:

1. `nickname`
2. `content_intent`
3. `onboarding_completed_at`

Remove:

1. `provider_connections_shown`
2. `anime_enabled`

Recommended `content_intent` values:

1. `western_only`
2. `anime_only`
3. `mixed`

Recommendation:

1. Store `content_intent` as a constrained text field or enum-like text with application validation.
2. Keep naming snake_case in the database and JSON values.

### 5.2 Generated Query Surface

Update:

1. `api/internal/adapters/postgres/queries/users.sql`
2. `api/internal/adapters/postgres/users.sql.go`
3. `api/internal/adapters/postgres/models.go`

Required query changes:

1. `GetUserByID` must return `content_intent`.
2. Add an update query for setting `content_intent`.
3. Remove read and write paths for `provider_connections_shown`.
4. Remove read and write paths for `anime_enabled` if they still exist in the generated model surface.

---

## 6. API Contract Changes

### 6.1 New Endpoint

Add:

1. `PUT /onboarding/intent`

Purpose:

1. Persist onboarding intent immediately after selection.
2. Make intent available before AniList gating and before the quiz starts.

Request:

```json
{
  "content_intent": "mixed"
}
```

Response:

```json
{
  "success": true,
  "data": {
    "content_intent": "mixed"
  }
}
```

### 6.2 Update `GET /onboarding/status`

Current status response is too small for the new flow.

Target response:

```json
{
  "success": true,
  "data": {
    "completed": false,
    "completed_at": null,
    "nickname": null,
    "content_intent": "mixed"
  }
}
```

Notes:

1. Do not include `provider_connections_shown`.
2. Do not include `anime_enabled`.
3. Provider connection state should continue to come from provider APIs, not be duplicated into onboarding status.

### 6.3 Remove `POST /onboarding/provider-connections-shown`

Reason:

1. It encodes temporary UI flow state instead of durable user state.
2. It is no longer needed once intent drives routing.

Files affected:

1. `api/cmd/api.go`
2. `api/internal/onboarding/handler.go`
3. `api/internal/onboarding/service.go`
4. app callers, especially `anilist_connection_screen.dart`

### 6.4 Simplify Quiz Submission

Keep `POST /onboarding/quiz/submit`, but make it do only what it should do:

1. persist nickname
2. persist quiz answers
3. derive user preferences from answers
4. mark onboarding complete

It should not:

1. infer or persist content intent
2. depend on provider-connections-shown flow state

### 6.5 Rename Content Options Endpoint

Current endpoint naming is inaccurate because it can return movies, TV, and anime:

1. current: `GET /onboarding/quiz/movies/:genre`

Recommended replacement:

1. `GET /onboarding/quiz/content/:genre`

Recommended response shape:

```json
{
  "success": true,
  "data": {
    "items": [
      {
        "id": "tmdb:movie:123",
        "provider": "tmdb",
        "title": "The Matrix",
        "poster_url": "https://...",
        "year": 1999,
        "content_type": "movie"
      }

      ,
      {
        "id": "anilist:456",
        "provider": "anilist",
        "title": "Frieren",
        "poster_url": "https://...",
        "year": 2023,
        "content_type": "anime"
      }
    ]
  }
}
```

Request contract:

1. `content_intent` is required.
2. `western_only` returns TMDB western movies/series only.
3. `anime_only` returns AniList anime only.
4. `mixed` returns both western and anime options.

Reason:

1. `MovieOption` is no longer an accurate name.
2. The endpoint should describe content, not just movies.

---

## 7. Backend Implementation Plan

### 7.1 Onboarding Types

Update `api/internal/onboarding/types.go`.

Add:

1. `ContentIntent` type
2. constants for `western_only`, `anime_only`, `mixed`
3. `SetIntentRequest`
4. `SetIntentResponse` if needed
5. `content_intent` on `OnboardingStatusResponse`

Rename for clarity where appropriate:

1. `MovieOption` -> `ContentOption`
2. `GetMovieOptionsResponse` -> `GetContentOptionsResponse`

### 7.2 Onboarding Service

Update `api/internal/onboarding/service.go`.

Implement:

1. `SetContentIntent(ctx, userID, intent)`
2. `GetOnboardingStatus()` returning `content_intent`
3. `SubmitQuiz()` without intent inference
4. `savePreferencesFromAnswers()` skipping removed question IDs cleanly

Remove:

1. `MarkProviderConnectionsShown()`
2. any dependency on `provider_connections_shown`

### 7.3 Onboarding Handler

Update `api/internal/onboarding/handler.go`.

Add:

1. handler for `PUT /onboarding/intent`

Remove:

1. handler for `POST /onboarding/provider-connections-shown`

Validate:

1. only accepted intent values are allowed
2. empty or invalid intent returns `400`

### 7.4 Quiz Data Cleanup

Update `api/internal/onboarding/quiz_data.go`.

Remove:

1. `content_type` question if present

Keep quiz focused on:

1. genres
2. themes
3. pacing
4. title picks
5. mood or welcome flavor if still useful

Reason:

1. intent is now collected before the quiz
2. the quiz should refine taste, not duplicate routing decisions

### 7.5 Onboarding Routes

Update `api/cmd/api.go`.

Target route set:

1. `GET /onboarding/status`
2. `PUT /onboarding/intent`
3. `PUT /onboarding/nickname`
4. `GET /onboarding/quiz/questions`
5. `GET /onboarding/quiz/content/:genre`
6. `POST /onboarding/quiz/submit`

### 7.6 Canonical Content Sourcing

Update `api/internal/onboarding/service.go` and any supporting provider clients.

Required sourcing rules:

1. western movie content -> TMDB
2. western TV content -> TMDB
3. anime content -> AniList
4. mixed content -> combine canonical results from both sides

Specific cleanup:

1. replace `GetAnimeOptions()` TMDB implementation with AniList-backed implementation
2. update `GetMixedContentOptions()` to combine AniList anime plus TMDB movie and TV results
3. rename option models to reflect cross-provider content

### 7.7 AniList Client Wiring

Update startup wiring so onboarding and metadata use the cached AniList path.

Files to inspect and update:

1. `api/cmd/main.go`
2. `api/internal/anilist/client.go`
3. `api/internal/anilist/cached_client.go`
4. `api/internal/metadata/service.go`

Goal:

1. all anime onboarding content should flow through the protected AniList path
2. no onboarding anime fetches should hit TMDB

---

## 8. App Implementation Plan

### 8.1 Add Intent Selection Screen

Create:

1. `app/lib/features/onboarding/presentation/intent_selection_screen.dart`

Responsibilities:

1. show three intent choices
2. persist selected intent via `PUT /onboarding/intent`
3. navigate immediately after success

Options:

1. `Movies & TV`
2. `Anime`
3. `A bit of both`

Recommended route:

1. `/intent`

### 8.2 Update Start Screen Flow

Update:

1. `app/lib/features/onboarding/presentation/start_screen.dart`
2. `app/lib/features/onboarding/widgets/google_sign_in_button.dart`

New behavior:

1. after successful sign-in, do not hard-route to AniList
2. let splash or explicit post-login logic send users to `/intent`

Recommendation:

1. keep `StartScreen` focused on auth only
2. keep intent selection as a dedicated follow-up screen

### 8.3 Update Splash Routing

Update:

1. `app/lib/features/onboarding/presentation/splash_screen.dart`

New logic:

1. resolve auth state
2. if unauthenticated -> `/`
3. if authenticated -> fetch onboarding status
4. if no `content_intent` -> `/intent`
5. if completed -> `/home/chat`
6. if `western_only` -> `/quiz`
7. if `anime_only` or `mixed` -> fetch provider connections
8. if AniList connected -> `/quiz`
9. if AniList not connected -> `/anilist-connect`

Important:

1. splash should not depend on `provider_connections_shown`
2. splash should read real provider connection state from `providerConnectionsProvider`

### 8.4 Update Router

Update:

1. `app/lib/app/router.dart`

Changes:

1. add `/intent`
2. ensure onboarding routes remain accessible only in valid auth states
3. keep splash as the main entry point
4. keep using `CustomTransitionPage` for cinematic transitions

Recommendation:

1. onboarding navigations should use `context.go()` instead of `push()` so route stacks stay clean

### 8.5 Update AniList Screen Behavior

Update:

1. `app/lib/features/onboarding/presentation/anilist_connection_screen.dart`

Changes:

1. remove `_markProviderConnectionsShown()` and its API call
2. onboarding mode should no longer allow skip for required flows
3. profile mode should still allow returning without onboarding assumptions
4. success path should go directly to `/quiz`

Recommended API-neutral split:

1. keep a single screen if the conditional behavior stays small
2. if onboarding and profile logic become noisy, split the screen into dedicated onboarding and profile variants

### 8.6 Replace Anime Intent Logic

Update or remove:

1. `app/lib/features/onboarding/providers/anime_enabled_provider.dart`

Replace with:

1. `contentIntentProvider` or equivalent onboarding status provider
2. explicit helper methods like `isAnimeIntent` and `requiresAniList`

Reason:

1. onboarding path selection should be based on intent, not inferred from provider connection alone

### 8.7 Update Models and Repository

Update:

1. `app/lib/features/onboarding/data/models/quiz_models.dart`
2. `app/lib/features/onboarding/data/quiz_repository.dart`
3. `app/lib/features/onboarding/providers/quiz_provider.dart`

Required model changes:

1. add `contentIntent` to `OnboardingStatus`
2. add intent request model for `PUT /onboarding/intent`
3. rename `MovieOption` to `ContentOption`
4. update quiz repository parsing for renamed endpoint and response field

### 8.8 Update Quiz UI

Update:

1. `app/lib/features/onboarding/presentation/taste_quiz_screen.dart`

Changes:

1. remove any reliance on a `content_type` quiz answer
2. use onboarding intent to decide whether anime content should appear
3. western-only users should never see anime content in quiz content grids
4. mixed users should see mixed content sets from canonical providers

---

## 9. UX and Design Guidance

These notes come from the onboarding design pass and should shape implementation.

### 9.1 Intent Selection UX

Screen goal:

1. one clear question
2. one clear tap
3. immediate forward motion

Recommended copy:

1. headline: `What are you looking to watch?`
2. option 1: `Movies & TV`
3. option 2: `Anime`
4. option 3: `A bit of both`

Interaction guidance:

1. use three large stacked cards
2. use one-tap selection
3. show selected state immediately
4. hold briefly while saving, then route forward
5. do not require an extra Continue button

### 9.2 AniList Required Screen Copy

Because users already selected an anime-capable path, the copy should assume that context.

Recommended direction:

1. headline: `Power up your recommendations`
2. body: `Connect AniList to sync your anime history and unlock personalized anime picks from day one.`

Do not use copy that re-asks whether they want anime.

### 9.3 Navigation Behavior

1. use fade or subtle slide-fade transitions between onboarding screens
2. avoid stacking splash on the back stack
3. use `context.go()` for forward onboarding steps
4. keep route changes deterministic so the user never flashes through irrelevant screens

---

## 10. Cleanup Scope

This plan intentionally includes cleanup, not just additive changes.

Remove from API and app:

1. `provider_connections_shown` schema, queries, endpoint, models, and callers
2. `anime_enabled` schema, queries, models, and callers
3. quiz-level `content_type` flow if it still exists
4. misleading `MovieOption` naming if the object now represents mixed content
5. misleading `/onboarding/quiz/movies/:genre` route naming

Because there is no legacy data requirement, this cleanup should happen in the same implementation pass instead of being deferred.

---

## 11. Suggested Execution Order

### Phase 1: Schema and API contract

1. add `content_intent`
2. remove `provider_connections_shown`
3. remove `anime_enabled`
4. regenerate sqlc output
5. add `PUT /onboarding/intent`
6. update `GET /onboarding/status`
7. remove `POST /onboarding/provider-connections-shown`

### Phase 2: App routing and onboarding state

1. add `IntentSelectionScreen`
2. add `/intent` route
3. update splash routing
4. stop hard-routing sign-in to AniList
5. update AniList onboarding behavior
6. replace `anime_enabled`-style client assumptions with intent-based logic

### Phase 3: Quiz and content sourcing

1. remove `content_type` from quiz data and quiz UI assumptions
2. rename content endpoint and models
3. route anime content fetches to AniList
4. keep western content on TMDB
5. verify mixed-content requests combine canonical results correctly

### Phase 4: Provider hardening and verification

1. ensure AniList onboarding paths use cached client wiring
2. confirm 429 and retry behavior is safe
3. confirm stale cache behavior is preserved in metadata flows
4. run app and API verification passes

---

## 12. Validation Plan

### 12.1 Backend Tests

Add or update tests for:

1. `GET /onboarding/status` returns `content_intent`
2. `PUT /onboarding/intent` accepts only valid values
3. `POST /onboarding/quiz/submit` does not depend on content intent answers
4. content option endpoint returns AniList-backed anime items
5. mixed content endpoint combines TMDB and AniList results correctly

### 12.2 App Tests

Add or update tests for:

1. splash routing for unauthenticated users
2. splash routing for authenticated users with no intent
3. splash routing for `western_only`
4. splash routing for `anime_only` without AniList
5. splash routing for `anime_only` with AniList
6. splash routing for `mixed` without AniList
7. splash routing for `mixed` with AniList
8. AniList screen has no skip action in required onboarding flows
9. western-only quiz never renders anime content options

### 12.3 Manual Acceptance Paths

Verify these end-to-end flows:

1. new user -> sign in -> choose `western_only` -> quiz -> home
2. new user -> sign in -> choose `anime_only` -> AniList -> quiz -> home
3. new user -> sign in -> choose `mixed` -> AniList -> quiz -> home
4. authenticated incomplete user with intent set but AniList missing -> correct gated route
5. profile-driven AniList connect still works independently of onboarding

---

## 13. Risks

### 13.1 Contract Drift

If app and API land in separate passes, the splash flow can break quickly because it depends on both onboarding status and provider connection state.

Mitigation:

1. land schema and status contract first
2. then land app routing immediately after

### 13.2 Dual-Purpose AniList Screen Complexity

`AniListConnectionScreen` currently serves onboarding and profile use cases.

Mitigation:

1. keep one screen only if conditional behavior stays small
2. otherwise split onboarding and profile entry points

### 13.3 Naming Drift

If endpoint and model names remain movie-specific while the payload becomes cross-content, the code will stay confusing.

Mitigation:

1. rename endpoint and option model in the same pass

### 13.4 Provider Misrouting

If onboarding still sources anime from TMDB anywhere in the stack, the product and architecture decisions are not actually implemented.

Mitigation:

1. audit onboarding content fetches after the change
2. verify AniList-backed anime responses in tests

---

## 14. Out of Scope

These items are not required to complete this onboarding implementation:

1. major redesign of the post-onboarding home experience
2. broad entity-resolution overhaul beyond what onboarding content fetches need
3. Trakt onboarding requirements
4. client-side provider fetching
5. backward-compatibility work for old onboarding data

---

## 15. Implementation Checklist

### API

1. update onboarding migration
2. update `users.sql`
3. regenerate sqlc artifacts
4. add `ContentIntent` types
5. add `PUT /onboarding/intent`
6. update `GET /onboarding/status`
7. remove provider-connections-shown endpoint
8. remove `anime_enabled`
9. remove `provider_connections_shown`
10. remove quiz `content_type`
11. rename content options endpoint and models
12. switch anime onboarding options to AniList

### App

1. add `IntentSelectionScreen`
2. add `/intent` route
3. update start-screen handoff
4. update splash route logic
5. update onboarding models
6. add intent repository call
7. remove provider-connections-shown API call
8. update AniList screen required-flow behavior
9. replace `anime_enabled` onboarding logic with intent-based logic
10. update quiz content rendering

### Verification

1. run backend tests
2. run Flutter tests
3. manually verify all three onboarding paths
4. verify no removed fields or endpoints are still referenced

---

## 16. Definition of Done

This work is complete when all of the following are true:

1. `users.content_intent` exists and is the only onboarding intent source of truth.
2. `provider_connections_shown` and `anime_enabled` are fully removed.
3. Western-only users never touch AniList during onboarding.
4. Anime-only and mixed users cannot reach the quiz without AniList.
5. Quiz no longer asks users to choose content type.
6. Anime onboarding content is sourced from AniList, not TMDB.
7. The app routes cleanly through splash, intent, provider connect, quiz, and home.
8. Tests and manual verification confirm all three onboarding paths.
