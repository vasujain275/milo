# Milo — Chat Experience

**Version:** 1.0  
**Status:** Target state, aligned to final AI plan  
**Last Updated:** April 2026

---

## 1. Purpose

This document defines the target chat experience.

It focuses on the real product behavior: one primary thread, grounded recommendations, short rationale, explicit write confirmations, and streamed responses.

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
- Explicit confirm cards for writes
- No supervisor or multi-agent complexity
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

Chat should not pretend to be a general autonomous workspace.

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

Writes are only allowed through explicit confirm cards.

Supported write types:

- watchlist add/remove
- watched / progress updates
- taste preference updates
- hide / block

The model may propose the action, but the user must confirm before commit.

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

---

## 8. What Chat Should Not Do In Phase 1

- no supervisor loop
- no multi-agent collaboration
- no planner/executor split
- no free-form tool autonomy
- no raw transcript retrieval as primary memory input
- no promise of perfect replay

---

## 9. Cross-Links

Screen-level UX details live in `UX_SURFACES.md` and `screens/SCREENS.md`.

If a UX detail is already documented in a screen implementation doc, link there instead of duplicating it here.
