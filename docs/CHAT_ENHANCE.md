# Milo — Chat Enhancement Plan

**Status:** Historical pre-SIMKL design
**Scope:** first-class chat vertical slice  
**Base docs:** `MILO.md`, `docs/ARCHITECTURE.md`, `docs/CHAT_EXPERIENCE.md`  
**Decision date:** 2026-05-06

This is a historical design document; current saved-thread preference writes require confirmation when Taste memory is enabled. See the [conversation API](../api/docs/conversation.md) and [taste-preferences API](../api/docs/taste_preferences.md).

---

## 1. Goal

Make Milo chat feel like the primary product surface, not a fake/local placeholder.

The first release should deliver one polished vertical slice:

- real backend-owned chat runtime
- SSE streaming responses
- stop / interrupt active runs
- persistent single primary thread
- `flutter_chat_ui` frontend foundation
- typed message parts
- inline movie / series cards after assistant answers
- explicit confirm cards for durable writes
- Discover / Title handoff into chat
- explicit preferences + compact summaries for MVP continuity

Non-goal: build every advanced chat feature now.

---

## 2. Locked Decisions

### UI foundation

Use [`flutter_chat_ui`](https://pub.dev/packages/flutter_chat_ui) as the chat UI base.

Reason:

- open-source
- active enough for production use
- backend-agnostic
- supports custom builders / custom message types
- good fit for movie / series cards
- does not force Stream backend or vendor-owned chat state

Avoid for MVP:

- `stream_chat_flutter` because it couples Milo to Stream backend
- `chatview` because it is faster but less proven for deep custom UX
- `dash_chat_2` because maintenance signal is weaker

### Cards

Movie / series cards render as inline compact cards after assistant answer completion.

Cards show:

- poster
- title
- year
- media type
- quick reason

Tap behavior:

- navigate to existing Title detail surface

Card source:

- backend uses Milo catalog first
- if missing, backend resolves via provider metadata
- fetched metadata is written back to Milo catalog
- UI never trusts LLM-generated card data as product truth

### Streaming

Use SSE for assistant run events.

Use HTTP endpoints for:

- send message
- stop run
- confirm action
- cancel action

Cards appear after response completion, not during token streaming.

### MVP memory

Use only:

- explicit preferences
- direct corrections
- compact summaries

Do not infer durable long-term memory automatically in MVP.

### Confirm cards

Include confirm cards now for durable product writes.

Required for:

- watchlist add / remove
- watched / progress updates
- hide / block

Explicit clear preference / correction writes may persist directly if unambiguous, matching `docs/CHAT_EXPERIENCE.md`.

---

## 3. Product Experience Target

A good first-class chat turn should feel like this:

1. User asks for a recommendation.
2. User message appears immediately.
3. Assistant response starts streaming quickly.
4. Assistant gives concise rationale.
5. When complete, compact title cards appear below the answer.
6. User taps a card to open Title detail.
7. If user asks to add a title to watchlist, Milo shows a confirm card.
8. User confirms.
9. Backend performs durable write.
10. Chat reflects the confirmed result.

---

## 4. Typed Chat Contract

Do not parse prose to find product actions or title cards.

Current repo reality:

- Slice 1 freezes the typed MVP contract below; later slices adapt code to it

### Transport

- request: `POST /api/v1/chat/messages`
- SSE: `GET /api/v1/chat/runs/{runId}/events`
- auth: Milo auth required
- request body: `message` is required; `conversation_id` is optional
- response: `text/event-stream`

### SSE event names

Typed MVP events:

- `run.status`
- `message.delta`
- `message.completed`
- `run.error`

Legacy events currently in repo and to be replaced/adapted:

- `delta` → `message.delta`
- `recommendation_card` → `message.completed` with a `title_cards` part
- `memory_proposal_card` → no MVP client contract; later memory work should use a typed confirm-action flow, not prose parsing
- `done` → `run.status` with `completed`
- `error` → `run.error` plus terminal `run.status` with `failed`

### Run lifecycle

Statuses:

```text
queued
running
streaming
stopped
completed
failed
```

Rules:

- `queued` when the run is accepted
- `running` when assistant work begins
- `streaming` after the first text delta is emitted
- `completed` only after the final assistant message is fully sent
- `stopped` when the user interrupts or a newer turn supersedes the run
- `failed` on terminal error
- a successful run emits zero or more `message.delta` events, then exactly one `message.completed`, then a terminal `run.status=completed`
- stopped or failed runs do not emit later deltas for that run

### Message parts

`message.completed.data.parts` is an ordered array of typed parts:

- `text`
- `title_cards`
- `confirm_action`

`message.delta` only carries text for the current assistant text part.

#### Text part

```json
{
  "type": "text",
  "text": "You might like these because they match your slower-burn sci-fi taste."
}
```

#### Title cards part

```json
{
  "type": "title_cards",
  "items": [
    {
      "title_id": "uuid",
      "media_type": "anime",
      "title": "Planetes",
      "year": 2003,
      "poster_url": "https://...",
      "quick_reason": "Grounded workplace sci-fi with mature pacing.",
      "provider_ids": {
        "anilist": "329"
      }
    }
  ]
}
```

#### Confirm action part

```json
{
  "type": "confirm_action",
  "action_id": "uuid",
  "kind": "watchlist_add",
  "title_id": "uuid",
  "label": "Add Planetes to your watchlist?",
  "confirm_text": "Add",
  "cancel_text": "Cancel"
}
```

### Title-card resolution rules

- backend resolves title references to canonical Milo titles before emitting cards
- resolve in the Milo catalog first; if missing, hydrate from provider metadata and write back to the catalog
- emit only resolved canonical cards
- if a title cannot be resolved, omit the card instead of trusting LLM text or raw provider IDs
- for MVP, cards appear only after `message.completed`

### Confirm-action lifecycle

- confirm cards represent pending durable product writes
- frontend renders confirm/cancel UI from the typed `confirm_action` part
- backend stores a pending action keyed by `actionId`
- `POST /api/v1/chat/actions/{actionId}/confirm` commits once and returns the resulting state
- `POST /api/v1/chat/actions/{actionId}/cancel` dismisses the action
- confirm/cancel are idempotent; repeated calls return current state
- MVP product writes using this flow: watchlist add/remove, watched/progress update, hide/block
- explicit preference/correction writes may persist directly when unambiguous

---

## 5. Small Implementation Slices

Each slice should be independently reviewable. Do not mix backend runtime, UI polish, card rendering, and memory in one large change.

### Slice 1 — Chat contract document

**Goal:** freeze the MVP wire contract before code changes.

**Scope:** docs only.

**Allowed files / areas:**

- `docs/CHAT_ENHANCE.md`
- `docs/CHAT_EXPERIENCE.md` if needed for experience alignment
- `docs/API_IMPLEMENTATION.md` if needed for current-reality notes

**Work:**

- formalize the typed SSE event names
- formalize the message part schema
- formalize the run lifecycle and terminal states
- define confirm-action lifecycle and endpoints
- define title-card resolution rules
- call out legacy `/chat/stream` event names that must be adapted
- clean backend route skeleton now uses `/api/v1/chat/messages` and `/api/v1/chat/runs/{runId}/events`

**Acceptance:**

- frontend and backend implement against one contract
- no prose parsing is needed for cards or actions
- cards appear only after assistant completion in MVP
- legacy events are explicitly mapped to the typed MVP contract

---

### Slice 2 — Backend chat route skeleton

**Goal:** create real API entry points without full AI intelligence yet.

**Scope:** Go API routing and handler shell.

**Allowed files / areas:**

- `api/cmd/api.go`
- new `api/internal/chat/` package
- API route docs if needed

**Work:**

- add authenticated chat routes
- add send-message endpoint
- add SSE stream endpoint
- add stop-run endpoint
- add confirm-action endpoint stub
- return typed placeholder events from backend

**Acceptance:**

- app can connect to backend chat routes
- routes are auth-protected like other user data routes
- typed event shape matches Slice 1
- no fake local-only app repository needed for happy path once wired

---

### Slice 3 — Backend persistence model

**Goal:** store one primary thread, messages, runs, and message parts.

**Scope:** database schema + repository layer.

**Allowed files / areas:**

- `api/internal/adapters/postgres/`
- migrations
- SQLC queries
- `api/internal/chat/`
- `docs/SCHEMA.md` if needed

**Work:**

- create primary thread per user
- persist user messages
- persist assistant messages
- persist run status
- persist typed message parts JSON
- support loading recent thread state

**Acceptance:**

- chat survives app restart
- run status is durable
- message parts can be reconstructed for UI
- migration is reversible or safe

---

### Slice 4 — Backend SSE runtime MVP

**Goal:** implement real run-aware streaming mechanics.

**Scope:** streaming transport and cancellation semantics.

**Allowed files / areas:**

- `api/internal/chat/`
- route wiring if needed

**Work:**

- send `run.status` events
- stream `message.delta` text
- send `message.completed`
- handle `stop` as best-effort cancellation
- mark interrupted runs as `stopped`
- new user message supersedes active run

**Acceptance:**

- client receives progressive text
- stop button stops active run
- active run cannot keep writing after superseded
- failure produces typed error state

---

### Slice 5 — Frontend `flutter_chat_ui` foundation

**Goal:** replace rough/fake chat UI with production-ready chat foundation.

**Scope:** Flutter chat UI shell only.

**Allowed files / areas:**

- `app/lib/features/chat/`
- app dependencies / lockfile

**Work:**

- add `flutter_chat_ui`
- map Milo messages to chat UI messages
- render user and assistant bubbles
- show active streaming assistant bubble
- show send and stop controls
- handle loading / failed / stopped states

**Acceptance:**

- chat feels native and polished on mobile
- streaming text is visible as it arrives
- stop control is visible only during active run
- existing bottom-tab shell remains unchanged

---

### Slice 6 — Frontend backend integration

**Goal:** connect Flutter chat to real backend routes.

**Scope:** app chat data layer.

**Allowed files / areas:**

- `app/lib/features/chat/`
- shared API client if needed

**Work:**

- implement send-message call
- implement SSE client subscription
- implement stop-run call
- load persisted primary thread
- remove or bypass fake local repository for normal use

**Acceptance:**

- real backend messages appear in chat
- app restart loads thread history
- network failure shows recoverable UI state
- fake repository is not used for production path

---

### Slice 7 — Title reference resolution backend

**Goal:** backend returns trustworthy title cards.

**Scope:** title-card generation and metadata lookup.

**Allowed files / areas:**

- `api/internal/chat/`
- `api/internal/metadata/`
- `api/internal/entities/`
- provider adapters if needed

**Work:**

- accept structured title references from AI/runtime layer
- resolve against Milo catalog first
- fetch missing AniList / TMDb metadata when needed
- write fetched title metadata back to catalog
- attach `title_cards` message part after completion

**Acceptance:**

- title cards use canonical Milo title IDs
- no client provider fetching
- no LLM-supplied poster/title IDs trusted directly
- missing metadata degrades gracefully

---

### Slice 8 — Frontend title cards

**Goal:** render compact title cards in chat.

**Scope:** UI custom message part renderer.

**Allowed files / areas:**

- `app/lib/features/chat/`
- existing title navigation helpers if needed

**Work:**

- render horizontal compact card rail below assistant text
- show poster/title/year/type/quick reason
- support loading/fallback poster state
- tap navigates to Title detail

**Acceptance:**

- cards are visually polished and not too tall
- multiple cards scroll horizontally
- card tap opens Title detail
- accessibility labels describe title and reason

---

### Slice 9 — Confirm cards backend

**Goal:** support explicit durable write confirmation.

**Scope:** action proposal + mutation flow.

**Allowed files / areas:**

- `api/internal/chat/`
- watchlist/watch-history modules as needed

**Work:**

- create confirm-action proposal
- persist pending action
- confirm endpoint validates ownership/session/action state
- execute durable write after confirm
- cancel endpoint or cancel behavior marks action dismissed

**Acceptance:**

- watchlist/watched writes require explicit confirm card
- stale or duplicate confirms are safe
- confirm result appears in chat state
- action cannot mutate another user data

---

### Slice 10 — Frontend confirm cards

**Goal:** render and handle confirm-action parts.

**Scope:** chat UI custom part + API calls.

**Allowed files / areas:**

- `app/lib/features/chat/`
- shared API client if needed

**Work:**

- render confirm card below assistant text
- show confirm/cancel buttons
- call confirm endpoint
- call cancel/dismiss endpoint or update local state if backend supports it
- show confirmed / cancelled / failed states

**Acceptance:**

- user can confirm watchlist/watched action from chat
- user can cancel without mutation
- confirmed state is visually clear
- retry/error state is clear

---

### Slice 11 — Discover / Title handoff into chat

**Goal:** make other surfaces feed structured context into chat.

**Scope:** app navigation + backend context payload.

**Allowed files / areas:**

- `app/lib/features/discover/`
- `app/lib/features/titles/`
- `app/lib/features/chat/`
- backend chat request payload if needed

**Work:**

- define minimal handoff payload
- pass source surface
- pass prompt/context
- pass title ID when relevant
- start chat turn with handoff context
- keep user-visible prompt clean

**Acceptance:**

- Ask Milo from Title opens chat with title context
- Discover card/section handoff opens chat with relevant context
- backend does not need full UI schema to understand handoff

---

### Slice 12 — MVP memory context

**Goal:** give chat continuity without scary inferred memory.

**Scope:** explicit prefs + compact summaries only.

**Allowed files / areas:**

- `api/internal/chat/`
- `api/internal/profile/`
- memory docs if needed

**Work:**

- load explicit preferences/direct corrections into run context
- maintain compact summary for primary thread
- update summary after completed runs
- do not auto-write inferred durable taste memory

**Acceptance:**

- chat does not feel stateless across sessions
- no raw global transcript retrieval
- inferred memory is not silently persisted
- summary is bounded and replaceable

---

### Slice 13 — Polish and hardening pass

**Goal:** make the vertical slice feel first-class.

**Scope:** UX details and reliability only.

**Allowed files / areas:**

- `app/lib/features/chat/`
- `api/internal/chat/`
- docs if behavior clarified

**Work:**

- tune empty state
- tune loading states
- tune stopped/failed messages
- ensure keyboard behavior is good
- ensure reconnection has sane UX
- add basic analytics/logging if existing pattern supports it
- run mobile manual test pass

**Acceptance:**

- no fake placeholder feel
- interruption feels intentional
- failures are understandable
- chat remains usable on flaky network

---

## 6. Suggested Build Order

Do in this order:

1. Slice 1 — Contract docs
2. Slice 2 — Backend route skeleton
3. Slice 3 — Backend persistence model
4. Slice 4 — Backend SSE runtime MVP
5. Slice 5 — Frontend `flutter_chat_ui` foundation
6. Slice 6 — Frontend backend integration
7. Slice 7 — Title reference resolution backend
8. Slice 8 — Frontend title cards
9. Slice 9 — Confirm cards backend
10. Slice 10 — Frontend confirm cards
11. Slice 11 — Discover / Title handoff
12. Slice 12 — MVP memory context
13. Slice 13 — Polish and hardening pass

Reason:

- contract first prevents frontend/backend drift
- backend stream before UI avoids fake behavior becoming product path
- cards after base chat keeps UI scope smaller
- confirm cards after title cards reuse typed parts pattern
- memory last avoids hiding runtime bugs behind context complexity

---

## 7. Explicit Deferrals

Do not include in first vertical slice:

- reactions
- attachments
- voice
- group/multi-thread chat
- advanced markdown renderer
- regenerate response
- edit sent messages
- full memory visibility/edit/delete UI
- automatic inferred durable taste memory
- global transcript semantic search
- WebSocket transport
- Stream backend integration
- client-side provider metadata fetching

---

## 8. Main Risks

### Scope creep

Confirm cards, title cards, streaming, persistence, and memory can balloon.

Mitigation:

- keep typed parts minimal
- keep card fields compact
- keep memory MVP explicit only
- do not add optional chat features

### Backend/runtime uncertainty

Real model/tool integration may not be ready when UI is ready.

Mitigation:

- backend route skeleton can stream deterministic placeholder responses first
- keep API contract stable
- replace placeholder generation behind same contract later

### Card metadata quality

LLM may mention titles unclearly or hallucinate.

Mitigation:

- only render cards with resolved canonical Milo title IDs
- use Milo catalog first
- fetch provider metadata server-side only
- text can mention uncertain titles, but cards require resolved title truth

### Mobile polish

Off-the-shelf chat UI still needs Milo-specific polish.

Mitigation:

- isolate visual pass after functional slices
- use custom builders for cards/actions
- manually test keyboard, scrolling, dark theme, and long responses

---

## 9. Open Questions For Later

Do not block MVP on these:

- Should Milo support multiple named chat threads later?
- Should title cards support availability/streaming-service badges?
- Should cards show rating or match score?
- Should memory proposals appear as chat cards in Phase 2?
- Should Discover narration share exact same message part renderer?
- Should the assistant support markdown beyond basic emphasis and links?

---

## 10. MVP Done Definition

The chat enhancement is MVP-done when:

- user can open Chat and see persistent primary thread
- user can send a message to backend
- assistant streams response over SSE
- user can stop active stream
- assistant can return compact title cards after completion
- tapping card opens Title detail
- assistant can propose watchlist/watched write as confirm card
- confirm executes durable backend mutation
- Discover and Title can hand off context into chat
- chat uses explicit prefs + compact summaries for continuity
- no production path depends on fake local chat repository
- UI feels polished on Android in dark mode
