# Milo — Product Specification

**Version:** 0.1 (MVP)
**Status:** MVP scope in active implementation
**Platform:** Android (mobile-first — iOS post-v1)

---

## 1. Overview

Milo is a conversational AI agent for people who watch across anime and western media. It understands taste, remembers preferences across sessions, and explains recommendations in plain language. Milo is not a tracking app with an AI feature — it is an agent-first product where conversation is the primary surface and every other view is a supporting context.

The core hypothesis: if recommendation and discovery are agent-first, with durable memory and real-time provider integration, users will trust and return to Milo as a daily companion rather than a one-off lookup tool.

This document is the product spec, not a claim that every feature below is fully implemented in the repo today. It describes the intended MVP behavior and product boundaries that the current codebase is moving toward.

---

## 2. Problem

### 2.1 Fragmented Behaviour

People who consume both anime and western content live across multiple platforms simultaneously with no product treating this as a first-class problem:

- Discovery happens on social feeds, subreddits, and forums
- Tracking happens on Trakt or Letterboxd
- Anime metadata and ratings live on AniList
- Cast references and general ratings live on IMDb or TMDb

There is no single place that understands a user's full watch identity. Milo solves this whether or not users have external tracking accounts.

### 2.2 Broken Recommendation Systems

Existing recommendation engines are optimised for platform retention, not user taste quality:

- Static recommendation rows cannot capture intent shifts ("I'm in the mood for something slow-burn right now")
- Search-first interfaces require the user to do the filtering work the agent should be doing
- No durable memory of personal preferences across sessions
- Recommendations are opaque — users cannot understand why something was suggested
- No cross-provider entity coherence (the same title is a different object on every platform)

### 2.3 The Gap

There is no conversational agent that can reason across fragmented provider data, maintain memory of nuanced preferences, and explain its recommendations in a way users actually trust.

---

## 3. Target User

**Primary persona: The Cross-Platform Watcher**

- Age: 18–32
- Watches anime and western content equally, without treating them as separate interests
- Already uses tracking tools — Trakt, AniList, Letterboxd — and is frustrated by their recommendation quality
- Expects software to remember them between sessions, the same way a knowledgeable friend would
- Does not want to repeat their preferences every time they open an app
- Values transparency: they want to know *why* something was recommended, not just *what*

**What they are not:**
- Casual viewers who watch only mainstream content on a single platform
- Users who need content moderation or parental controls
- Enterprise or B2B users

---

## 4. Product Goals

### 4.1 North Star

Users return to Milo for follow-up recommendations within the same week without being prompted.

### 4.2 MVP Success Criteria

| Criterion | Signal |
|---|---|
| Return usage | User opens Milo again within 7 days of first recommendation |
| Memory acceptance | User receives a personalised recommendation without repeating their preferences |
| Explainability trust | User reads the recommendation rationale and does not ask "why this?" |
| Taste improvement | Recommendation quality improves over time based on explicit and implicit feedback |

---

## 5. Features and Scope

### 5.1 In Scope — MVP

**Agent Chat**
The primary interface. Users ask Milo anything about movies, TV, and anime in natural language. Milo reasons across their watch history, taste memory, and provider data to respond with recommendations, comparisons, summaries, and discovery prompts. Milo speaks first on every screen — the interface is never an empty prompt waiting for a command.

**Onboarding**
A conversational preference seeding flow that branches based on what the user wants to watch. Users first choose whether Milo should focus on western content only, anime only, or both. Western-only users can proceed directly into onboarding without connecting any providers. Users who choose anime-only or mixed mode must connect AniList before anime-specific quiz questions, anime recommendations, and anime discovery are enabled.

**Provider Linking**
Provider linking is domain-specific in MVP. AniList is required during onboarding for users who choose anime-only or mixed mode, because Milo treats AniList as the canonical anime metadata and history source. Western-only users do not need to connect any provider to start using Milo. Trakt remains optional and can be linked after onboarding to import western movie and TV watch history. Milo reads from linked providers to seed the user's local database.

**Watch History Ingestion**
Watch history is stored locally in Milo's database as the primary source of truth. Users can log watches manually via chat ("I just watched X") or through the UI. Users can import existing watch history from AniList (anime) or Trakt (western content) on account link. Without any linked providers, Milo operates from manual entries and onboarding signal with degraded but present recommendation quality for western content. Anime recommendation quality depends on AniList link during anime-enabled onboarding.

**Confirmation-Triggered Write-Back**
**POST-MVP.** For MVP, Milo only reads from and imports data from providers. Write-back functionality (syncing watch status back to AniList or Trakt) is planned for post-MVP. All watch confirmations are recorded in Milo's local database only.

**Recommendation Cards**
Structured cards embedded inside chat responses — not a separate browse surface. Each card includes title, short rationale, confidence signal, and the preference or source that drove the suggestion. Cards are conversational artifacts, not UI chrome.

**Discover Screen**
A secondary surface powered by the same recommendation engine as chat. Displays proactive suggestions without requiring the user to ask. Milo frames these as an active thought, not a static grid.

**Long-Term Taste Memory**
Milo extracts and stores preference signals from every conversation. These are written with a confidence threshold — low-confidence signals are held in a pending state until reinforced. Memory is visible to the user. Milo references memory naturally in conversation ("You mentioned you liked slow-burn dramas, so…").

**Graph Snippets**
When relevant, Milo surfaces relationship context inline — "this director made X which you rated highly" — drawn from the knowledge graph. These appear as lightweight inline artifacts inside the chat stream.

**Explainability Signals**
Every recommendation includes a short rationale — source of suggestion, which preference it matched, and a confidence indicator. This is non-negotiable UX behaviour, not an optional detail.

### 5.2 Out of Scope — MVP

- Provider write-back/export (bidirectional sync planned post-MVP)
- Automatic background sync to providers
- Full write-back to AniList or Trakt (ratings, episode progress, list mutation)
- Desktop or web clients, and iOS (iOS is planned post-v1)
- Non-Google authentication providers
- Broad under-18 support and content moderation modes
- Multi-tenant B2B or admin product variants
- Letterboxd, IMDb, or Plex integration
- Collaborative or social features (shared lists, friend activity)
- Push notifications

### 5.3 Integration Scope

| Provider | Role | Access |
|---|---|---|
| Local Storage | User watch history, ratings, progress (primary) | Read + Write |
| AniList | Anime metadata (primary) + anime watch history and ratings | Read-only (import + metadata) |
| TMDb | Western movie and TV metadata (primary) | Read-only REST |
| Trakt | Western movie and TV watch history and ratings | Read-only (import) |

**Responsibility split:**
- Local storage owns the user's watch history as the source of truth
- AniList provides canonical anime metadata and anime watch history import
- TMDb provides canonical western movie and TV metadata
- Trakt provides western watch history import and ID mapping only
- Milo's internal layer owns in-app interaction signals — recommendation feedback, card interactions, conversational confirmations

**Metadata Caching:**
- Server-side cache-aside: Redis (hot cache) → PostgreSQL (canonical normalized title records + bounded provider snapshots) → Provider API
- AniList handles ALL anime metadata requests
- TMDb handles ALL western content (movies, TV shows) metadata requests
- Provider cache identity is type-aware to avoid TMDb movie/TV ID collisions
- Cache-aside pattern with async Redis warming and request coalescing
- Milo persists only the subset of provider metadata needed for product surfaces and touched titles; it does not mirror provider catalogs
- Discover and onboarding prewarm only small ranked sets, not bulk provider inventories
- Graceful degradation when providers unavailable or rate-limited (serve stale, partial, or temporarily unavailable results)

**Anime Feature Gating:**
- Users first choose western-only, anime-only, or mixed mode during onboarding
- Users who choose anime-only or mixed mode must connect AniList before anime quiz questions and anime recommendations unlock
- Western-only users skip AniList and see western-only content throughout the app
- Can connect AniList later in settings to unlock anime features

**Entity resolution:** Trakt history entries are enriched with TMDb metadata using provider IDs Trakt exposes natively. AniList entries use AniList metadata directly. Milo maintains an internal unified title ID plus type-aware provider mappings to deduplicate titles across AniList, TMDb, and Trakt. AniList metadata wins for any title with an AniList ID.

---

## 6. User Flows

### 6.1 First Launch

1. Milo greets the user — conversational, not a form
2. User is prompted to sign in with Google
3. Milo asks whether the user wants western-only, anime-only, or mixed recommendations
4. If the user chooses anime-only or mixed mode, Milo requires AniList connection before continuing
5. If the user chooses western-only, Milo skips AniList and proceeds directly to the western onboarding flow
6. Milo asks a sequence of taste-seeding questions through natural dialogue, adapted to the chosen mode
7. If the user linked a provider, Milo begins ingesting watch history in the background
8. Milo confirms ingestion (if applicable) and surfaces an initial recommendation to demonstrate value immediately
9. User lands in the Chat screen with Milo having already said something

**Key Changes:**
- Content intent is captured before the quiz
- AniList connection is required only for anime-enabled onboarding paths
- Western-only users are never blocked on provider linking
- Trakt remains an optional post-onboarding import source
- Users can proceed without any providers and begin tracking western watches manually

### 6.2 Returning User — Chat Recommendation

1. User opens app, lands in Chat
2. Milo has an opening message referencing something contextually relevant (recent release, follow-up from last session, seasonal suggestion)
3. User asks for a recommendation in natural language
4. Milo streams a response with embedded recommendation card(s)
5. Each card shows title, one-line rationale, and the matched preference
6. User can ask follow-up questions about any recommendation inline
7. User can ask Milo to adjust ("something shorter", "not that director") and Milo refines

### 6.3 Discover Screen

1. User navigates to Discover from bottom nav
2. Milo presents a curated set of recommendations framed as a thought ("Based on your run through Shinichiro Watanabe's work, you might be ready for…")
3. Cards are browsable but tappable into a chat continuation — the user can tap a card and enter a conversation about that title
4. No infinite scroll, no algorithmic feed aesthetic — deliberately finite and considered

### 6.4 Provider Linking (post-onboarding)

This is optional for western-only users and for Trakt in all cases. AniList is required during onboarding only when the user chooses anime-only or mixed mode. Users can still track western content locally without ever linking a provider.

1. User navigates to Profile
2. Taps "Connect a provider"
3. Selects AniList or Trakt
4. Completes OAuth flow in-app webview
5. Returns to app, Milo acknowledges the link and begins ingestion
6. User sees a progress indicator while history is pulled
7. Milo surfaces a first recommendation from the newly ingested data

---

## 7. Design Principles

These are non-negotiable UX behaviours. They take precedence over convenience shortcuts during implementation.

### 7.1 Conversation Is Home
The chat surface is the primary interface. Discover, Profile, and Graph views are supporting contexts. They can be invoked from conversation. No feature is more prominent than chat.

### 7.2 Milo Speaks First
Every screen Milo can reach should feel like a thought in progress. Empty states are conversational. Milo never presents a blank prompt or a waiting cursor as a default state.

### 7.3 Structure Emerges From Dialogue
Recommendation cards, graph snippets, comparisons, and charts appear as conversational artifacts inside the chat stream — not as a separate UI layer. The user does not navigate to a results page; results come to them.

### 7.4 Memory Is Visible and Trustworthy
Milo references taste memory naturally and in plain language. When a recommendation is personalised, the signal that drove it is surfaced. Users can view and eventually correct their stored preferences.

### 7.5 Interface Chrome Recedes
Navigation elements are minimal. No heavy tab bars, no dashboard headers. The product identity is in the conversation, not the shell.

### 7.6 Explainability Over Mystery
Every recommendation has a rationale. It may be brief — one sentence — but it must be present. "Because you rated Vinland Saga 9/10" is sufficient. A naked recommendation card with no rationale is a product bug.

### 7.7 Respect Mobile Realities
The streaming chat experience must tolerate reconnects, app backgrounding, and partial network loss. This is a first-class engineering requirement, not an edge case.

### 7.8 Dark-First Cinematic Identity
The visual language is dark-first, using electric blue as the primary accent. The aesthetic is cinematic and intentional — not generic dark mode. UI elements carry visual weight appropriate to a media product.

---

## 8. Information Architecture

```
Milo
├── Chat (home)
│   ├── Message stream
│   ├── Recommendation cards
│   ├── Graph snippets
│   └── Input bar
├── Discover
│   ├── Milo-curated sections
│   └── Card → Chat continuation
├── Search (optional, MVP stretch)
│   └── Title lookup → Chat context
└── Profile
    ├── Linked providers
    ├── Taste memory viewer
    └── Account settings
```

---

## 9. Content and Tone

### Milo's Voice
- Knowledgeable but not condescending
- Specific — Milo names directors, themes, pacing styles, not just genres
- Honest about confidence — Milo says "I'm less certain about this one but…" when appropriate
- Conversational — short sentences, natural line breaks, no bullet-point responses unless the user asks for a list
- Never hypes — Milo does not say "you'll love this" or use superlatives without grounding

### What Milo Does Not Do
- Milo does not recommend content it has no signal on (no hallucinated titles)
- Milo does not pretend to have watched anything
- Milo does not ask the user to repeat preferences it should already know
- Milo does not give a recommendation without a rationale

---

## 10. Memory Model (Behavioural Spec)

Memory is the primary differentiator. These are the behavioural rules that govern how Milo uses it.

**Acquisition**
Milo extracts preference signals from every conversation turn. Signals include genre preferences, pacing preferences, director or creator affinities, thematic interests, and negative preferences ("I don't like isekai with overpowered MCs").

**Confidence Thresholding**
Low-confidence signals (mentioned once, ambiguous context) are stored but not acted on until reinforced. High-confidence signals (repeated, explicitly stated, inferred from ratings) are used immediately.

**Natural Reference**
Milo references memory in the flow of conversation without a preamble. "You mentioned…" or "Based on your history with…" — never "According to my stored memory of your preferences…"

**Visibility**
Users can navigate to a memory view in Profile and see what Milo knows about their taste. This is a trust feature. It is not editable at MVP but the data is visible.

**Continuity**
Milo never starts a new conversation as if the previous ones did not happen. The opening message on each session is informed by what was last discussed or what has recently changed in the user's provider data.

---

## 11. Recommendation Quality Principles

- Recommendations must be reachable — available on a streaming service or accessible to the user
- Recommendations must be grounded in a signal — no recommendation without a matching preference or history anchor
- Milo should not default to the most popular option unless it is genuinely the best match
- Milo should occasionally surface unexpected but well-reasoned suggestions — not just safe choices
- Negative signals are as important as positive ones — a user who stopped watching something midway has told Milo something

---

## 12. Onboarding Requirements

- Must establish meaningful taste signal in under 5 minutes
- Must not feel like a form or a survey — questions are conversational and Milo responds to answers, not just records them
- Must communicate Milo's value proposition before asking for provider access
- Must capture whether the user wants western-only, anime-only, or mixed recommendations before domain-specific provider gating begins
- Must allow western-only users to complete onboarding without linking any provider
- Must require AniList for anime-only or mixed onboarding paths before anime quiz questions and anime recommendations are enabled
- Must allow users to begin tracking western watches manually from day one without any external accounts

---

## 13. Edge Cases and Failure Modes

| Scenario | Expected Behaviour |
|---|---|
| User links a provider with no watch history | Milo acknowledges this and relies entirely on onboarding signal |
| User asks about a title with no graph data | Milo fetches metadata server-side from TMDb (western) or AniList (anime), then caches normalized results locally |
| Provider is rate-limited and Milo has stale metadata | Milo serves stale metadata, flags freshness if needed, and queues a retry |
| Provider is rate-limited and Milo has no cached metadata | Milo returns a graceful temporary-unavailable or partial-result state instead of falling back to direct client-side provider calls |
| Stream disconnects mid-response | Milo resumes from last delivered event on reconnect, not from the start |
| User contradicts a stored memory | Milo updates the preference and acknowledges the correction naturally |
| User asks for a recommendation Milo has already made | Milo acknowledges this and either defends the choice or offers an alternative |
| Both AniList and Trakt have the same title | Entity resolution deduplicates — the user sees one entry, not two |

---

## 14. Privacy and Data Principles

- Provider access is read-only for MVP — write-back to providers planned post-MVP
- OAuth tokens are stored securely and never exposed to the client after initial exchange
- Taste memory is user-owned — visible in Profile, deletable on account deletion
- No data is sold or used for advertising
- Milo does not infer or store sensitive personal attributes

---

## 15. Open Questions (Pre-Development)

- What is the exact copy for Milo's onboarding opening message?
- How many taste-seeding questions constitute sufficient cold-start signal?
- What is the visual treatment for recommendation card confidence levels?
- What is the refresh cadence for ingesting updated provider data after initial link?
- How are recommendation card actions (save, dismiss, "tell me more") designed at the interaction level?
- What does the memory viewer screen look like — a list of statements, a tag cloud, something else?

---

*This document covers product intent, user flows, design principles, and behavioural specification only. Technical architecture, database design, and implementation details are maintained separately.*
