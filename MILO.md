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
- `docs/AI_SERVICE.md` — target AI architecture
- `docs/AI_CHAT.md` — chat run model and SSE streaming behavior
- `docs/AI_DISCOVER.md` — Discover as a bounded secondary AI surface
- `docs/AI_MEMORY.md` — phased memory model
- `docs/screens/SCREENS.md` — screen-level UX behavior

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

- chat runs through Go-backed APIs
- assistant responses stream over SSE
- chat uses internal FastAPI + PocketFlow behind Go
- tools are read-only
- stop-and-replace interruptions are supported
- Discover remains a bounded secondary surface

### Later target state

- stronger memory extraction and promotion workflows
- richer Discover narration/reranking
- vector and graph retrieval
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

---

## 8. Core Surfaces

### 8.1 Chat

Chat is Milo's home surface.

Users should be able to:

- ask for recommendations in natural language
- refine recommendations through follow-up questions
- ask about specific titles
- continue from Discover or title-detail context

**Phase-1 expectation:**

- streaming responses
- embedded recommendation cards
- bounded read-only tool use
- visible interruption handling

**Later target state:**

- stronger memory-backed continuity
- better graph-style explanation snippets
- richer multimodal interaction

### 8.2 Discover

Discover is a secondary surface, not the architectural driver.

Its role is to:

- proactively surface finite recommendation sets
- give users something to react to without typing first
- hand off naturally into chat

**Phase stance:** Discover may begin more deterministic and become more narrated and AI-shaped over time.

### 8.3 Library

Library is the user's tracked watch inventory and history surface.

Its role is to:

- show watched and tracked titles
- reflect imports and manual watch logging
- provide stable product truth for recommendation grounding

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

#### Onboarding with intent gating

- user chooses `western_only`, `anime_only`, or `mixed`
- `western_only` users can continue without AniList
- `anime_only` and `mixed` users must connect AniList before anime-enabled onboarding completes
- Trakt remains optional and post-onboarding

#### Provider linking

- Google sign-in for auth
- AniList for anime link/import
- Trakt for optional western history import

#### Backend-owned durable product data

- Milo stores canonical watch/history and preference-related product data in its own backend/database
- provider data is imported and normalized; providers are not product truth

#### Discover as bounded recommendation surface

- finite sections
- rationale-bearing cards
- easy handoff into chat

#### Taste memory visibility

- user can see some of what Milo knows about their taste
- memory visibility supports trust even before full editing controls exist

### 9.2 Explicitly phased AI behavior

#### Phase 1

- real backend chat runtime
- SSE streaming
- read-only tools
- bounded recommendation and title-context workflows
- best-effort continuity and reconnect behavior

#### Later phases

- stronger automatic memory extraction/promotion
- richer Discover narration/reranking
- graph-grounded explanation
- voice and richer realtime interaction

### 9.3 Out of scope for MVP

- provider write-back/sync back to AniList or Trakt
- broad autonomous agents acting in background
- infinite-feed social discovery product
- desktop/web clients
- collaborative/social features
- push notifications as a core dependency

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
- negative signals matter as much as positive ones
- Milo should avoid lazy popularity defaults when a better match exists
- recommendations should be explainable in plain language
- bounded surprise is good; randomness without reasoning is not

---

## 12. Memory Principles

Memory is one of Milo's differentiators, but the product language should stay honest about phase.

### Near-term behavior

- Milo can use onboarding answers, watch history, linked-provider data, and stable preference data
- Milo should show signs of continuity where grounded data exists
- users can see some memory/preference output in Profile
- Phase-1 memory is structured-first: onboarding, provider imports, watch history, and explicit preferences. Automatic durable memory extraction from chat is later-phase.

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
2. User taps a title or “Ask Milo” style action
3. Context carries into Chat
4. Conversation continues there

---

## 14. Design Principles

### 14.1 Milo speaks first

Surfaces should feel alive and guided, not blank and command-line-like.

### 14.2 Conversation carries the product identity

Cards, snippets, and title actions should feel like parts of dialogue, not separate product silos.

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
| Discover is weak for a new user | steer naturally toward chat and onboarding signal |
| No provider history found | acknowledge it and keep going with available signal |

---

## 17. Final Product Stance

Milo is a **chat-first recommendation product with bounded supporting surfaces**.

That means:

- Chat is home
- Discover is secondary and finite
- Library and Profile support trust and continuity
- recommendations stay grounded in product truth
- AI behavior is phased honestly instead of being overstated as already shipped

---

*This document defines product intent and phased behavior. For implementation reality, see `docs/ARCHITECTURE.md`. For target AI boundaries, see `docs/AI_SERVICE.md`.*
