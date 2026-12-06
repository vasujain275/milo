# Milo — Chat Experience

**Version:** 1.0  
**Status:** Historical pre-SIMKL design
**Last Updated:** April 2026

This is a historical design document; current saved-thread preference writes require confirmation when Taste memory is enabled. See the [conversation API](../api/docs/conversation.md) and [taste-preferences API](../api/docs/taste_preferences.md).

---

## 1. Purpose

This document defines the target chat experience.

It focuses on the real product behavior: one primary thread, grounded recommendations, short rationale, explicit write confirmations where needed, and streamed responses.

Current repo reality:

- app chat uses a custom Milo chat shell (no `flutter_chat_ui` / `flutter_chat_types`)
- backend chat routes are live for messages, runs, stop, and confirm/cancel actions
- SSE is run-aware and typed (`run.status`, `message.delta`, `message.completed`, `run.error`)
- persistence includes primary-thread messages plus durable pending confirm actions

Related docs:

- `MILO.md`
- `ARCHITECTURE.md`
- `GO_AI_RUNTIME.md`
- `DISCOVER_SURFACE.md`
- `MEMORY_AND_RETRIEVAL.md`
- `UX_SURFACES.md`
- `screens/SCREENS.md`

---

## 2. Chat Principles

- Chat is the home surface
- One primary thread first
- Quality-first latency
- Grounded over clever
- Short rationale by default
- Expandable why on demand
- Explicit confirm cards for product actions that require confirmation
- Saved-thread taste statements use the current Taste Memory consent and confirmation flow
- A reaction to one exactly resolved discussion title stays in that thread and does not create a general taste preference
- Inferred memory writes are proposal-first and require confirmation
- Profile/Settings is the primary memory visibility/edit/delete surface; chat cards are secondary
- structured handoff payloads should include only the minimum required fields, not the full API schema
- minimum structured handoff fields should usually include source surface, user prompt, current title or unified title id when relevant, source context ids when relevant (discover/feed/section/card or library/title context), and any user-visible rationale/context carried from the source surface

---

## 3. Core Behavior

Chat should support:

- ask for recommendations
- refine with follow-ups
- ask about specific titles
- continue from Discover, Title, or Library context
- handle explicit approved writes
- stream assistant text progressively
- for MVP, title cards and confirm cards render only after assistant completion

Chat should not pretend to be a general autonomous workspace.

For current conversation API behavior, assistant reply copy is fixed by the server. The model can choose only from eligible supplied title or action keys; the server supplies card details, reasons, and confirmation copy. Invalid model output returns a fixed general reply with no cards or action offer. Typed title discussions use a separate fixed response based on resolved title and available viewing evidence. A `spoilers_allowed` choice applies only to that title discussion turn; it does not authorize general model-generated plot text. No plot-text source is currently approved.

In an exactly resolved typed title discussion, a narrow first-person reaction such as “I liked this episode” gets a short, fixed, plot-free reflection and at most one question. It stays local to the title and does not create a Taste Memory preference. The Conversation options let the user target the next message to a movie, show, or anime with an optional exact title and release year; shows can include season/episode coordinates, while anime uses an absolute episode number. A year or episode coordinate requires a title. Spoiler permission is off by default, available only with a title, applies to the next message, and resets after sending or editing the discussion target. Earlier-message sharing and SIMKL-library sharing remain separate choices. A supported general taste statement can create a proposal only when Taste Memory is enabled; it becomes durable only after the user confirms it. Confirmed explicit statements use `user_explicit`, corrections use `user_correction`, and inferred statements use `confirmed_inference`. The existing proposal card shows the proposed change (including Before/After for corrections) and offers save or dismiss actions. Retrying a saved turn resends its original draft and turn ID.

When local/catalog/provider tools are insufficient, the runtime should use `web_search` (Tavily-backed) for current, external, or uncertain facts before finalizing answers.

---

## 4. Runtime Model

### Single primary thread

Assume one main ongoing conversation.

### Run-aware streaming

Each assistant response is a run with status changes like:

- queued
- running
- streaming
- stopped
- completed
- failed

### User interruption

A new user message may supersede the active run.

### Stop control

Visible stop control is required during active streaming.

---

## 5. Confirmed Writes

Writes that change durable memory or product state follow different paths:

- supported saved-thread preference statements use a proposal and require Taste Memory consent plus separate confirmation
- a title-specific viewing reaction remains conversation context and does not create durable memory
- inferred memory writes stream inline memory proposal cards and must be approved before commit
- other product actions, like watchlist or hide/block changes, still use explicit confirmation

Supported write types:

- watchlist add/remove
- watched / progress updates
- taste preference updates
- hide / block

The model may propose the action, but the user must confirm before commit when confirmation is required.

---

## 6. Recommendation Output

Chat responses should usually include:

- a concise answer
- a short rationale
- cards when useful

If the user asks why, expand the explanation instead of bloating the default reply.

---

## 7. Context And Handoff

Chat can start from structured handoff context coming from:

- Discover
- Title detail
- Library

The handoff should include minimum structured context to avoid re-asking obvious questions.

Short-term continuity relies on recent turns, session summaries, and targeted current-thread lookup only. When users ask what happened earlier in the same chat, Milo uses the bounded session state, not global transcript retrieval.

---

## 8. What Chat Should Not Do In Phase 1

- no supervisor loop
- no multi-agent collaboration
- no planner/executor split
- no free-form tool autonomy
- no global raw transcript retrieval or semantic retrieval as primary memory input
- no promise of perfect replay

---

## 9. Cross-Links

Screen-level UX details live in `UX_SURFACES.md` and `screens/SCREENS.md`.

If a UX detail is already documented in a screen implementation doc, link there instead of duplicating it here.
