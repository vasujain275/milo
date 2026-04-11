# Milo - AI Service Architecture

**Version:** 0.2
**Status:** Proposed v0.1 implementation plan
**Last Updated:** April 2026

---

## Overview

This document defines the recommended next implementation step for Milo's AI system.

The product vision is still agent-first. The implementation order is not.

For v0.1, Milo should be built as a **Discover-first recommendation product** with a narrow AI layer. The goal is to deliver a strong first impression from taste alone, then improve recommendations as user history and feedback accumulate.

This means v0.1 should focus on:

- a finite Discover feed
- onboarding-driven taste personalization
- lightweight recommendation explanations
- fast feedback loops that improve the next feed

It should not start with chat orchestration, streaming infrastructure, or broad agent behavior.

---

## Core Decision

### Hard recommendation

Build **Discover-first v0.1**.

Use the AI service as a narrow recommendation layer that:

- reranks bounded candidate sets
- writes short section narration
- writes short card rationales

Do **not** make the first implementation a full chat backend, a streaming system, or a general AI agent runtime.

### Why

Current repo reality:

- Discover exists in app navigation but is still a placeholder
- chat UI exists, but the backend is still missing
- the backend already has the most useful discovery inputs:
  - onboarding intent and quiz preferences
  - profile and taste memory
  - watch history
  - metadata cache
  - title/entity resolution

The fastest path to product value is not chat infrastructure. It is a recommendation engine with a real Discover surface.

---

## Product Goal For v0.1

The v0.1 Discover feed should optimize for **best first impression**.

That means:

- a new user should get strong recommendations immediately after onboarding
- the feed should feel curated, not random
- the feed should explain itself briefly
- lightweight actions should improve the next feed quickly

The feed should feel like Milo has taste, even before Milo has much history.

---

## Non-Goals For v0.1

v0.1 should not include:

- real chat backend implementation
- SSE streaming and replay
- Redis Streams worker orchestration
- PocketFlow in the hot path
- conversation summaries
- long-term memory extraction from chat
- vector memory retrieval with Qdrant
- graph memory
- broad tool-using agent behavior

Those are later layers, not the first shipping layer.

---

## What Discover v0.1 Should Be

Discover should be a **finite section-based feed**, not infinite scroll.

Recommended initial feed shape:

1. `Picked for you`
2. `Based on your taste`
3. `Try something a bit outside your usual`

Fallback section type when personalization is weak:

- `Popular now` or `Staff picks`

Each section should have:

- a short Milo-style heading or framing line
- a small ranked set of recommendation cards
- a brief rationale for each card

### Hard feed contract for v0.1

The initial feed should be deterministic in shape:

- section order is fixed
- total section count is fixed at `3`
- target `6` cards per section
- duplicates across sections are not allowed
- if a section has fewer than `4` valid cards after filtering and dedupe, Go should replace that section with the fallback section type
- the fallback section replaces at most one section in v0.1; it is not appended as a fourth rail

This should feel closer to a curated magazine than an endless algorithmic feed.

---

## Personalization Maturity Model

### Cold start

Use mostly:

- onboarding intent
- onboarding quiz answers
- favorite titles or anchors from onboarding
- broad popularity or editorial fallback

Cold-start recommendation blend:

- `70%` taste and onboarding
- `30%` safe fallback candidates

These percentages are candidate-pool allocation targets, not final score weights.

### Early user

Add:

- watch history
- watchlist
- explicit likes and dislikes
- hide and block actions
- more-like-this and less-like-this actions

Recommended blend:

- `40%` onboarding taste
- `40%` history and feedback
- `20%` exploration

These percentages are candidate-pool allocation targets, not final score weights.

### Established user

Prioritize:

- reinforced preferences
- recent completions
- negative signals and repetition control
- creator, genre, and theme affinity where metadata is strong
- controlled novelty

Recommended blend:

- `20%` onboarding taste
- `60%` history and feedback
- `20%` exploration

These percentages are candidate-pool allocation targets, not final score weights.

---

## Discover v0.1 Inputs

The first real feed should be built from durable structured state only.

Primary inputs:

- `content_intent` from onboarding
- `user_preferences`
- `taste_quiz_responses`
- `watch_history`
- `watchlist`
- `blocked_titles`
- explicit feedback
- provider connections when present
- cached metadata and canonical title records

v0.1 should **not** depend on conversational memory.

---

## Recommendation Strategy

Recommendation generation should be split into two layers:

1. deterministic candidate generation
2. bounded AI reranking and narration

### Deterministic candidate generation

This should stay outside the LLM.

The Go side should build candidate pools such as:

- `taste_match_pool`
- `history_anchor_pool`
- `exploration_pool`
- `fallback_pool`

These pools should apply hard filters first:

- content intent constraints
- blocked titles
- already watched suppression where appropriate
- title type filters
- basic freshness and duplication control

### Hard rules vs soft rules

Hard rules must always be enforced by Go:

- no blocked titles
- no exact duplicate titles across the final feed
- respect `content_intent`
- watched suppression rules
- title type filters
- final section size limits

Soft rules may be influenced during AI reranking:

- diversity within a section
- how strongly to favor exploration candidates
- which items appear first within a bounded candidate set
- which rationale best explains a pick

### AI involvement in v0.1

The AI service should only:

- rerank a bounded candidate set
- write section narration
- write short recommendation rationales
- help maintain diversity between nearby picks

It should **not**:

- fetch arbitrary new content on the hot path
- run multi-step planning
- own user actions
- own persistence

### Candidate pool size

Per feed generation, the AI service should receive a bounded candidate pool, ideally around `20-50` titles total or a bounded count per section.

That keeps quality inspectable and latency controlled.

---

## Best Feed Design For v0.1

### Section 1 - Picked for you

Purpose:

- strongest overall personalized section
- first section on screen
- should feel immediately relevant

Inputs:

- onboarding preferences
- strongest history signals if available
- explicit likes and dislikes

### Section 2 - Based on your taste

Purpose:

- anchor recommendations to a known preference
- make the feed feel explainable and trustworthy

Cold-start behavior:

- anchor to onboarding taste rather than history

Warm-user behavior:

- anchor to recent liked or completed titles

### Section 3 - Try something a bit outside your usual

Purpose:

- avoid filter bubbles
- add controlled exploration
- make Milo feel thoughtful rather than repetitive

Rules:

- exploration should still respect hard dislikes
- picks should be adjacent to known taste, not random

### Fallback section - Popular now or staff picks

Use only when:

- personalization is sparse
- recommendation confidence is weak
- one of the core sections cannot be filled with enough valid titles

---

## Feedback Loops

Discover v0.1 should include lightweight actions only.

Recommended actions:

- `add_to_watchlist`
- `mark_watched`
- `hide`
- `block_title`
- `more_like_this`
- `less_like_this`

These actions matter because they improve the next feed faster than passive browsing alone.

### Action semantics

These actions must be treated as distinct product signals.

#### `add_to_watchlist`

- meaning: the user is interested but has not watched yet
- effect: add the title to `watchlist`, suppress redundant recommendation of the exact same title for a period, and use it as a positive affinity signal for similar titles
- analytics meaning: positive intent to watch later

#### `mark_watched`

- meaning: the user has already seen the title
- effect: write to `watch_history`, remove the exact title from future discovery, and use it as a history signal rather than a positive or negative preference by itself
- analytics meaning: inventory correction plus watch-history enrichment

#### `hide`

- meaning: the user does not want to see this title in discovery right now
- effect: remove the exact title from the current feed and suppress it from discover for a cooldown period
- effect on taste model: weak negative signal; do not treat it as a broad dislike of related genres, creators, or themes
- analytics meaning: local recommendation rejection, not long-term taste rejection

#### `block_title`

- meaning: the user never wants this exact title recommended again
- effect: persist the title in `blocked_titles` and always exclude it from discover and chat recommendations unless the user explicitly searches for it later
- effect on taste model: strong negative signal for the exact title only; related content may be downweighted slightly but should not be fully excluded unless reinforced by more signals
- analytics meaning: durable exact-title rejection

#### `more_like_this`

- meaning: the user wants more recommendations adjacent to this title's profile
- effect: upweight nearby candidates sharing relevant genre, theme, creator, pacing, or title-type signals depending on available metadata
- effect on taste model: positive affinity expansion from a concrete anchor title
- analytics meaning: explicit positive preference refinement

#### `less_like_this`

- meaning: the user wants fewer recommendations adjacent to this title's profile, but is not necessarily rejecting the exact title forever
- effect: downweight nearby candidates that share the strongest matched signals with the title in the current recommendation context
- effect on taste model: medium-strength negative preference refinement, broader than `hide` but weaker and less permanent than `block_title`
- analytics meaning: explicit negative preference refinement

### Ranking implications

The ranking layer should treat these actions differently:

- `hide` = suppress the exact title temporarily
- `block_title` = permanently suppress the exact title
- `less_like_this` = reduce similar-content ranking, not just the exact title
- `mark_watched` = remove exact title and improve history awareness, not count as dislike

Collapsing these into one generic negative signal would make the product learn the wrong thing.

### Long-term memory implications

These actions should also feed Milo's durable taste memory, but not all with the same strength.

#### Memory tiers

For v0.1 and v0.2, long-term memory should be stored as structured preference records, not freeform AI memory.

Useful durable memory types are:

- exact-title exclusions
- positive taste affinities
- negative taste affinities
- preferred title types
- reinforced creator, genre, or theme affinities

#### Promotion rules by action

`hide`

- should **not** create long-term taste memory by itself
- should only create temporary feed suppression for the exact title
- if the user repeatedly hides titles with the same dominant signals, that pattern may later be promoted into a negative preference

`block_title`

- should always create durable exact-title memory
- should not create a broad genre or theme dislike by itself
- repeated blocks across similar titles may later contribute to a broader negative preference

`less_like_this`

- should create a negative preference candidate tied to the strongest matched signals for that title in context
- should be medium-strength durable memory
- repeated `less_like_this` actions across related titles should strengthen the corresponding negative preference

`more_like_this`

- should create a positive preference candidate tied to the strongest matched signals for that title in context
- should be medium-strength durable memory
- repeated `more_like_this` actions across related titles should strengthen the corresponding positive preference

`add_to_watchlist`

- should be treated as weak positive interest
- should inform near-term ranking immediately
- should only become durable taste memory when reinforced by later watch, completion, or repeated similar actions

`mark_watched`

- should update watch history first, not durable preference directly
- may strengthen affinity only when paired with other positive evidence such as completion, rewatch, explicit likes, or related feedback actions

#### Memory extraction rule

Long-term memory should be created from **repeated patterns**, not from every isolated action.

Examples:

- one `less_like_this` on a slow-burn crime movie should not become "user dislikes crime dramas"
- three `less_like_this` actions across slow-burn crime titles may become a negative pacing or theme preference
- one `more_like_this` on a surreal anime should not become a permanent genre preference
- repeated `more_like_this` plus watchlist adds around surreal psychological titles can become a durable affinity

#### Memory confidence model

Preference memory should use simple confidence tiers:

- `weak` = single signal, affects local ranking lightly
- `medium` = repeated or reinforced signal, affects ranking more broadly
- `strong` = repeated signal plus behavior support, becomes stable long-term memory

This keeps Milo from overfitting on one tap.

### Metric guidance

These actions should be measured separately.

Recommended metric meanings:

- `watchlist_add_rate` = recommendation attractiveness
- `mark_watched_rate` = catalog/history correction and prior exposure
- `hide_rate` = feed-level mismatch or repetition
- `block_rate` = durable title-level rejection
- `more_like_this_rate` = recommendation trust and appetite for stronger personalization
- `less_like_this_rate` = preference correction and overfitting signal

### Memory metrics

Because these actions also shape long-term memory, Milo should track memory-specific metrics separately from feed metrics.

Recommended memory metrics:

- `memory_promotion_rate` = how often repeated action patterns become durable preferences
- `memory_reversal_rate` = how often later behavior contradicts promoted memory
- `negative_preference_precision` = how often negative memory improves hide and block outcomes
- `positive_preference_precision` = how often positive memory improves watchlist and watch outcomes
- `overfitting_rate` = how often a single action created an overly broad taste assumption

### Feedback rules

- every action should update durable user state in Go-owned storage
- actions should trigger discover cache invalidation
- actions should influence the next feed immediately when feasible
- analytics should log action type separately with `user_id`, `feed_id`, `section_id`, `unified_title_id`, and timestamp

### Implementation rule

There should be a clear split between:

- immediate feed effects
- durable memory effects

Immediate feed effects happen on every action.

Durable memory effects should be conservative and confidence-based.

v0.1 does not need ratings, long review text, or AI action proposals.

---

## Architecture Summary

```text
Flutter App
  -> Go API
       - auth/session
       - onboarding/profile/watch history
       - metadata/entity resolution
       - discover feed endpoint
       - discover cache + invalidation
       - deterministic candidate generation
       -> PostgreSQL
       -> Redis
       -> AniList / TMDB / Trakt
       -> Internal Python AI Service
            - bounded rerank + narration
            - schema-validated discover output
            -> LiteLLM
```

Core rule:

- the app talks only to Go
- Go owns product truth and feed generation inputs
- the AI service is a narrow internal recommender layer

---

## Runtime Boundaries

### Go API owns

- auth and sessions
- provider linking and token lifecycle
- onboarding and preference storage
- watch history, watchlist, block, and feedback writes
- metadata cache and title resolution
- discover cache and invalidation
- deterministic candidate generation
- app-facing discover response contract

### AI service owns

- reranking bounded candidates
- section narration
- recommendation rationale generation
- light diversity shaping within bounded candidates

### The LLM must not own

- direct provider API access
- raw SQL or database writes
- direct user actions
- arbitrary tool use
- broad chat orchestration in v0.1

---

## API Shape For v0.1

### App to Go API

#### `GET /api/v1/discover`

Returns the current discover feed.

#### `POST /api/v1/discover/refresh`

Triggers explicit regeneration of the feed.

#### Feedback and state endpoints

These should be deterministic Go-owned endpoints:

- add to watchlist
- mark watched
- hide title
- block title
- more like this
- less like this

### Go to AI service

The v0.1 path can be synchronous.

Go should send one bounded discover request containing:

- `user_id`
- `content_intent`
- compact taste snapshot
- bounded `candidate_sections[]`
- exclusions already applied

This plural `candidate_sections[]` shape is the canonical discover request contract for v0.1.

The AI service returns:

- ranked sections
- card rationales
- section narration

There is no need for Redis Streams or asynchronous run orchestration in v0.1.

---

## Discover Request Contract

Go should build a compact request object for the AI service.

Suggested fields:

- `request_version`
- `user_id`
- `content_intent`
- `taste_snapshot`
- `history_snapshot`
- `feedback_snapshot`
- `candidate_sections[]`

### `taste_snapshot`

Should include a compact, structured view of:

- explicit preferences
- negative preferences
- onboarding anchors
- preferred title types
- connected provider state when relevant

### `candidate_sections[]`

Each section candidate set should include:

- `section_type`
- `section_goal`
- `candidates[]`

Each candidate should include at least:

- `unified_title_id`
- `canonical_name`
- `title_type`
- `source_reason`
- `feature_scores`
- `matched_preferences`
- `metadata_summary`

---

## Discover Response Contract

The AI service response should be schema validated.

Suggested top-level fields:

- `feed_version`
- `generated_at`
- `sections[]`

Each section should include:

- `section_type`
- `title`
- `narration`
- `cards[]`

Each card should include:

- `unified_title_id`
- `title_type`
- `short_rationale`
- `matched_signals`
- `confidence`

The Go API should convert this into the final app-facing discover response.

`confidence` is an internal experimentation field in v0.1. The app does not need to expose it yet.

### App-facing discover response contract

`GET /api/v1/discover` should return a stable app-facing payload.

Suggested top-level fields:

- `feed_id`
- `feed_version`
- `generated_at`
- `expires_at`
- `is_stale`
- `sections[]`

Each section should include:

- `section_id`
- `section_type`
- `title`
- `narration`
- `cards[]`

Each card should include:

- `unified_title_id`
- `title_type`
- `canonical_name`
- `poster_url`
- `year`
- `short_rationale`
- `matched_signals`
- `available_actions[]`

`available_actions[]` should be limited to the v0.1 discover actions:

- `add_to_watchlist`
- `mark_watched`
- `hide`
- `block_title`
- `more_like_this`
- `less_like_this`

The app should render these as explicit user actions, not implicit gestures, so analytics and product semantics stay unambiguous in v0.1.

The feed is finite. There is no pagination in v0.1.

---

## Caching And Invalidation

Discover should be generated on demand and cached by Go.

### Initial cache policy

- cache key scoped by `user_id` and `feed_version`
- initial TTL of `6h`
- stale-while-revalidate behavior on read

### Freshness rules

The freshness behavior should be explicit:

- `GET /api/v1/discover` may serve stale cached content while triggering background regeneration
- `POST /api/v1/discover/refresh` should block until a fresh feed is generated or a timeout is reached
- feedback actions should invalidate the current feed immediately
- after invalidation, the next `GET /api/v1/discover` should regenerate synchronously if no valid cache remains
- if regeneration fails and a cached feed exists, Go should serve the last good cached feed

### Invalidate on

- onboarding completion
- watch history mutation
- provider import completion
- explicit preference change
- watchlist change
- block or hide action
- more-like-this or less-like-this feedback

Discover should use durable state only. It should not depend on ephemeral per-session context in v0.1.

### Synchronous AI hop policy

The Go-to-AI discover call is synchronous in v0.1, so failure behavior must stay simple:

- target timeout budget: `2s`
- hard timeout budget: `5s`
- no automatic retries on the user request path
- if AI fails and a cached feed exists, serve the last good cached feed
- if AI fails and no cached feed exists, Go should assemble a deterministic fallback feed from the fallback pool with generic rationale copy

---

## Candidate Corpus Guidance

The candidate corpus matters more than fancy orchestration.

v0.1 should prioritize:

- strong metadata quality
- enough coverage across anime, movies, and series
- a stable curated fallback set
- recent and popular titles where useful
- enough adjacent content to support exploration sections

Do not overbuild collaborative filtering or complex vector retrieval before the corpus and heuristics are good.

---

## Recommended AI Service Stack For v0.1

### Keep now

- Python internal service
- FastAPI
- LiteLLM
- Pydantic response validation

### Defer

- PocketFlow orchestration
- Qdrant
- Redis Streams
- async run lifecycle machinery
- memory extraction pipelines
- chat SSE infrastructure

### Why defer PocketFlow in v0.1

PocketFlow is still a good fit for later bounded workflows, especially once Milo adds multiple AI flows like chat, discover, memory extraction, and background refresh.

For v0.1, though, the discover path is simple enough that a direct synchronous request-response flow is better. It reduces moving parts and helps the team focus on recommendation quality first.

---

## Evaluation For v0.1

Keep evaluation practical.

### Offline checks

- cold-start relevance
- section diversity
- rationale grounding
- duplicate suppression

### Online metrics

- card click-through rate
- add-to-watchlist rate
- mark-watched rate
- hide and block rate
- discover refresh rate
- return usage after first recommendations

v0.1 does not need a large agent-evals system. It needs a small, honest recommendation-quality loop.

---

## Implementation Plan

### Phase 1 - Discover v0.1 backend

- add `GET /api/v1/discover`
- add `POST /api/v1/discover/refresh`
- build deterministic candidate generation in Go
- define discover request and response contracts
- create a thin internal Python AI service for rerank plus narration
- add Go-side discover cache and invalidation

### Phase 2 - Discover v0.1 app

- replace Discover placeholder screen with a real discover feed
- add discover repository and controller
- render finite sections with recommendation cards
- wire lightweight feedback actions

### Phase 3 - Discover v0.2 learning loop

- improve ranking from watch history and explicit feedback
- add repetition suppression and novelty controls
- improve mixed anime and western behavior
- improve rationale quality and confidence handling

### Phase 4 - Agent layering later

- add real chat backend
- add streaming and replay
- add conversation summaries
- add conservative memory extraction
- introduce PocketFlow when multiple bounded workflows justify it
- introduce Qdrant only if retrieval quality truly needs it

---

## What Moves To Later Phases

These are intentionally moved out of the v0.1 critical path:

- chat-first architecture
- event-driven AI run orchestration
- lease and claim mechanics
- streaming SSE event models
- memory proposal pipelines
- vector collection design
- graph discussions
- broad agent abstractions

They are not rejected. They are delayed until Milo has a real recommendation core worth layering them onto.

---

## Final Recommendation

For Milo v0.1, optimize for **discoverability and first-session quality**, not agent complexity.

Build:

- a real Discover feed
- strong onboarding-to-feed mapping
- bounded candidate generation
- light AI reranking and narration
- immediate feedback loops

Then add history-aware refinement, chat, memory, and orchestration layers one step at a time.

That path gives Milo the best chance of feeling smart early without overbuilding the platform first.

---

## Discover v0.1 Scaffold Checklist

### Backend scaffold

- [x] Add `GET /api/v1/discover`
- [x] Add `POST /api/v1/discover/refresh`
- [x] Return a stable stub payload with fixed sections, cards, and rationale copy
- [x] Keep the current backend contract deterministic so the app can scaffold against it now

### Flutter Discover scaffold

- [x] Replace the Discover placeholder route with a real scaffold screen
- [x] Add Discover API client, models, repository, and controller/state layer
- [x] Load and render the stub feed as fixed rails/cards before personalization logic exists
- [x] Handle loading, empty, and retry states against the current stub contract

### Next backend steps

- [ ] Swap static feed assembly for deterministic candidate generation in Go
- [ ] Source candidates from onboarding taste, preferences, watch history, and fallback pools
- [ ] Enforce hard rules in Go: dedupe, blocked-title filtering, watched suppression, and section size limits
- [ ] Add cache plus refresh invalidation around discover feed generation

### Next feedback and action steps

- [ ] Wire lightweight card actions: add_to_watchlist, mark_watched, hide, block_title, less_like_this, and refresh
- [ ] Persist those signals so the next discover feed can react quickly
- [ ] Define how each action updates suppression, reranking, or exploration behavior
- [ ] Add basic instrumentation for feed load, card taps, and feedback actions

### Later AI-service integration steps

- [ ] Introduce a thin internal AI rerank-and-narration service after deterministic candidate pools are stable
- [ ] Keep AI bounded to section reranking, section framing, and short card rationales
- [ ] Validate structured responses and keep Go responsible for hard constraints and fallback behavior
- [ ] Defer chat orchestration, streaming, memory, PocketFlow, and vector retrieval until after Discover quality is solid
