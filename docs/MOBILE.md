# Milo — Mobile Architecture

**Version:** 0.3  
**Status:** Current mobile reality + target AI-aligned mobile behavior  
**Last Updated:** April 2026

---

## 1. Purpose

This document describes the Flutter app as it exists today and the target mobile behavior for Milo's AI plan.

It should not be read as a promise that all target-state mobile ideas are already implemented.

Related documents:

- `../MILO.md` — product intent
- `ARCHITECTURE.md` — repo/runtime ownership
- `GO_AI_RUNTIME.md` — Go-side AI runtime shape
- `CHAT_EXPERIENCE.md` — chat run model and SSE behavior
- `DISCOVER_SURFACE.md` — Discover recommendation behavior
- `MEMORY_AND_RETRIEVAL.md` — memory and retrieval rules
- `UX_SURFACES.md` — UX map and screen index
- `screens/SCREENS.md` — screen-level UX rules

---

## 2. State Labels

### Current reality

- Flutter app is live
- app shell uses 4 main tabs: Discover, Chat, Library, Profile
- onboarding, provider linking, Discover, Library, and Profile are real
- chat is still driven by fake/local app state
- there is no end-to-end SSE chat runtime yet
- there is no app-side Drift persistence in active repo reality

### Target AI-aligned mobile state

- Go-backed chat APIs
- SSE streaming for chat responses
- durable run-aware app state
- visible stop/cancel affordance during active runs
- best-effort reconnect/recovery behavior
- explicit confirm cards for allowed writes

### Later target state

- deeper local persistence
- stronger offline behavior
- richer conversation history UX
- voice-related interaction

---

## 3. Mobile Principles

| Principle | Mobile meaning |
|---|---|
| Conversation is home | Chat remains the emotional default surface |
| Honest phase boundaries | Do not document speculative offline/local DB systems as already live |
| Streaming matters | Phase-1 mobile chat must handle partial output and interruption well |
| Bounded resilience | Reconnect and recovery matter more than pretending full offline chat exists now |
| Supporting surfaces stay grounded | Discover, Library, Profile, and title detail should hand off naturally to chat |

---

## 4. Current App Shape

### Stack in use

- Flutter
- Riverpod
- `go_router`
- Dio
- Freezed / JSON serialization codegen

### Main shell

Authenticated users land in a persistent 4-tab shell:

1. Discover
2. Chat
3. Library
4. Profile

The shell preserves tab state and is the real baseline for mobile docs.

### Current implemented surfaces

- onboarding and auth gating
- intent selection (`western_only`, `anime_only`, `mixed`)
- AniList connection flow
- Trakt connection flow
- Discover feed screen
- Library screen with filters/history state
- Profile screen with provider state and taste-memory UI
- title popup / detail flow
- cached fallback for Discover, Library, Profile, and title detail when network requests fail
- Chat screen shell with inline cards/snippets, but fake data source

---

## 5. Routing And Navigation

### Current route shape

At a high level the app has:

- onboarding/start routes
- intent selection
- quiz flow
- provider-connect steps when required
- main `/home/*` shell
- nested tab destinations for Discover, Chat, Library, Profile

### Navigation stance

- Chat is the default emotional home
- Discover, Library, and Profile are peer tabs inside one shell
- title-detail interactions should be able to hand off into Chat
- search remains secondary and should not overtake the main 4-tab shell

### Tab baseline

All mobile and screen docs should assume the 4-tab shell, not an older simplified 3-tab model.

---

## 6. Onboarding And Provider Gating

### Product-aligned gating

- `western_only` users can proceed without AniList
- `anime_only` users must connect AniList before anime-enabled onboarding completes
- `mixed` users must connect AniList before anime-enabled onboarding completes
- Trakt is optional and post-onboarding

### Mobile implications

- onboarding routes must branch by content intent
- provider connection UI cannot be described as uniformly optional in all cases
- returning from provider auth must resume the correct onboarding or profile path

### Provider auth presentation

Docs should describe a generic auth handoff rather than overcommitting to full in-app WebView.

What matters for mobile UX:

- user leaves into provider auth safely
- app receives callback
- success/failure state is visible
- onboarding or profile flow resumes correctly

---

## 7. Data And State Architecture

### Current reality

The app is primarily a networked client with local UI state.

Current reliable assumptions:

- auth state and route gating exist
- feature state is managed in Riverpod
- Discover/Library/Profile use backend data
- chat state is currently fake/in-memory

### What not to assume yet

Do **not** treat the following as current mobile truth:

- Drift as active app persistence layer
- queued offline chat sends
- full local conversation cache and merge logic
- conflict-resolution machinery for offline message mutation

Those may exist later, but they should not be documented as current or Phase 1 guarantees.

### Phase-1 app state additions

The first real chat runtime likely needs mobile state for:

- active `run_id`
- conversation/thread identity
- streaming assistant text buffer
- run status (`queued`, `running`, terminal states)
- tool progress display state
- reconnect/recovery state

---

## 8. Chat Architecture

### Current reality

Chat today is a UI shell backed by fake/local repository behavior.

Current characteristics:

- single primary-thread feel
- inline recommendation cards
- inline graph-style snippet presentation
- no real backend persistence/streaming
- graph-style snippets are UI-only artifacts today, not graph-runtime-backed output

### Target chat behavior

Mobile should move to a run-aware SSE client model.

Key behaviors:

- user sends message
- app creates or continues a conversation through Go-backed API
- response streams via SSE
- UI renders text incrementally
- cards/snippets appear inline as conversation artifacts
- active run can be stopped by the user
- new user message supersedes the old active run
- phase-1 chat supports explicit confirm cards for allowed writes

### Conversation model stance

For MVP and Phase 1 docs, assume one primary ongoing chat thread experience first.

Do not over-document a rich multi-conversation list UX as if it is already settled.

### Visible runtime behavior

During active streaming, mobile UX should support:

- sending state
- waiting state
- streaming state
- visible stop button
- inline reconnect/recover messaging when interrupted

### Persistent chrome and keyboard behavior

- Persistent bottom chrome stays docked to the screen edge with safe-area padding; it does not float above content.
- On Chat, the composer remains visible above the global nav.
- When the keyboard opens, the composer lifts with the keyboard while the global bottom nav stays docked.
- Modal and cinematic overlays may keep their softer glass/depth treatment because they are not persistent bottom chrome.

---

## 9. SSE And Reconnect Expectations

### Phase-1 transport

App-facing realtime chat should use HTTP + SSE.

### Mobile responsibilities

- open SSE stream for active run
- render ordered events for one run
- ignore events from superseded/canceled runs
- recover from temporary interruption without corrupting the conversation UI

### Resume promise

User-facing docs should promise best-effort resume, not perfect replay.

That means:

- client may reconnect with last seen event ID when available
- if replay is not available, app should recover durable run state cleanly
- app should prefer a trustworthy final state over pretending nothing happened

### What phase-1 should not promise

- infinite offline buffering of chat turns
- exact replay of every transient progress event in every failure mode

---

## 10. Discover, Library, Profile, And Title Context

### Discover

Current reality:

- real screen
- API-backed data
- deterministic baseline behavior today, not AI-reranked/narrated output yet
- secondary to chat
- search is still secondary/stub-level, not a dominant standalone surface

Mobile stance:

- Discover is finite and supportive
- title interactions should flow into chat naturally

### Library

Current reality:

- real screen
- API-backed history/filtering UI
- acts as product-truth surface for the user

### Profile

Current reality:

- real screen
- provider connection state exists
- taste memory/preference surface exists

### Title detail

Current reality:

- popup/detail handoff exists
- Ask Milo handoff exists

Documentation stance:

- keep basic title detail flow in Phase 1 docs
- richer detail such as heavy cast/crew/related-graph sections can remain later-target behavior

---

## 11. Search Stance

Search should be documented as stretch or secondary, not as the primary organizing surface of the app.

Current practical meaning:

- Discover may expose a search stub or limited title lookup affordance
- search should not displace Chat or the 4-tab home shell in product emphasis

---

## 12. Offline And Local Persistence Stance

### Current stance

The app should tolerate transient network issues. Discover, Library, Profile, and title detail now fall back to durable JSON cache files when network requests fail, and the chat composer disables sending while offline. It is still not an offline-first chat system.

### Phase-1 stance

Support:

- resilient auth/session restore
- temporary reconnect/recovery for streaming
- graceful error and retry flows
- read-only cached fallback on Discover, Library, Profile, and title detail
- one-time offline indication and screen-level stale/cached labeling for supported surfaces

Defer:

- full Drift-backed local product cache
- queued offline chat sends
- offline chat history or message replay
- full optimistic sync engine for messages
- complex merge/conflict handling for durable conversation state

---

## 13. Visual And Interaction Direction

The mobile app remains:

- dark-first
- cinematic rather than generic utility-dark
- minimal in chrome
- recommendation-focused rather than dashboard-heavy

Mobile docs should keep visual guidance consistent with `DESIGN.md`, but not over-specify component systems that are not central to current architecture decisions.

---

## 14. What This Document Intentionally Avoids

This doc should not pretend the app already has:

- offline-first chat, queued sends, or message replay
- local database architecture in active use
- mature conversation history product
- settled voice stack

Those belong in phased planning, not false-present tense architecture.

---

## 15. Final Stance

Milo's mobile architecture today is a real 4-tab Flutter app with strong non-chat surfaces and a placeholder chat runtime.

The next mobile step is not “become fully offline-first.”

The next mobile step is:

- wire chat to Go-backed APIs
- adopt SSE for chat streaming
- support run-aware interruption and best-effort recovery
- keep Chat as the primary surface while Discover, Library, Profile, and title-detail flows continue to support it

---

*If this doc conflicts with route gating or shell behavior, trust `app/lib/app/router.dart`, `app/lib/app/shell/main_shell.dart`, and `app/lib/app/providers.dart` first.*
