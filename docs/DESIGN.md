# Milo — Design System Overview

**Status:** Compatibility bridge for legacy design links

This document exists so older screen/implementation docs that point to `docs/DESIGN.md` still land on a useful, current entry point.

## What Milo should feel like

- **Dark-first, cinematic tone** — the interface should feel moody, premium, and calm.
- **Electric-blue accenting** — use blue as the primary signal color for focus, action, and AI emphasis.
- **Conversational / chat-first identity** — the product should read as a dialogue, not a dashboard.
- **Chrome recedes** — persistent bottom chrome should be full-width, docked, and understated; reserve soft glass/depth for modal and cinematic overlays.
- **Mobile resilience** — layouts and interactions should hold up on small screens first, then scale up gracefully.

## Design principles

- Keep the primary content area dominant.
- Prefer strong contrast, restrained surfaces, and minimal visual clutter.
- Use accent color sparingly so it stays meaningful.
- Make state changes obvious without making the UI loud.
- Preserve trust on mobile with stable layouts and readable spacing.

## Where to look next

- `docs/UX_SURFACES.md` — current top-level UX map and surface rules.
- `docs/screens/SCREENS.md` — screen-by-screen behavior and target UX.
- Relevant implementation docs when you need current on-device structure:
  - `docs/screens/implementations/00-layout/README.md`
  - `docs/screens/implementations/01-onboarding/README.md`
  - `docs/screens/implementations/02-home/README.md`
  - `docs/screens/implementations/03-search/README.md`
  - `docs/screens/implementations/04-settings/README.md`

## Compatibility note

If an older doc links here as the design target, treat this page as the stable bridge and follow the linked UX/screen docs for current behavior. This page intentionally avoids claiming implementation details that belong in the screen docs.
