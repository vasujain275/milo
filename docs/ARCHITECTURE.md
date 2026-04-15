# Milo — System Architecture

**Version:** 0.3  
**Status:** Current implementation reality + target AI links  
**Last Updated:** April 2026

---

## 1. Purpose

This document is Milo's **reality-first architecture map**.

It should answer:

- what is implemented now
- where the repo's real boundaries are
- which runtime owns which responsibility
- which planned AI pieces are target-state rather than live code

This document is intentionally not the full target AI architecture. For that, see:

- `AI_SERVICE.md`
- `AI_CHAT.md`
- `AI_DISCOVER.md`
- `AI_MEMORY.md`
- `VECTOR_PIPELINE.md`

---

## 2. Current Reality Summary

Milo currently has two live runtimes:

- Flutter app in `app/`
- Go API in `api/`

Current reality:

- app shell, onboarding, provider linking, Discover, Library, and Profile are implemented
- Chat UI exists but uses fake/local repository behavior
- chat backend routes are not live yet
- PostgreSQL is the canonical durable store
- Redis exists for readiness/cache/supporting infra
- FastAPI AI runtime, PocketFlow runtime, vector retrieval, graph retrieval, and app-side Drift persistence are not live in repo code today

---

## 3. Current System Shape

```text
Flutter App
  -> Go API (public edge)
       -> PostgreSQL
       -> Redis
       -> Google / AniList / TMDb / Trakt
```

Important reality:

- Flutter does not talk directly to an AI runtime today
- Go is the only public backend edge
- chat streaming does not exist end-to-end yet

---

## 4. Repository Layout

### App

Important paths:

- `app/lib/main.dart` — app entrypoint
- `app/lib/app/router.dart` — route gating and shell routing
- `app/lib/app/providers.dart` — top-level provider wiring
- `app/lib/app/shell/main_shell.dart` — persistent shell wrapper
- `app/lib/app/shell/milo_bottom_nav.dart` — 4-tab bottom nav
- `app/lib/features/onboarding/` — onboarding flow
- `app/lib/features/chat/` — chat UI and fake repository
- `app/lib/features/discover/` — Discover API-backed UI
- `app/lib/features/library/` — Library UI
- `app/lib/features/profile/` — Profile UI
- `app/lib/features/titles/` — title popup/detail presentation

### API

Important paths:

- `api/cmd/main.go` — bootstrap and env loading
- `api/cmd/api.go` — route wiring
- `api/internal/adapters/postgres/` — schema, SQLC output, queries
- `api/internal/auth/`
- `api/internal/providers/`
- `api/internal/entities/`
- `api/internal/watchhistory/`
- `api/internal/onboarding/`
- `api/internal/metadata/`
- `api/internal/profile/`
- `api/internal/discover/`

---

## 5. App Runtime Reality

### Implemented app stack

- Flutter
- Riverpod
- `go_router`
- Dio
- Freezed / JSON codegen

### Current app shell

The main authenticated shell is a 4-tab layout:

1. Discover
2. Chat
3. Library
4. Profile

The shell preserves tab state and is the real baseline for documentation and implementation.

### Current app feature reality

#### Implemented or materially present

- auth bootstrap and route gating
- onboarding flow with content-intent branching
- AniList connect flow
- Trakt connect flow
- Discover feed UI backed by API data
- Library/watch history UI backed by API data
- Profile UI with provider state and taste-memory surface
- title popup/detail flow with Ask Milo handoff

#### Not yet implemented end-to-end

- real chat backend integration
- SSE client/runtime
- durable chat run/event model in app state
- Drift-backed local persistence

### Chat reality

Chat is still placeholder behavior in the app:

- fake repository
- single primary conversation thread feel
- no real conversation list workflow
- recommendation cards and graph-style content are UI-level artifacts only today

---

## 6. Routing And Product Gating Reality

### Onboarding policy

Current route and gating behavior aligns with these product rules:

- `western_only` users can continue without AniList
- `anime_only` users must connect AniList before anime-enabled onboarding/home access
- `mixed` users must connect AniList before anime-enabled onboarding/home access
- Trakt is optional and post-onboarding

### Main route shape

Conceptually:

- onboarding/start routes
- intent selection
- quiz flow
- AniList connect flow when required
- home shell at `/home/*`
- shell tabs for Discover, Chat, Library, Profile

This matters because docs should not describe a simpler legacy onboarding path that ignores content-intent gating.

---

## 7. API Runtime Reality

### Implemented API stack

- Go
- chi router
- pgx
- sqlc
- goose
- Redis

### Current API modules

- auth
- providers
- entities/titles
- watch history
- onboarding
- metadata
- profile
- discover

### Chat API reality

Chat routes are not live. The Go backend does not yet expose the real chat run/event APIs described in `AI_CHAT.md`.

---

## 8. Runtime Boundaries

### Flutter app owns

- user-facing onboarding, chat, Discover, Library, and Profile UX
- auth token handling on device
- routing and tab shell state
- rendering of recommendation and title-detail surfaces

### Go API owns

- public backend edge
- Google auth verification and session lifecycle
- provider OAuth flows and encrypted provider token handling
- canonical title/entity resolution
- watch history persistence
- onboarding answers and derived preference state
- metadata fetch/caching rules
- Discover endpoints and product-state reads

### External providers own

- Google: identity
- AniList: anime metadata and anime account import
- TMDb: western movie/series metadata
- Trakt: optional western history import and mappings

---

## 9. Data Architecture Reality

### PostgreSQL

Canonical durable truth for:

- users, sessions, refresh tokens
- provider token storage and OAuth state
- onboarding answers and preferences
- unified titles and provider mappings
- watch history and related product state
- bounded metadata cache
- conversation/message schema groundwork exists, but no live chat APIs or SSE runtime are wired yet

Schema source of truth:

- `api/internal/adapters/postgres/migrations/00001_initial_schema.sql`
- `api/internal/adapters/postgres/migrations/00002_discover_actions.sql`

### Redis

Currently used for:

- readiness dependency
- hot cache / metadata support
- supporting infra around metadata clients

Not yet fully used for:

- durable streaming buffers
- real worker-driven chat runtime

---

## 10. Metadata And Entity Rules

Important current design rules:

- AniList is canonical for anime metadata
- TMDb is canonical for western movie/series metadata
- Trakt is mainly import and mapping support, not canonical metadata truth
- provider identity is type-aware to avoid TMDb movie/TV collisions
- Milo maintains its own unified title identity above provider-native identifiers

This split is already important in current backend behavior and should remain stable across future AI work.

---

## 11. Discover And Chat Reality

### Discover

Discover is not a placeholder anymore.

Current reality:

- app-facing Discover surface exists
- backend Discover routes exist
- UI is API-backed
- current feed behavior is deterministic baseline behavior; internal AI rerank/narration is not live yet
- search is not a mature standalone surface yet

### Chat

Chat is the opposite situation:

- UI exists
- product importance is high
- real backend runtime is still missing

This asymmetry is important when reading the repo. Product priority is chat-first, but implementation maturity is currently stronger in non-chat surfaces.

---

## 12. Target AI Architecture Relationship

The agreed target AI shape is:

```text
Flutter App
  -> Go API (public edge, auth boundary, product truth)
       -> Internal FastAPI AI Service
            -> PocketFlow
            -> Model providers
            -> Vector/graph layers later
```

Locked target decisions live in `AI_SERVICE.md`, but the important repo-level consequences are already clear:

- Go stays the only public edge
- FastAPI is internal only
- PocketFlow belongs in the internal AI runtime, not in the product backend edge
- app-facing streaming should be SSE first
- phase-1 tools are read-only

These are **target** decisions, not code-complete implementation claims.

---

## 13. What Is Planned But Not Live Yet

Not yet present as working end-to-end repo behavior:

- internal FastAPI AI runtime
- PocketFlow chat orchestration
- Go-owned chat run/event APIs
- SSE client/server chat streaming
- vector retrieval runtime
- graph retrieval runtime
- app-side Drift persistence and deep offline queueing

Docs should describe those as phased target architecture, not current code reality.

---

## 14. Practical Read Order

If you need to understand the repo quickly:

1. `MILO.md`
2. `docs/ARCHITECTURE.md`
3. `docs/AI_SERVICE.md`
4. `api/cmd/main.go`
5. `api/cmd/api.go`
6. `app/lib/app/router.dart`
7. `app/lib/app/providers.dart`
8. `app/lib/features/onboarding/`
9. `app/lib/features/discover/`
10. `app/lib/features/chat/`

---

## 15. Final Stance

Use this document for **what Milo is today and where ownership lives**.

Use the AI docs for **how Milo's chat-first internal AI runtime should be built next**.

That split keeps reality and target state from collapsing into each other.

---

*If prose here conflicts with executable code, trust the code entrypoints and route wiring first: `api/cmd/main.go`, `api/cmd/api.go`, `app/lib/app/router.dart`, and `app/lib/app/providers.dart`.*
