# Milo — Product Specification

**Version:** 0.2  
**Status:** Product intent + phased MVP behavior  
**Platform:** Android first, iOS later

---

## 1. Purpose

Milo is a conversational AI product for people who watch across anime and western media. It should feel like a taste-aware companion, not a tracking app with a chat box attached.

This document is the product spec. It defines product intent, UX rules, and phased behavior. It does **not** claim every behavior here is already live in the repo.

Related documents:

- `docs/ARCHITECTURE.md` — current system reality and service boundaries
- `docs/GO_AI_RUNTIME.md` — target Go AI runtime and deploy shape
- `docs/CHAT_EXPERIENCE.md` — chat run model, confirm cards, and streaming behavior
- `docs/DISCOVER_SURFACE.md` — Discover as a bounded secondary surface
- `docs/MEMORY_AND_RETRIEVAL.md` — phased memory, retrieval, and ranking rules
- `docs/UX_SURFACES.md` — screen-level UX behavior

---

## 2. Product Positioning

### Core idea

Milo helps users decide what to watch by combining:

- conversation as the primary surface
- durable taste understanding over time
- grounded recommendation logic
- clear rationale for every meaningful suggestion

### What Milo is not

- not a generic chatbot for entertainment trivia
- not a provider dashboard with AI garnish
- not an infinite recommendation feed product
- not a social watch app in MVP

---

## 3. State Labels

This repo needs clear separation between product ambition and shipping reality.

### Current reality

- Flutter app exists
- Go API exists
- app shell has 4 main tabs: Discover, Chat, Library, Profile
- Discover, Library, Profile, onboarding, and provider-linking flows are real
- chat UI exists, but real backend chat runtime does not yet
- current chat behavior is fake/local placeholder behavior

### Phase 1

First real AI runtime target:

- chat runs through a single Go deploy with modular internals
- assistant responses stream over SSE
- one bounded agent uses tools, with no supervisor / multi-agent / planner-executor layer
- tools are bounded and deterministic where possible
- write actions require explicit confirm flows
- stop-and-replace interruptions are supported
- Chat and Discover share the same recommendation brain
- Discover remains a bounded secondary surface

### Later target state

- stronger memory extraction and promotion workflows
- richer Discover narration/reranking
- deeper Postgres-backed graph semantics and retrieval layers
- voice and richer realtime control

---

## 4. Problem

### 4.1 Fragmented watch identity

People who watch anime and western media split their identity across multiple systems:

- AniList for anime history and metadata
- Trakt for western history
- TMDb for western metadata
- scattered notes, feeds, friends, and forums for discovery

No single product understands the full watch identity and current intent of a user who moves across all of them.

### 4.2 Broken recommendation UX

Most recommendation surfaces are weak because they are:

- feed-first instead of intent-first
- opaque about why something was suggested
- forgetful across sessions
- bad at handling nuance like pacing, mood shifts, or exclusions

### 4.3 The gap Milo fills

Milo should understand:

- what the user watches
- how the user talks about taste
- what the user wants right now
- why a recommendation is or is not a fit

---

## 5. Target User

**Primary persona: the cross-platform watcher**

- age 18–32
- watches both anime and western media, or cares about at least one deeply
- already uses some tracking or metadata tools
- expects software to remember context between sessions
- wants recommendation rationale, not just recommendation output

Less aligned users:

- casual single-platform viewers
- users mainly seeking social/community features
- users mainly seeking collection management rather than recommendation help

---

## 6. North Star And Success

### North star

Users come back to Milo within the same week for a follow-up recommendation or continuation of an earlier conversation.

### MVP success signals

| Goal | Signal |
|---|---|
| Return usage | User comes back within 7 days for another recommendation or follow-up |
| Cold-start value | Milo can help a new user before they import everything |
| Trust | Recommendations include clear rationale and feel grounded |
| Learning | Milo gets better as explicit and behavioral signals accumulate |

---

## 7. Product Pillars

### 7.1 Conversation is home

Chat is the primary surface. Every other surface should feel like supporting context.

### 7.2 Explainability is mandatory

Recommendations need visible reasons. A recommendation without rationale is a product bug.

### 7.3 Taste continuity matters

Milo should improve with use and should not behave like each session starts from zero.

### 7.4 Bounded scope beats fake breadth

Milo should do a smaller set of recommendation tasks well before pretending to be a broad autonomous agent.

### 7.5 Product truth stays grounded

User data, watch history, provider links, metadata, and durable state stay product-owned. The model runtime should assist, not become the source of truth.

Phase 1 watch history, provider imports, ratings, and behavioral data may improve recommendations as inputs or signals, but durable Phase 1 AI memory writes stay limited to explicit preferences and direct corrections.

---

## 8. Core Surfaces

### 8.1 Chat

Chat is Milo's home surface.

Users should be able to:

- ask for recommendations in natural language
- refine recommendations through follow-up questions
- ask about specific titles
- continue from Discover or title-detail context
- act on confirmed writes when the user explicitly approves

**Phase-1 expectation:**

- streaming responses
- embedded recommendation cards
- bounded tool use from one agent
- short rationale by default, with expandable why-on-demand UX
- visible interruption handling

Chat is the primary home for write confirmations and should be the only primary thread surface in MVP.

**Later target state:**

- stronger memory-backed continuity
- better grounded explanation snippets
- richer multimodal interaction

### 8.2 Discover

Discover is a secondary surface, not the architectural driver.

Its role is to:

- proactively surface finite recommendation sets
- give users something to react to without typing first
- hand off naturally into chat

Discover uses the same recommendation brain as Chat; only the presentation differs.

**Phase stance:** Discover may begin more deterministic and become more narrated and AI-shaped over time.

### 8.3 Library

Library is the user's tracked watch inventory and history surface.

Its role is to:

- show watched titles in History and saved titles in Watchlist
- use two tabs: History + Watchlist
- reflect imports and manual watch logging in History
- provide stable product truth for recommendation grounding
- emit structured handoff context into Chat when users start from a title or library item
- keep Watchlist as the place for items saved from Discover
- let users remove Watchlist items in Library, while add continues to happen from Discover/chat flows

### 8.4 Profile

Profile exposes:

- connected providers
- account state
- visible taste memory / preference summaries

Profile is important for trust, but it is not the emotional center of the product.

---

## 9. MVP Scope

### 9.1 In scope

#### Chat-first recommendation UX

- Chat as the default home tab
- Milo responds in natural language
- recommendation cards can appear inline inside the conversation
- title-specific follow-ups continue in chat, not a detached result page
- confirm cards handle writes inline before the backend commits them

#### Onboarding with intent gating

- user chooses `western_only`, `anime_only`, or `mixed`
- `western_only` users can continue without AniList
- `anime_only` and `mixed` users must connect AniList before anime-enabled onboarding completes
- Trakt remains optional and post-onboarding

#### Confirmed writes in Phase 1

- watchlist add/remove
- watched/progress updates
- taste preference updates
- hide/block actions
- all writes require inline chat confirm cards before commit

#### Provider linking

- Google sign-in for auth
- AniList for anime link/import
- Trakt for optional western history import

#### Backend-owned durable product data

- Milo stores canonical watch/history and preference-related product data in its own backend/database
- provider data is imported and normalized; providers are not product truth
- Postgres is the canonical source of truth
- pgvector in Postgres powers Phase 1 semantic retrieval
- a typed graph layer lives in Postgres; no graph DB is part of the plan now

#### Discover as bounded recommendation surface

- finite sections
- rationale-bearing cards
- easy handoff into chat
- shared recommendation brain with Chat

#### Taste memory visibility

- user can see some of what Milo knows about their taste
- memory visibility supports trust even before full editing controls exist
- Phase 1 memory writes come only from explicit preferences and direct corrections

### 9.2 Explicitly phased AI behavior

#### Phase 1

- real backend chat runtime
- SSE streaming
- one bounded agent with tools
- bounded recommendation and title-context workflows
- deterministic ranker with LLM explanation
- candidate pool starts with Milo catalog entries; live provider fetch happens only when catalog coverage is weak or missing, then results are stored back into the Milo catalog
- semantic retrieval is scoped to title facts and memory summaries, not raw transcripts
- cross-media analogies are allowed only as light LLM reasoning over grounded metadata
- explicit writes are allowed only through confirm flows for watchlist add/remove, watched/progress, taste prefs updates, and hide/block actions
- best-effort continuity and reconnect behavior

Note: Phase 1 memory writes come only from explicit preferences and direct corrections, and Phase 1 memory summaries are persisted compact summaries.

#### Later phases

- stronger automatic memory extraction/promotion
- richer Discover narration/reranking
- broader Postgres graph-layer usage for explanation and routing
- voice and richer realtime interaction

### 9.3 Out of scope for MVP

- provider write-back/sync back to AniList or Trakt
- broad autonomous agents acting in background
- infinite-feed social discovery product
- desktop/web clients
- collaborative/social features
- push notifications as a core dependency

### 9.4 Library medium redesign: History + Watchlist

Library is in scope for a medium redesign, not a full product replatform.

#### Implementation slices

1. **Define the data contract.**
   - Add/confirm backend support for listing and removing watchlist items.
   - Keep watchlist add out of Library API scope; items are added from Discover or chat-driven flows.
   - Preserve History as the existing tracked-library source of truth.

2. **Reshape the Library shell.**
   - Replace the single Library view with tabs for History and Watchlist.
   - Keep navigation and app-shell behavior unchanged outside Library.

3. **Render Watchlist as minimal title cards.**
   - Show only the essentials needed to recognize the title.
   - Keep the card design intentionally lighter than History rows/detail treatments.
   - Empty, loading, and error states should be clear and low-noise.

4. **Wire title interaction.**
   - Tapping a Watchlist item opens the existing title popup.
   - Reuse current title detail behavior; do not invent a separate watchlist detail flow.

5. **Polish the medium redesign.**
   - Improve spacing, hierarchy, and tab treatment.
   - Align Library styling with the broader dark-first cinematic system.
   - Make the redesign feel intentional without expanding scope into a full UI overhaul.

#### Acceptance criteria

- Library has exactly two tabs: History and Watchlist.
- Watchlist only shows items saved from Discover.
- Watchlist cards are minimal title cards, not full history rows.
- Tapping a Watchlist card opens the existing title popup.
- Watchlist supports list + remove only.
- Add to Watchlist remains available from Discover/chat flows, not from Library.
- Library polish is visibly improved, but the rest of the app shell remains stable.

#### Risks / unknowns

- Backend shape may need one small API surface addition if watchlist list/remove is not already available.
- The existing title popup may need minor adjustments to work cleanly from Watchlist without duplicating detail logic.
- Minimal cards may create an information-density tradeoff if titles share similar artwork or names.
- The medium redesign may expose style inconsistencies between Library and the rest of the shell.

#### Non-goals

- No watchlist add flow inside Library.
- No separate watchlist detail screen.
- No provider sync/write-back for watchlist state.
- No full visual redesign of the entire app.
- No new recommendation logic changes as part of this UI work.

---

## 10. Provider Roles

| Provider | Role | MVP access |
|---|---|---|
| Google | Identity | Sign-in |
| AniList | Canonical anime metadata + anime history import | Read-only |
| TMDb | Canonical western movie/series metadata | Read-only |
| Trakt | Optional western history import and mapping support | Read-only |
| Milo backend | Durable app truth for user state | Read + Write |

Rules:

- AniList is required only for anime-enabled onboarding paths
- western-only users are never blocked on AniList
- Trakt is optional in MVP
- Milo's own backend is the durable source of truth for product state

---

## 11. Recommendation Principles

- every recommendation should be grounded in a visible signal
- Milo should be honest about uncertainty
- negative signals mean an explicit hard block; otherwise apply a strong penalty
- recommendations should prefer the Milo catalog first
- live provider fetch is fallback behavior for weak or missing catalog coverage, and fetched results must be written back into the Milo catalog
- recommendations should be explainable in plain language, with short rationale first and a deeper why on demand
- deterministic ranking comes first; LLMs explain, they do not silently invent rank
- bounded surprise is good; randomness without reasoning is not

---

## 12. Memory Principles

Memory is one of Milo's differentiators, but the product language should stay honest about phase.

### Near-term behavior

- Milo can use onboarding answers, watch history, linked-provider data, and stable preference data
- Milo should show signs of continuity where grounded data exists
- users can see some memory/preference output in Profile
- Phase-1 memory is structured-first: onboarding, explicit preferences, direct corrections, and persisted compact memory summaries
- Phase-1 watch history, imports, and ratings may improve recommendations as inputs, but they do not become durable AI memory writes
- Phase-1 memory summaries are persisted compact summaries, not full transcript recall
- semantic retrieval uses title facts and memory summaries, not raw transcripts
- memory is stored and interpreted in Postgres; no separate graph DB is part of MVP

### Later target behavior

- stronger extraction from conversation history
- better confidence-based promotion of preferences
- better natural recall across sessions

### Rule

Memory should feel helpful and grounded, not mystical. If Milo references a preference, the user should be able to understand where it likely came from.

---

## 13. User Flows

### 13.1 First launch

1. User opens app
2. Signs in with Google
3. Chooses `western_only`, `anime_only`, or `mixed`
4. If `anime_only` or `mixed`, AniList connection is required before anime-enabled quiz/home access
5. User completes conversational taste seeding
6. Optional provider import may begin
7. User lands in Chat

### 13.2 Returning user

1. User opens app into main shell
2. Chat remains the emotional/default home
3. User can continue in chat, browse Discover, inspect Library, or manage Profile

### 13.3 Discover to chat handoff

1. User sees a recommendation in Discover
2. User taps a title, Library item, or “Ask Milo” style action
3. Structured context and prompt carry into Chat
4. Conversation continues there

---

## 14. Design Principles

### 14.1 Milo speaks first

Surfaces should feel alive and guided, not blank and command-line-like.

### 14.2 Conversation carries the product identity

Cards, snippets, and title actions should feel like parts of dialogue, not separate product silos.

Chat and Discover should feel like two surfaces over the same recommendation brain.

### 14.3 Interface chrome recedes

The product should not feel like a dense dashboard.

### 14.4 Dark-first cinematic tone

Milo should feel intentional, dark-first, and media-native, with electric-blue accenting rather than generic utility-app styling.

### 14.5 Mobile resilience matters

Streaming UX must behave well under interruption, reconnects, and partial failures.

---

## 15. Content And Voice

Milo's voice should be:

- knowledgeable
- specific
- calm
- conversational
- honest about confidence

Milo should not:

- fake certainty
- invent titles
- overhype weak matches
- hide the rationale behind recommendations

---

## 16. Failure And Trust Rules

| Scenario | Expected product behavior |
|---|---|
| Provider unavailable | degrade gracefully, prefer stale/partial over fabricated |
| Chat stream interrupted | attempt best-effort resume or recover durable end state |
| User corrects a preference | correction should take precedence over stale inference |
| User asks to write state | require an inline confirm card before committing |
| Discover is weak for a new user | steer naturally toward chat and onboarding signal |
| No provider history found | acknowledge it and keep going with available signal |

---

## 17. Final Product Stance

Milo is a **chat-first recommendation product with bounded supporting surfaces**.

That means:

- Chat is home
- Discover is secondary and finite
- both surfaces share one recommendation brain
- Library and Profile support trust and continuity
- recommendations stay grounded in product truth
- AI behavior is phased honestly instead of being overstated as already shipped
- the product stays honest about what is product reality versus roadmap intent

---

*This document defines product intent and phased behavior. For implementation reality, see `docs/ARCHITECTURE.md`. For target AI/runtime boundaries, see `docs/GO_AI_RUNTIME.md`.*
