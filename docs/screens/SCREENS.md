# Milo — Screen Specifications

**Version:** 0.3  
**Status:** Current screen inventory + target AI UX rules  
**Last Updated:** April 2026

---

## 1. Purpose

This document describes Milo's user-facing screens and interaction rules.

It is intentionally more concrete than `MILO.md`, but it should still distinguish:

- what screens exist now
- what UX behavior is target state
- what richer behavior belongs later

Related documents:

- `../../MILO.md`
- `../ARCHITECTURE.md`
- `../MOBILE.md`
- `../GO_AI_RUNTIME.md`
- `../CHAT_EXPERIENCE.md`
- `../DISCOVER_SURFACE.md`
- `../UX_SURFACES.md`
- `../UX_SURFACES.md`

---

## 2. State Labels

### Current reality

- onboarding screens exist
- main shell exists
- Discover, Chat, Library, and Profile screens exist
- title popup/detail flow exists
- chat backend streaming does not exist yet

### Target AI UX

- chat becomes Go-backed and SSE-streamed
- chat exposes visible stop/cancel behavior during active runs
- reconnect/recovery messaging becomes part of the UX
- Discover remains secondary and finite
- short rationale is the default, with expandable why-on-demand behavior
- explicit confirm cards gate allowed writes

### Later target state

- richer multi-conversation UX
- stronger title-detail depth
- more advanced memory/graph surfaces

---

## 3. Global Shell

### 3.1 Main tabs

The main authenticated shell uses 4 tabs:

1. Discover
2. Chat
3. Library
4. Profile

This is the baseline screen model for the product.

### 3.2 Product emphasis

- Chat is the primary/default emotional home
- Discover is a secondary recommendation surface
- Library is product truth for tracked viewing
- Profile is account/provider/memory visibility
- title detail is a handoff surface, not a destination that competes with chat

### 3.3 Global chrome

The shell should stay minimal:

- dark-first, cinematic presentation
- lightweight top branding/status treatment
- bottom navigation that is full-width, docked, and quiet

---

## 4. Onboarding Screens

### 4.1 Start / Auth

Purpose:

- establish identity
- set tone
- move user into intent selection

Expected behavior:

- Google sign-in is the auth entry
- screen should feel guided, not form-heavy
- on success, move into content-intent gating

### 4.2 Intent Selection

The user chooses one of:

- `western_only`
- `anime_only`
- `mixed`

This choice is product-critical because it affects onboarding and provider requirements.

### 4.3 AniList Requirement Screen

Show this only when needed.

Required behavior:

- `western_only` users do **not** hit this as a blocker
- `anime_only` and `mixed` users do hit this before anime-enabled quiz/home access
- success returns user to the right continuation point

Provider auth should be described as a generic auth handoff rather than a hard promise of full in-app WebView.

### 4.4 Quiz / Taste Seeding

Purpose:

- establish useful cold-start signal fast
- feel conversational rather than survey-like

Behavior:

- Milo asks
- user answers through guided controls
- the flow should reflect the already-chosen content intent

### 4.5 Optional Trakt Connect

Trakt is optional and should be framed as enhancement, not a blocker.

---

## 5. Chat Tab

### 5.1 Role

Chat is Milo's home surface.

The screen should feel like:

- one primary ongoing conversation first
- recommendation dialogue, not command execution
- the place where title context and Discover handoffs resolve

### 5.2 Current reality

Current chat UX is a placeholder shell with fake/local behavior.

What is already directionally true:

- user messages appear inline
- assistant messages can show inline recommendation cards
- graph-style snippets can be rendered inline
- these graph-style snippets are UI artifacts today and do not imply a live graph retrieval runtime
- short rationale is preferred by default, with expandable why-on-demand behavior

### 5.3 Target behavior

When real chat ships:

- user sends a message
- user bubble appears immediately
- assistant response streams progressively
- recommendation cards and similar artifacts appear inline
- active run shows visible stop/cancel control
- new user message interrupts and replaces the prior active run
- explicit confirm cards handle approved writes

### 5.4 Primary thread stance

For MVP/Phase 1, the chat UX should be documented as a primary ongoing thread experience, not as a fully mature multi-thread conversation manager.

If conversation history/list UI comes later, document it as later-target behavior.

### 5.5 Visible chat states

| State | UX expectation |
|---|---|
| Idle | Composer ready, latest durable messages visible |
| Sending | User message visible immediately |
| Waiting | Lightweight assistant loading state |
| Streaming | Text grows progressively, stop button visible |
| Reconnecting | Inline reconnect/recover banner or status |
| Failed | Trustworthy error state with retry or recovery path |

### 5.6 Stop control

During active streaming, chat should show a visible stop control.

This is separate from sending a new message. Both may exist:

- stop current run
- send a new message that supersedes the old run

### 5.7 Reconnect and resume

User-facing promise is best-effort resume, not guaranteed perfect replay.

UX rules:

- show when stream is interrupted
- attempt recovery
- if full replay is unavailable, recover clean durable state rather than pretending the interruption never happened

### 5.8 Chat components

### User message bubble

- right-aligned
- concise and readable
- immediate after send

### Assistant message bubble

- left-aligned
- supports text plus inline artifacts
- should remain calm and readable during streaming

### Recommendation card

Must include:

- title
- basic metadata
- short rationale

### Confirm card

Used for explicit approved writes.

Must include:

- action summary
- affected title or preference
- confirm / cancel affordance

### Graph/relationship snippet

May appear inline when grounded context exists.

Treat this as optional and later stronger, not as something that must always appear.

### Composer

The chat composer stays visible on the Chat tab and docks above the global bottom nav.

Should support:

- free text input
- send action
- visible disabled/enabled states
- stop control during active run
- rounded-rectangle input inside a full-width bar
- safe-area padding so the bar clears the home indicator and keyboard

---

## 6. Discover Tab

### 6.1 Role

Discover is a bounded secondary surface.

It should feel like:

- Milo proactively surfacing ideas
- finite curation, not infinite feed addiction design
- a surface that hands off naturally into chat

### 6.2 Current reality

Discover is a real implemented surface with backend data.

Current behavior is deterministic baseline behavior rather than live AI rerank/narration.

### 6.3 Content shape

Discover should present:

- a finite set of sections or recommendation groups
- rationale-bearing title cards
- easy entry into title detail or Ask Milo handoff
- the same recommendation brain as Chat, with presentation differences only

### 6.4 Search stance

Search should be documented as secondary/stretch.

Current doc stance:

- search may appear as a stub or secondary affordance
- it should not be treated as the dominant organizing screen of the app

### 6.5 Empty state

If Discover is weak or unavailable for a user:

- explain that Milo is still learning
- steer naturally toward Chat
- avoid generic blank-feed placeholder language

---

## 7. Library Tab

### 7.1 Role

Library is the user's tracked watch inventory and history surface.

### 7.2 Current reality

Library is real and API-backed.

Docs should treat it as an implemented core surface, not a future concept.

### 7.3 UX expectations

- users can review tracked titles/history
- filtering is available
- title interactions can open detail surfaces
- Ask Milo handoff should remain available where useful

### 7.4 Empty state

For empty or sparse library state:

- acknowledge the lack of history plainly
- suggest importing or chatting/logging manually

---

## 8. Profile Tab

### 8.1 Role

Profile is for trust, memory visibility, and account/provider management.

### 8.2 Current reality

Profile is real and includes:

- user/account information
- provider connection state
- taste-memory related UI

### 8.3 UX expectations

- connected providers are visible
- connect/disconnect flows are accessible
- memory/preference summaries are visible enough to support trust
- sign-out/account actions exist but should not dominate the screen

---

## 9. Title Detail Flow

### 9.1 Current reality

Title detail exists as popup/detail presentation with Ask Milo handoff.

### 9.2 Target expectations

Title detail should prioritize:

- key metadata
- short synopsis/context
- user actions like Ask Milo or list/history actions

### 9.3 Later-target depth

Richer sections can remain later-target behavior, including:

- expanded graph context
- deeper cast/crew treatment
- related titles exploration

Keep them in docs only as clearly marked later enhancements, not near-term guarantees.

---

## 10. Provider Connection UX

Provider connection may occur from:

- onboarding flow
- Profile

UX rules:

- make connection purpose clear
- return user to the correct flow afterward
- show clear success/error state
- if no history is found, acknowledge it cleanly and continue

---

## 11. Empty And Loading States

### 11.1 Empty-state rule

Milo should still feel present.

Avoid generic empty placeholders like:

- “No data found”
- “Nothing here yet”

Prefer guided product language tied to the surface.

### 11.2 Loading-state rule

Loading should preserve layout trust.

Guidelines:

- use stable placeholders/skeletons where helpful
- keep prior content visible when safe
- distinguish waiting for network from active streaming in chat

### 11.3 Streaming-state rule

Chat-specific loading is different from generic loading.

Needed distinctions:

- waiting for first assistant response
- actively streaming
- reconnecting/recovering
- stopped/canceled

---

## 12. Navigation Flows

### 12.1 Launch flow

1. App opens
2. Auth state checked
3. If needed, user signs in
4. Content intent and onboarding gates apply
5. User lands in main 4-tab shell
6. Chat remains the primary home context

### 12.2 Discover to chat

1. User taps title or Ask Milo from Discover
2. Title context carries into chat
3. Conversation continues there

### 12.3 Library to title detail

1. User taps tracked title
2. Title detail opens
3. User can inspect or hand off into Chat

### 12.4 Profile to provider connection

1. User taps provider action
2. Auth handoff occurs
3. Callback returns
4. Profile reflects new provider state

---

## 13. What This Doc Should Not Overclaim

Do not document as if already settled or shipped:

- rich multi-conversation management UX
- guaranteed exact stream replay after every disconnect
- deep offline-first message queueing
- full search-centric product structure
- rich title-detail exploration as Phase 1 certainty

---

## 14. Final Stance

Milo's screen model is now:

- a real 4-tab shell
- a real onboarding/provider flow with intent gating
- a real Discover/Library/Profile baseline
- a placeholder Chat surface moving toward run-aware SSE streaming

The screen docs should reflect that honestly while still leaving room for richer later behavior.

---

*If this doc conflicts with implemented route/shell behavior, trust `app/lib/app/router.dart`, `app/lib/app/shell/main_shell.dart`, and the current feature screen implementations first.*
