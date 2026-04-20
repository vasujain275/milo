# Milo — Discover Surface

**Version:** 1.0  
**Status:** Target state, aligned to final AI plan  
**Last Updated:** April 2026

---

## 1. Purpose

This document defines Discover as a bounded secondary surface.

Related docs:

- `MILO.md`
- `ARCHITECTURE.md`
- `GO_AI_RUNTIME.md`
- `CHAT_EXPERIENCE.md`
- `MEMORY_AND_RETRIEVAL.md`
- `UX_SURFACES.md`
- `screens/SCREENS.md`

---

## 2. Discover Role

Discover should:

- proactively surface finite recommendations
- give the user something to react to without typing first
- share the same recommendation brain as Chat
- hand off naturally into chat

Discover is not an infinite feed and not the product center.

---

## 3. Recommendation Brain

Chat and Discover use the same underlying recommendation system.

Difference:

- Chat presents it conversationally
- Discover presents it as a bounded surface

The candidate and ranking logic should be shared, not duplicated.

---

## 4. Candidate Pool Rules

- Milo catalog first
- live provider fetch only when the catalog is qualitatively weak or missing
- fetched data should be written back into Milo catalog
- candidate pool should stay finite and explainable

This keeps Discover grounded and cache-aware.

---

## 5. Ranking And Explanation

Discover should use:

- deterministic ranker first
- LLM explanation second

That means the ranking decision should remain inspectable, while the model explains why the result fits.

---

## 6. Discover Interactions

Discover should support:

- open title detail
- start chat from a title
- add/remove from watchlist through explicit confirm flows
- hide/block when allowed by product rules

Discover confirmations may happen inline in Discover for some actions, or hand off to Chat when the action flow belongs there.

---

## 7. What Discover Should Not Become

- not a standalone autonomous feed product
- not a separate brain from Chat
- not a graph-first research surface
- not a place where raw transcript memory drives ranking

---

## 8. UX Linkage

For the screen treatment, see `UX_SURFACES.md` and `screens/SCREENS.md`.
