# Milo — UX Surfaces

**Version:** 1.0  
**Status:** Target UX map aligned to current screen docs  
**Last Updated:** April 2026

---

## 1. Purpose

This document is the UX index for Milo's AI-facing surfaces.

It intentionally points to existing screen docs instead of duplicating them.

Related docs:

- `MILO.md`
- `ARCHITECTURE.md`
- `GO_AI_RUNTIME.md`
- `CHAT_EXPERIENCE.md`
- `DISCOVER_SURFACE.md`
- `MEMORY_AND_RETRIEVAL.md`
- `screens/SCREENS.md`

---

## 2. UX Rules That Span Surfaces

- Chat is the home surface
- Discover is bounded and secondary
- Library is product truth for tracked titles
- Profile is provider and memory visibility
- Short rationale by default
- Expandable why on demand
- Explicit confirm cards for writes
- Structured handoff from Discover, Title, and Library into chat
- structured handoff payloads should stay minimum-required-field only

---

## 3. Screen Doc Index

Use the existing screen docs for details:

- `screens/SCREENS.md` — master screen spec
- `screens/implementations/00-layout/README.md` — shell/layout notes
- `screens/implementations/01-onboarding/README.md` — onboarding flow
- `screens/implementations/02-home/README.md` — Discover/Chat/Library/Profile cluster
- `screens/implementations/03-search/README.md` — search-related surfaces
- `screens/implementations/04-settings/README.md` — settings surface

---

## 4. How To Use This Doc

Use this doc when you need the product-level UX contract for AI surfaces.

Use `screens/SCREENS.md` when you need behavior by screen.

Use the implementation docs when you need the current on-device UI shape.

---

## 5. Surface Map

| Surface | Role | Primary doc |
|---|---|---|
| Chat | Home, conversation, confirm cards | `CHAT_EXPERIENCE.md` |
| Discover | Bounded recommendation surface | `DISCOVER_SURFACE.md` |
| Library | Product truth for watch state | `screens/SCREENS.md` |
| Profile | Provider and memory visibility | `screens/SCREENS.md` |
| Title detail | Handoff surface | `screens/SCREENS.md` |

---

## 6. Non-Goals

- do not duplicate full screen specs here
- do not invent new navigation systems here
- do not over-specify component implementation details
- do not create a second source of truth for screen behavior

---

## 7. Consistency Rule

If this doc conflicts with `screens/SCREENS.md`, the screen spec wins for UI behavior, while the AI docs win for runtime assumptions.
