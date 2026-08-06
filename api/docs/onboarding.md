# Onboarding — the taste quiz that seeds profile state and memory facts

> The `onboarding` module implements the first-run taste questionnaire ("Milo, your personal entertainment guide", quiz_data.go:10): it serves the static quiz questions plus live poster/content grids from TMDB and AniList, gates quiz completion on the user's chosen content intent (and, for anime-enabled intents, on an AniList connection), and on submit persists the answers into `taste_quiz_responses`, writes derived preference facts into the memory module, and stamps `onboarding_completed_at` on the `users` row. It is the front door through which every new user gets a `content_intent`, a nickname, and an initial memory profile.
> Status note: actively used — seven routes registered under `/api/v1/onboarding` (cmd/api.go:171-184), wired at cmd/main.go:333-334. `GetOnboardingStatus`/`SubmitQuiz`/`SetNickname`/`SetIntent`/quiz routes are behind `RequireAuth`; the poster feed is public.

## 1. Overview

Onboarding is the API's "taste capture" flow. When a user first opens the app they are asked to (a) pick a content intent — `western_only`, `anime_only`, or `mixed` — via `PUT /onboarding/intent`, (b) optionally set a nickname via `PUT /onboarding/nickname`, and (c) answer the quiz via `POST /onboarding/quiz/submit`. The quiz is five hard-coded questions (quiz_data.go:4-75): a single-choice mood question (`welcome`), a multi-select genre question (`genres`, 2-5 picks), a poster grid question (`content_grid`) whose options are fetched live from TMDB/AniList per genre, a multi-select themes question (`themes`, 1-4 picks), and a single-choice pacing question (`pacing`).

The module has two distinct halves. The **read half** serves quiz content: the static questions (`GET /onboarding/quiz/questions`), genre-filtered title grids (`GET /onboarding/quiz/content/{genre}`), and an intent-aware poster feed (`GET /onboarding/posters`) that powers the onboarding UI's browsing screens. The **write half** (`POST /onboarding/quiz/submit`) is a completion gate followed by three persistence steps: nickname → `users.nickname`, raw answers → `taste_quiz_responses`, derived preferences → `memory_facts` via the memory module — then `users.onboarding_completed_at` is stamped, marking the user onboarded. The gate (service.go:127-155) refuses to complete onboarding without a `content_intent` set, and refuses `anime_only`/`mixed` users who have not connected AniList (provider token lookup), which is why `PUT /onboarding/intent` must happen before `POST /onboarding/quiz/submit` for anime-enabled users.

The module sits between three external systems — TMDB (western movie/series options and posters), AniList (anime options and posters, plus the token gate), and the memory module (fact recording) — and one DB schema area: the `users` columns `nickname`, `content_intent`, `onboarding_completed_at`, the `taste_quiz_responses` table, and (indirectly) `memory_facts`/`provider_tokens`. The profile module reads back the same `users` columns to expose them in `GET /profile` (profile/service.go:127-145). Notably, the module never converts grid picks into memory facts: `content_grid` answers are stored raw but explicitly skipped when writing memory facts (service.go:177-178).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| internal/onboarding/handler.go | 276 | HTTP layer: auth checks, query/body parsing, error → status-code mapping, `utils.Response` JSON envelope. Seven handlers, one per route. |
| internal/onboarding/service.go | 650 | Business logic: completion gate, quiz persistence, preference→memory conversion, provider fan-out (TMDB/AniList) with concurrency limiting, poster feed assembly |
| internal/onboarding/types.go | 118 | Content-intent constants, sentinel errors, question/option types, request/response DTOs |
| internal/onboarding/quiz_data.go | 75 | `GetStaticQuizQuestions`: the five hard-coded quiz questions (ids `welcome`, `genres`, `content_grid`, `themes`, `pacing`) |
| internal/onboarding/service_test.go | 411 | Unit tests: poster-feed dedupe/cap/mixing, anime-only source selection, provider concurrency bound (=2) for both fan-outs |

There is no `handler_test.go` — handler behavior is only exercised indirectly through the service tests (and the service tests construct `Service` structs directly with stub clients, service_test.go:252-310).

## 3. Key flows

### 3.1 Quiz content reads — questions, content grids, poster feed

```
GET /api/v1/onboarding/quiz/questions      (auth)
  → Handler.GetQuestions (handler.go:27) → Service.GetQuestions (service.go:49) → GetStaticQuizQuestions (quiz_data.go:4)
  → 200 {questions: [5 QuizQuestion]}

GET /api/v1/onboarding/quiz/content/{genre}?content_intent=...   (auth)
  → Handler.GetContentOptions (handler.go:192): genre from URL param (handler.go:193),
    content_intent required + validated (handler.go:202-209),
    contentTypes derived from intent (handler.go:212-216)
  → Service.GetMixedContentOptions (service.go:344): genreMap[genre] → TMDB genre id (service.go:345),
    one goroutine per content type, semaphore-capped at 2 concurrent provider calls (service.go:351),
    movies/series via GetContentOptions/GetTVShowOptions (TMDB), anime via GetAnimeOptions (AniList trending, page 1 size 20, service.go:294)
  → 200 {items: [ContentOption]} shuffled (service.go:411-414); 500 if every source failed (service.go:403-405)

GET /api/v1/onboarding/posters?intent=&limit=    (public, no auth — cmd/api.go:171-172)
  → Handler.GetPosterFeed (handler.go:35): intent defaults to mixed (handler.go:37-39), limit default 24 cap 60 (handler.go:45-56)
  → Service.GetPosterFeed (service.go:421): up to 5 parallel sources, 2 concurrent (service.go:434-447):
      movies (TMDB popular-by-genre for 28/18/878, service.go:513), series (same genres, service.go:537),
      anime-trending/popular/seasonal (AniList, perPage=limit, seasonal via currentAnimeSeason, service.go:462-483)
  → interleavePosterItems round-robin, dedupe key provider:ID, cap at limit (service.go:589-617)
  → 200 {items}; partial results on provider failure with a warn log (service.go:507-508),
    first error only if zero items (service.go:504-505)
```

Error paths: bad `intent` → 400 (handler.go:40-43); bad/absent `limit` → 400 (handler.go:47-50); missing genre or bad `content_intent` on content options → 400 (handler.go:194-199, 203-208); provider failures → 500 for content options (handler.go:219-224) but tolerated (partial) for the poster feed.

### 3.2 Quiz submission — gate → persistence → memory facts → completion

```
POST /api/v1/onboarding/quiz/submit  (auth)
  → Handler.SubmitQuiz (handler.go:99): auth (handler.go:100-107), decode JSON → SubmitQuizRequest (handler.go:109-116)
  → Service.SubmitQuiz (service.go:75):
    1. validateCompletionGate (service.go:76, 127-155)
       - users.content_intent must be set, else ErrContentIntentRequired (service.go:132-133)
       - western_only → pass with no provider check (service.go:137-139)
       - anime_only / mixed → GetProviderToken(user_id, "anilist") must return a row,
         pgx.ErrNoRows → ErrAniListRequired (service.go:144-150)
    2. nickname: if req.Nickname != "" → UpdateUserNickname (service.go:81-88)
    3. answers: for each QuizAnswer, JSON-marshal Values → UpsertTasteQuizResponse
       (ON CONFLICT (user_id, question_id) DO UPDATE — taste_quiz.sql:1-6) (service.go:91-104)
    4. savePreferencesFromAnswers (service.go:107, 157-201): one RecordExplicitMemory call
       per selected value, with:
         genres/themes/pacing → CategoryEntertainmentTaste, typed key = question's pref type
         ("genre"/"theme"/"pacing") (service.go:165-173)
         welcome → CategoryGlobalTaste, typed key "mood" (service.go:174-176)
         content_grid → skipped (service.go:177-178)
         FactInput: SensitivityNormal, SourceTypeExplicit, SourceIDs ["onboarding:<question_id>"],
         Confidence 0.8, Importance 0.7, EvidenceQuote "onboarding answer: <value>" (service.go:185-194)
    5. CompleteOnboarding stamps users.onboarding_completed_at = NOW (server time) (service.go:111-118)
  → 200 {success, message "Welcome to Milo! ...", completed_at} (service.go:120-124)
```

Error paths and status mapping (handler.go:120-137): `ErrContentIntentRequired` → 400 "Choose a content intent before completing onboarding" (handler.go:121-125); `ErrAniListRequired` → 409 "AniList connection required before completing anime-enabled onboarding" (handler.go:126-130); anything else → 500 "Failed to save quiz responses" (handler.go:131-136). Invalid JSON → 400 (handler.go:110-114). Note the steps are **not** wrapped in a DB transaction — a failure in step 3/4/5 leaves earlier steps committed.

### 3.3 Status, nickname, intent — small state mutations

```
GET /api/v1/onboarding/status  (auth)
  → Handler.GetStatus (handler.go:72) → Service.GetOnboardingStatus (service.go:53)
  → GetUserByID (service.go:54) → OnboardingStatusResponse{Completed, CompletedAt, Nickname, ContentIntent}
    from users.onboarding_completed_at / nickname / content_intent nullability (service.go:59-68)
  → 200; 401 if unauthenticated (handler.go:73-80); 500 on DB error (handler.go:83-88)

PUT /api/v1/onboarding/nickname  (auth)
  → Handler.SetNickname (handler.go:148): empty nickname → 400 "Nickname cannot be empty" (handler.go:167-172)
  → Service.SetNickname → UpdateUserNickname (service.go:203-207) → 200 {message: "Nickname updated"} (handler.go:184-187)

PUT /api/v1/onboarding/intent  (auth)
  → Handler.SetIntent (handler.go:235): invalid intent → 400 (handler.go:250-253)
  → Service.SetContentIntent → UpdateUserContentIntent (service.go:210-216) → 200 {content_intent} (handler.go:263-266)
```

There is no dedicated `GET /onboarding` route and no route that lists `taste_quiz_responses` back — the raw answers are write-only from the API's perspective (the sqlc query `GetTasteQuizResponses` exists in the generated querier (querier.go:73) but no Go code calls it; the same applies to `DeleteTasteQuizResponses`).

### 3.4 Re-onboarding

`POST /quiz/submit` has no "already onboarded" guard: it can be run again (or after completion) and will simply re-run the gate, upsert the same `(user_id, question_id)` rows (taste_quiz.sql:4-6), re-record memory facts (dedupe/merge behavior lives in the memory module, see memory.md — written in wave 5), and re-stamp `onboarding_completed_at` (service.go:115). Re-picking an intent via `PUT /intent` is always allowed and takes effect on the next submit's gate.

## 4. Key types

| Type | Definition | Meaning / where used |
|------|-----------|----------------------|
| `ContentIntent` | `string` (types.go:8) | One of `western_only`, `anime_only`, `mixed` (types.go:10-14). Stored in `users.content_intent`; validated by `isValidContentIntent` (handler.go:269-274); branches provider fan-out and the completion gate. |
| `QuestionType` | `string` (types.go:22) | `single_choice`, `movie_grid`, `multi_chip` (types.go:24-28). Only used by the client to render; the server does not validate answer cardinality against it. |
| `QuizQuestion` | struct (types.go:31-40) | A static question: ID, Type, Prompt, MiloMessage, Options, Genre (movie_grid only), MinSelect/MaxSelect (multi_chip). Instances: quiz_data.go:6-73. Consumed: serialized by `GetQuestions` (handler.go:27-33). |
| `Option` | struct (types.go:42-47) | A selectable chip: Value, Label, Icon, Description. |
| `ContentOption` | struct (types.go:50-57) | A grid entry from a provider: ID (`tmdb:movie:<id>`, `tmdb:tv:<id>`, `anilist:<id>`), Provider, ContentType, Title, PosterURL, Year. Produced by `GetContentOptions`/`GetTVShowOptions`/`GetAnimeOptions` (service.go:250-257, 279-286, 306-314). |
| `PosterItem` | struct (types.go:73-79) | Poster feed entry: ID, Provider, ContentType, Title, PosterURL (no Year). Produced by `getMoviePosterFeed`/`getSeriesPosterFeed`/`animePosterItems` (service.go:525-531, 549-555, 571-577). |
| `QuizAnswer` | struct (types.go:85-88) | `{question_id, values []string}` — values are arbitrary strings (chosen option values, or grid title IDs), JSON-marshaled into `taste_quiz_responses.answer_value` (service.go:92, 97-101). |
| `SubmitQuizRequest` | struct (types.go:90-93) | `{nickname, answers}`. Nickname optional (skipped when empty, service.go:81). |
| `SubmitQuizResponse` | struct (types.go:95-99) | `{success, message, completed_at}`. |
| `OnboardingStatusResponse` | struct (types.go:101-106) | `{completed, completed_at?, nickname?, content_intent?}` — pointer fields omitted when unset. Built in `GetOnboardingStatus` (service.go:59-68). |
| `MemoryRecorder` | interface (service.go:24-26) | `RecordExplicitMemory(ctx, userID, memory.FactInput) (memory.Fact, error)`. Implemented by `*memory.Service` (memory/service.go:110), which is passed at wiring (cmd/main.go:333). Optional via variadic `NewService` (service.go:36-47). |
| `Service` | struct (service.go:28-34) | `db *postgres.Queries`, `tmdb tmdb.TMDBClient`, `anilist anilist.AniListClient`, `logger`, `memory MemoryRecorder` (may be nil). |
| `Handler` | struct (handler.go:14-17) | `service *Service`, `logger *logging.Logger`. |
| `ErrContentIntentRequired` | sentinel (types.go:17) | No `content_intent` set (or unrecognized) at submit. → 400 in handler (handler.go:121-125). |
| `ErrAniListRequired` | sentinel (types.go:18) | `anime_only`/`mixed` user without an AniList provider token. → 409 in handler (handler.go:126-130). |

## 5. Function reference

### handler.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewHandler` | `NewHandler(service *Service, logger *logging.Logger) *Handler` | Constructs the handler. | — | — | cmd/main.go:334 |
| `GetQuestions` | `(h *Handler) GetQuestions(w http.ResponseWriter, r *http.Request)` | Returns the five static quiz questions; no error path. Auth via the enclosing group (cmd/api.go:174). | — / 200 `GetQuestionsResponse` | never | Route: cmd/api.go:181 |
| `GetPosterFeed` | `(h *Handler) GetPosterFeed(w http.ResponseWriter, r *http.Request)` | Reads `intent` (default `mixed`, handler.go:37-39) and `limit` (default 24, cap 60, handler.go:45-56), calls service, returns `GetPosterFeedResponse`. | — / 200 | 400 bad intent (handler.go:40-43) or non-positive/non-numeric limit (handler.go:47-50); 500 provider failure (handler.go:59-63) | Route: cmd/api.go:172 (public) |
| `GetStatus` | `(h *Handler) GetStatus(w http.ResponseWriter, r *http.Request)` | Auth check, returns `OnboardingStatusResponse`. | — / 200 | 401 (handler.go:73-80); 500 DB error (handler.go:83-88) | Route: cmd/api.go:175 |
| `SubmitQuiz` | `(h *Handler) SubmitQuiz(w http.ResponseWriter, r *http.Request)` | Auth check, decodes `SubmitQuizRequest`, maps service errors to 400/409/500. | — / 200 `SubmitQuizResponse` | 401 (handler.go:100-107); 400 invalid body (handler.go:110-114); 400 `ErrContentIntentRequired` (handler.go:121-125); 409 `ErrAniListRequired` (handler.go:126-130); 500 default (handler.go:131-136) | Route: cmd/api.go:183 |
| `SetNickname` | `(h *Handler) SetNickname(w http.ResponseWriter, r *http.Request)` | Auth check, decodes `SetNicknameRequest`, rejects empty nickname, delegates. | — / 200 `{message: "Nickname updated"}` | 401 (handler.go:149-156); 400 invalid body (handler.go:158-165) or empty nickname (handler.go:167-172); 500 (handler.go:175-181) | Route: cmd/api.go:176 |
| `GetContentOptions` | `(h *Handler) GetContentOptions(w http.ResponseWriter, r *http.Request)` | Genre from URL param; `content_intent` required and validated; picks content types by intent (movies+series / anime / movies+series+anime, handler.go:212-216); calls `GetMixedContentOptions`. | — / 200 `GetContentOptionsResponse` | 400 missing genre (handler.go:194-199) or invalid/absent intent (handler.go:203-208); 500 all sources failed (handler.go:219-224) | Route: cmd/api.go:182 |
| `SetIntent` | `(h *Handler) SetIntent(w http.ResponseWriter, r *http.Request)` | Auth check, decodes `SetIntentRequest`, validates intent, delegates to `SetContentIntent`. | — / 200 `SetIntentResponse` | 401 (handler.go:236-243); 400 invalid body (handler.go:245-249) or invalid intent (handler.go:250-253); 500 (handler.go:254-261) | Route: cmd/api.go:177 |
| `isValidContentIntent` | `isValidContentIntent(intent ContentIntent) bool` | True iff intent is one of the three constants (handler.go:269-274). | intent / bool | — | handler.go:40, 203, 250 |

### service.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewService` | `NewService(db *postgres.Queries, tmdbClient tmdb.TMDBClient, anilistClient anilist.AniListClient, logger *logging.Logger, memoryRecorder ...MemoryRecorder) *Service` | Constructs service; memory recorder optional — if omitted, `s.memory` stays nil and fact writing is skipped silently (service.go:36-47, 158-160). | — / *Service | — | cmd/main.go:333 |
| `GetQuestions` | `(s *Service) GetQuestions() []QuizQuestion` | Returns `GetStaticQuizQuestions()` (service.go:49-51). | — / []QuizQuestion | never | handler.go:28 |
| `GetOnboardingStatus` | `(s *Service) GetOnboardingStatus(ctx context.Context, userID uuid.UUID) (*OnboardingStatusResponse, error)` | Loads user via `GetUserByID` and maps nullability of `onboarding_completed_at`/`nickname`/`content_intent` into the response (service.go:53-71). | ctx, userID / response | DB error from `GetUserByID` | handler.go:82 |
| `SubmitQuiz` | `(s *Service) SubmitQuiz(ctx context.Context, userID uuid.UUID, req *SubmitQuizRequest) (*SubmitQuizResponse, error)` | Gate → nickname → answer upserts → memory facts → completion stamp (service.go:75-125). Full flow in §3.2. | ctx, userID, req / response | `ErrContentIntentRequired`, `ErrAniListRequired` (from gate); DB/JSON/memory errors propagated | handler.go:118 |
| `validateCompletionGate` | `(s *Service) validateCompletionGate(ctx context.Context, userID uuid.UUID) error` | Enforces intent + AniList-token rules (service.go:127-155). See §3.2 step 1. | ctx, userID / error | `ErrContentIntentRequired` (service.go:133, 141); `ErrAniListRequired` on `pgx.ErrNoRows` (service.go:149-150); other DB errors | service.go:76 |
| `savePreferencesFromAnswers` | `(s *Service) savePreferencesFromAnswers(ctx context.Context, userID uuid.UUID, answers []QuizAnswer) error` | Maps question IDs to pref type + memory category and records one explicit fact per value (service.go:157-201). No-op when `s.memory == nil` (service.go:158-160); skips unknown IDs incl. `content_grid` (service.go:177-178). | ctx, userID, answers / error | error from `RecordExplicitMemory` | service.go:107 |
| `SetNickname` | `(s *Service) SetNickname(ctx context.Context, userID uuid.UUID, nickname string) error` | `UpdateUserNickname` on the users row (service.go:203-207). | ctx, userID, nickname / error | DB error | handler.go:175 |
| `SetContentIntent` | `(s *Service) SetContentIntent(ctx context.Context, userID uuid.UUID, intent ContentIntent) error` | `UpdateUserContentIntent` (service.go:210-216). | ctx, userID, intent / error | DB error | handler.go:254 |
| `uuidToPgtype` | `uuidToPgtype(id uuid.UUID) pgtype.UUID` | Converts uuid to `pgtype.UUID{Valid: true}` (service.go:219-221). | id / pgtype.UUID | — | throughout service.go |
| `pgText` | `pgText(s string) pgtype.Text` | `""` → invalid pgtype.Text, else valid (service.go:223-227). | s / pgtype.Text | — | service.go:84, 206, 213 |
| `pgTimestamptz` | `pgTimestamptz(t time.Time) pgtype.Timestamptz` | Wraps time as valid timestamptz (service.go:230-232). | t / pgtype.Timestamptz | — | service.go:115 |
| `GetContentOptions` | `(s *Service) GetContentOptions(ctx context.Context, genreID int) ([]ContentOption, error)` | TMDB popular movies for a genre; parses release-year prefix (service.go:235-260); IDs `tmdb:movie:<id>` (service.go:251). | ctx, genreID / options | TMDB error | service.go:367 |
| `GetTVShowOptions` | `(s *Service) GetTVShowOptions(ctx context.Context, genreID int) ([]ContentOption, error)` | TMDB popular TV for a genre (service.go:264-290); IDs `tmdb:tv:<id>` (service.go:280). | ctx, genreID / options | TMDB error | service.go:371 |
| `GetAnimeOptions` | `(s *Service) GetAnimeOptions(ctx context.Context) ([]ContentOption, error)` | AniList trending anime, hard-coded page 1 / 20 items (service.go:293-317); IDs `anilist:<id>` (service.go:307). | ctx / options | AniList error | service.go:375, 393 |
| `animeTitle` | `animeTitle(media anilist.Media) string` | Title fallback chain: English → Romaji → Native (service.go:319-327). | media / string | — | service.go:310, 575 |
| `genreMap` | `var genreMap = map[string]int` | 8 genre slugs → TMDB genre IDs (service.go:330-339): action 28, comedy 35, drama 18, horror 27, romance 10749, sci-fi 878, thriller 53, fantasy 14. | — | — | service.go:345 |
| `GetMixedContentOptions` | `(s *Service) GetMixedContentOptions(ctx context.Context, genre string, intent ContentIntent, contentTypes []string) ([]ContentOption, error)` | Parallel per-type fetch with 2-way semaphore (service.go:344-417); genreID 0 (unmapped genre) skips TMDB types (service.go:365-372); `anime` type only runs for anime-enabled intents (service.go:373-376); anime_only retry fallback when empty (service.go:392-401); error only if zero options (service.go:403-405), else partial + warn (service.go:407-409); result shuffled (service.go:411-414). | ctx, genre, intent, contentTypes / options | first provider error when nothing was fetched | handler.go:218 |
| `GetPosterFeed` | `(s *Service) GetPosterFeed(ctx context.Context, intent ContentIntent, limit int) ([]PosterItem, error)` | Fans out to up to 5 named sources under the 2-way semaphore (service.go:421-511). Sources depend on intent (service.go:449-485); deterministic source order via `posterSourceOrder` (service.go:491-501); interleaved + deduped + capped (service.go:503). Partial failure tolerated (service.go:507-508); first error returned only if zero items (service.go:504-505). | ctx, intent, limit / items | provider error when every source failed | handler.go:58 |
| `getMoviePosterFeed` | `(s *Service) getMoviePosterFeed(ctx context.Context) ([]PosterItem, error)` | TMDB popular movies for each of `onboardingPosterGenres` (28/18/878), skipping items without a poster (service.go:513-535). | ctx / items | TMDB error (aborts the whole source) | service.go:452 |
| `getSeriesPosterFeed` | `(s *Service) getSeriesPosterFeed(ctx context.Context) ([]PosterItem, error)` | Same for TV shows (service.go:537-559). | ctx / items | TMDB error | service.go:455 |
| `animePosterItems` | `animePosterItems(page *anilist.Page) []PosterItem` | Converts an AniList page to poster items, nil-safe, skipping entries without a poster (service.go:561-580). | page / items | never | service.go:467, 474, 482 |
| `preferredAnimePosterURL` | `preferredAnimePosterURL(media anilist.Media) string` | CoverImage.ExtraLarge preferred, falls back to Large (service.go:582-587). | media / string | — | service.go:311, 567 |
| `interleavePosterItems` | `interleavePosterItems(sources [][]PosterItem, limit int) []PosterItem` | Round-robin merge across sources; dedupes on `Provider + ":" + ID`; stops at limit (service.go:589-617). | sources, limit / items | never | service.go:503 |
| `posterSourceOrder` | `posterSourceOrder(intent ContentIntent) []string` | Source precedence: western → movies,series; anime → anime-trending,anime-popular,anime-seasonal; mixed → all five (service.go:619-628). | intent / []string | — | service.go:491 |
| `joinErrors` | `joinErrors(errs []error) string` | `"; "`-joins error strings for the warn log (service.go:630-636). | errs / string | — | service.go:508 |
| `currentAnimeSeason` | `currentAnimeSeason(now time.Time) (int, string)` | UTC month → season: Jan-Mar Winter, Apr-Jun Spring, Jul-Sep Summer, else Fall (service.go:638-650). | now / year, season | — | service.go:477 |

### quiz_data.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `GetStaticQuizQuestions` | `GetStaticQuizQuestions() []QuizQuestion` | Returns the five hard-coded questions: `welcome` (single_choice, 4 moods, quiz_data.go:7-16), `genres` (multi_chip, 10 genres, min 2 max 5, quiz_data.go:19-36), `content_grid` (movie_grid, genre "action", no options — fetched live, quiz_data.go:39-43), `themes` (multi_chip, 8 themes, min 1 max 4, quiz_data.go:46-61), `pacing` (single_choice, 3 options, quiz_data.go:64-72). | — / []QuizQuestion | never | service.go:50 |

### types.go

No functions — only the types/constants/sentinels listed in §4 (ContentIntent constants types.go:10-14, sentinel errors types.go:16-19, QuestionType constants types.go:24-28, request/response DTOs types.go:60-118).

## 6. Dependencies

**Internal packages**
- `internal/auth` — `auth.GetUserID(r.Context())` for user identity on protected handlers (handler.go:73, 100, 149, 236).
- `internal/logging` — `logging.Logger` for error/warn logging (handler.go:12, service.go:28).
- `internal/utils` — `utils.WriteJSON`, `utils.Response` envelope, `utils.DecodeJSON` (handler.go passim).
- `internal/memory` — `MemoryRecorder` interface + `memory.FactInput`, `memory.Category*`, `memory.SensitivityNormal`, `memory.SourceTypeExplicit` (service.go:24-26, 157-201). Full module documented in memory.md (written in wave 5).
- `internal/anilist` — `anilist.AniListClient` interface (anilist/interface.go:6-25): `GetTrendingAnime` (service.go:294, 463), `GetPopularAnime` (service.go:470), `GetSeasonalAnime` (service.go:478); `anilist.Media`/`Page` models, `anilist.Season*` constants (service.go:642-648). See [anilist.md](./anilist.md).
- `internal/tmdb` — `tmdb.TMDBClient` interface (tmdb/interface.go:7-22): `GetPopularMoviesByGenre` (service.go:516), `GetPopularTVShowsByGenre` (service.go:540); `tmdb.GetPosterURL` package function (tmdb/client.go:532). See [tmdb.md](./tmdb.md).
- `internal/adapters/postgres` — sqlc-generated `postgres.Queries` handle (service.go:24): `GetUserByID`, `UpdateUserNickname`, `UpdateUserContentIntent`, `CompleteOnboarding` (users.sql:1, 44, 19, 50), `UpsertTasteQuizResponse` (taste_quiz.sql:1-6), `GetProviderToken` (provider_tokens.sql:18). Generated code — do not edit (see [schema.md](./schema.md)).

**External libraries**
- `github.com/go-chi/chi/v5` — `chi.URLParam` for `{genre}` (handler.go:193).
- `github.com/jackc/pgx/v5` — `pgx.ErrNoRows` detection in the gate (service.go:149); `pgtype` conversions (service.go:219-232).
- `github.com/google/uuid` — `uuid.UUID` user IDs (service.go:19-30).
- stdlib: `encoding/json` (answer serialization, service.go:91), `math/rand` (shuffle, service.go:411), `sync` (fan-out, service.go:347-352), `time`, `strconv`, `strings`.

**DB tables / queries**
- `users` (columns `nickname`, `content_intent`, `onboarding_completed_at`) — written by submit/nickname/intent; read by status (users.sql:1, 44, 19, 50).
- `taste_quiz_responses` — upserted per answer (taste_quiz.sql:1-6). Read queries (`GetTasteQuizResponses`, `GetTasteQuizResponse`, `DeleteTasteQuizResponses`) are generated but unused by any Go code (querier.go:41, 72-73).
- `provider_tokens` — `GetProviderToken` gate for `anilist` (provider_tokens.sql:18, service.go:144-147). See [auth.md](./auth.md).
- `memory_facts` — via the memory module's `RecordExplicitMemory` (memory/service.go:110); no direct SQL here.

**External APIs**
- TMDB — popular movies/TV by genre (service.go:515, 539).
- AniList — trending/popular/seasonal anime (service.go:294, 463, 470, 478). Both wrapped in cached clients at wiring (cmd/main.go:333 passes `cachedTMDBClient`/`cachedAniListClient`; see [providers.md](./providers.md)).

**Redis / other:** none directly (caching lives inside the cached TMDB/AniList clients).

## 7. Gotchas & design decisions

- **Grid answers are discarded.** `content_grid` answers are stored raw in `taste_quiz_responses` but never converted to memory facts — `default: continue // Skip movie_grid for now` (service.go:177-178). The comment suggests deliberate deferral; if title-level taste is wanted later, that's the hook. (Also note the comment says `movie_grid` while the question ID is `content_grid`.)
- **`QuizQuestion.Genre` ("action", quiz_data.go:43) is advisory only.** The `content_grid` question advertises a genre, but the client must call `GET /quiz/content/{genre}` with a genre in the URL, and the genre must be one of the 8 `genreMap` slugs (service.go:330-339) — the `anime` and `documentary` genre chips from the `genres` question (quiz_data.go:34-35) are not in `genreMap`. An unmapped genre yields `genreID == 0`, so the response contains only anime options (for anime-enabled intents) or nothing.
- **Completion is a gate, not a state machine.** There is no server-side "already completed" rejection: `SubmitQuiz` can be called repeatedly, and each call re-upserts answers, re-records facts, and re-stamps `onboarding_completed_at` (service.go:91-118). "Re-onboarding" is thus just another submit.
- **No server-side answer validation.** Min/max select counts (quiz_data.go:23-24, 50-51) are client hints only; the server accepts any `values` array for any `question_id` string (service.go:91-104) and records a fact per value regardless of question type.
- **Submit is not transactional.** Nickname update, answer upserts, memory facts, and completion are four independent DB calls (service.go:80-112). A failure mid-way leaves partial state (e.g., answers saved but `onboarding_completed_at` not stamped); a client retry converges via upserts.
- **AniList is a hard gate for anime intents, but only at submit time.** `PUT /intent` to `anime_only`/`mixed` succeeds without an AniList connection (service.go:210-216); the token requirement only fires in `validateCompletionGate` (service.go:144-150) — the `provider_tokens` store behind that gate is documented in [providers.md](./providers.md).
- **Provider fan-out is capped at 2 concurrent calls** by `onboardingProviderConcurrencyLimit` (service.go:341) via a buffered-channel semaphore in both `GetMixedContentOptions` (service.go:351) and `GetPosterFeed` (service.go:434, 436-447) — a deliberate guard against hitting both external APIs with 5 parallel bursts. The tests assert this bound (service_test.go:358-360, 397-399).
- **Partial failure tolerance differs between the two fan-outs.** The poster feed returns whatever sources succeeded and logs a warn (service.go:507-508); content options return an error only if *no* source produced options (service.go:403-405) and otherwise serve a partial, shuffled set (service.go:407-414). Handlers surface both as 500 (handler.go:59-63, 219-224).
- **The anime_only fallback re-fetches trending** when the parallel pass returned nothing (service.go:392-401) — a second chance for a single-source intent whose goroutine hit a transient error.
- **Poster dedupe key is `provider:ID`** (service.go:602-606), so the same anime appearing in trending, popular, and seasonal is emitted once; the round-robin interleave (service.go:589-617) then guarantees mix diversity up to `limit`.
- **The poster feed is the only public onboarding route** — `GET /onboarding/posters` is registered before the `RequireAuth` group (cmd/api.go:171-174), unlike everything else. It's also the only route where `intent` is optional (defaults to `mixed`, handler.go:37-39).
- **`GetOnboardingStatus` query is dead.** The sqlc query `GetOnboardingStatus` (users.sql:56-59) exists in the generated querier (querier.go:65) but the service implements status via `GetUserByID` (service.go:54) instead.
- **Memory recorder is optional by design.** `NewService` takes it variadically (service.go:36-47); with `s.memory == nil` the entire preference-conversion step silently no-ops (service.go:158-160). In production it's always wired (cmd/main.go:333).
- **Poster-less titles are filtered out** of the feed (service.go:522-524, 546-548, 568-570) but not out of content options (grid items carry whatever `tmdb.GetPosterURL` returns, possibly empty).
- **Seasons are computed in UTC** (`now.UTC()`, service.go:639-640), so the seasonal anime source can be a month "off" from local perception — cosmetic only.
- **Per-source sizes differ**: TMDB sources return up to 20 titles per genre × 3 genres (service.go:514, 538), while each anime source requests exactly `limit` items (service.go:463, 470, 478) and `GetAnimeOptions` hard-codes 20 (service.go:294).

## 8. Tests

Single test file: `internal/onboarding/service_test.go` (411 lines). No handler tests exist — handler behavior (auth, status codes, error mapping) is untested.

| Test | What it covers |
|------|----------------|
| `TestGetPosterFeedMixedDedupesAndCapsLimit` (service_test.go:252-310) | Mixed intent returns exactly `limit` items, no duplicate IDs, includes movie+series+anime, and prefers `ExtraLarge` cover art (service_test.go:305-309). Uses stub TMDB/AniList clients (service_test.go:16-67). |
| `TestGetPosterFeedAnimeOnlyUsesAnimeSources` (service_test.go:312-333) | `anime_only` excludes TMDB sources even when a TMDB client is present; empty sources contribute nothing. |
| `TestGetMixedContentOptionsBoundsProviderConcurrency` (service_test.go:335-372) | Asserts max concurrent provider calls == 2 for a 3-type mixed fetch, using a tracker client with release channels (service_test.go:69-105). |
| `TestGetPosterFeedBoundsProviderConcurrency` (service_test.go:374-411) | Same concurrency-bound assertion for the poster feed's five sources. |

The concurrency tests use a `providerConcurrencyTracker` that blocks provider calls on a channel and records the observed max in-flight count, plus `runtime.Gosched` to widen the race window (service_test.go:69-105).

Run with: `cd api && go test ./internal/onboarding/`. The stubs implement the full `tmdb.TMDBClient` and `anilist.AniListClient` interfaces, so new interface methods will break the test stubs (compile-time signal to add stubs).

## Related docs

- [profile.md](./profile.md) — reads back `nickname`, `content_intent`, `onboarding_completed_at` in `GET /profile` (profile/service.go:127-145)
- [auth.md](./auth.md) — `RequireAuth` middleware gating onboarding routes (auth.md:94)
- [anilist.md](./anilist.md), [tmdb.md](./tmdb.md), [providers.md](./providers.md) — the provider clients behind the grids/posters
- [schema.md](./schema.md) — `taste_quiz_responses` (schema.md:284), `users` columns, `memory_facts`
- [cmd.md](./cmd.md) — route registration (cmd/api.go:171-184) and wiring (cmd/main.go:333-334)
- memory.md — the memory module (written in wave 5)
