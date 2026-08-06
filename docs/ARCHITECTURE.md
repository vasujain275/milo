# Milo — System Architecture

**Version:** 0.4  
**Status:** Current implementation reality + target AI links  
**Last Updated:** April 2026

---

## 1. Purpose

This document is Milo's reality-first architecture map.

It answers:

- what exists now
- where the repo boundaries are
- which runtime owns which responsibility
- which AI pieces are target-state rather than live code

Target AI docs:

- `GO_AI_RUNTIME.md`
- `CHAT_EXPERIENCE.md`
- `DISCOVER_SURFACE.md`
- `MEMORY_AND_RETRIEVAL.md`
- `UX_SURFACES.md`

---

## 2. Current Reality Summary

Milo currently has two live runtimes:

- Flutter app in `app/`
- Go API in `api/`

Current reality:

- app shell, onboarding, provider linking, Discover, Library, and Profile are implemented
- Chat is live end-to-end with a custom Milo chat shell (no `flutter_chat_ui` / `flutter_chat_types`)
- chat backend routes are live with run-aware SSE and durable action handling
- PostgreSQL is the canonical durable store
- Redis exists for readiness/cache/supporting infra
- pure-Go AI runtime with PocketFlow-Go orchestration and a bounded read-only tool registry is live behind the chat endpoints
- production semantic retrieval (pgvector embeddings), typed-graph-in-Postgres logic, and app-side Drift persistence are target-state, not live repo code today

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
- chat streaming exists end-to-end through typed run/message SSE events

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
- `app/lib/features/chat/` — custom Milo chat shell, typed message parts, run-aware UI state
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
- `api/internal/chat/`
- `api/internal/agent/`
- `api/internal/websearch/`

---

## 5. App Runtime Reality

### Implemented app stack

- Flutter
- Riverpod
- `go_router`
- Dio
- Freezed / JSON codegen

### Current app shell

The authenticated shell is a 4-tab layout:

1. Discover
2. Chat
3. Library
4. Profile

The shell preserves tab state and is the real baseline for docs and implementation.

### Current app feature reality

#### Implemented or materially present

- auth bootstrap and route gating
- onboarding flow with content-intent branching
- AniList connect flow
- Trakt connect flow
- Discover feed UI backed by API data
- Library/watch history UI backed by API data
- Profile UI with provider state and taste-memory surface (current baseline only)
- title popup/detail flow with Ask Milo handoff
- durable JSON offline cache fallback for Discover, Library, Profile, and title detail when network requests fail
- sign-out clears cached offline content

#### Not yet implemented end-to-end

- Drift-backed local persistence

### Chat reality

Chat is live in the app and backend:

- custom Milo chat shell (not package chat UI)
- single primary conversation thread UX
- run-aware SSE streaming (`run.status`, `message.delta`, `message.completed`, `run.error`)
- typed message parts including `text`, `title_cards`, and `confirm_action`
- durable pending actions with confirm/cancel endpoints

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

Docs should not describe a simpler legacy onboarding path that ignores content-intent gating.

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

Chat routes are live. The Go backend exposes run/message APIs and SSE events used by the app chat surface.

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
- `provider_api_cache` raw TMDb/AniList request/response snapshots
- `title_metadata_cache` normalized provider-native title projections
- conversation/message schema and a durable chat pending-actions queue (`chat_pending_actions`, `00006_chat_pending_actions.sql`) backing the live chat runtime

### App-local offline cache

The Flutter app also keeps a small durable JSON cache under application support storage via `path_provider` for:

- Discover feed snapshots
- Library watch history snapshots
- Profile snapshots
- title detail snapshots keyed by title id

That cache is read on network failure and cleared on sign-out.

Schema source of truth:

- `api/internal/adapters/postgres/migrations/00001_initial_schema.sql`
- `api/internal/adapters/postgres/migrations/00002_discover_actions.sql`
- `api/internal/adapters/postgres/migrations/00003_provider_api_cache.sql`
- `api/internal/adapters/postgres/migrations/00004_memory_foundation.sql`
- `api/internal/adapters/postgres/migrations/00005_drop_user_preferences.sql`
- `api/internal/adapters/postgres/migrations/00006_chat_pending_actions.sql`

### Redis

Currently used for:

- readiness dependency
- hot cache front for provider metadata reads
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
- provider knowledge tools are read-only, bounded, and trimmed
- provider cache flow is hot Redis -> Postgres `provider_api_cache` -> provider -> Postgres -> Redis
- `title_metadata_cache` remains the normalized title projection/cache layered on top of provider responses
- provider request JSON and cache keys must not expose secrets or OAuth tokens

This split is already important in current backend behavior and should remain stable across future AI work.

---

## 11. Discover And Chat Reality

### Discover

Discover is implemented and API-backed.

Current reality:

- app-facing Discover surface exists
- backend Discover routes exist
- current feed behavior is deterministic baseline behavior
- AI rerank/narration is not live yet
- Chat and Discover already share the same live recommendation brain: both are wired to the same `recommendation.NewFacade` over the same discover service — `cmd/main.go` for the chat agent tools, and an instance built inside discover's own feed path (`internal/discover/service.go:230`) — and the chat agent's read-only tools (`get_recommendation_feed`, `explain_recommendation`) call it

### Chat

Chat is live end-to-end:

- UI exists
- product importance is high
- backend runtime is live with run-aware SSE and durable pending actions

Both surfaces now sit on the same live recommendation brain; the maturity asymmetry has narrowed.

---

## 12. Target AI Architecture Relationship

The locked target AI shape is:

```text
Flutter App
  -> Go API (public edge, auth boundary, product truth)
       -> Go AI runtime (same deploy first, modular internals)
            -> goai model/provider abstraction (OpenAI chat, default `gpt-5.4-mini`)
            -> PocketFlow-Go bounded orchestration for bounded flows
            -> Postgres + pgvector retrieval
            -> provider APIs when needed
```

Locked target decisions live in `GO_AI_RUNTIME.md`, `CHAT_EXPERIENCE.md`, `DISCOVER_SURFACE.md`, and `MEMORY_AND_RETRIEVAL.md`.

Repo-level consequences:

- Go stays the only public edge
- no FastAPI target in the final plan
- PocketFlow-Go belongs in the Go AI runtime, not in the product backend edge
- one bounded agent with tools; no supervisor, no multi-agent system, no planner/executor split
- Postgres is canonical product truth
- pgvector in Postgres is the Phase 1 semantic retrieval layer
- candidate pools prefer Milo catalog first; live provider fetch only when weak or missing, then store back into Milo catalog
- memory writes in Phase 1 are explicit prefs/corrections direct, with inferred signals proposal-first and confirmed before persistence
- semantic retrieval scope is title facts + memory summaries, not raw transcripts
- short-term continuity uses recent turns, session summaries, and targeted current-thread lookup only
- Profile/Settings is the primary memory visibility/edit/delete surface; chat cards are secondary
- writes allowed only with explicit confirm cards for watchlist add/remove, watched/progress, taste prefs, hide/block
- short rationale by default, expandable why on demand
- structured handoff + prompt from Discover, Title, and Library into chat
- single primary thread
- quality-first latency stance
- taste-memory runtime uses dedicated memory tables centered on `memory_facts`; `user_preferences` has been dropped via cleanup migration

These are target decisions, not code-complete implementation claims.

---

## 13. What Is Planned But Not Live Yet

Not yet present as working end-to-end repo behavior:

- production semantic retrieval: embeddings are stored and a cosine-distance query exists, but no embedder is wired in production, so live retrieval ranks lexically
- typed-graph-in-Postgres runtime as a separate service/database is not part of MVP
- app-side Drift persistence and deep offline queueing

Docs should describe those as phased target architecture, not current code reality.

---

## 14. Practical Read Order

If you need to understand the repo quickly:

1. `MILO.md`
2. `docs/ARCHITECTURE.md`
3. `docs/GO_AI_RUNTIME.md`
4. `docs/CHAT_EXPERIENCE.md`
5. `docs/DISCOVER_SURFACE.md`
6. `docs/MEMORY_AND_RETRIEVAL.md`
7. `api/cmd/main.go`
8. `api/cmd/api.go`
9. `app/lib/app/router.dart`
10. `app/lib/app/providers.dart`

---

## 15. Final Stance

Use this document for what Milo is today and where ownership lives.

Use the AI docs for how Milo's chat-first internal AI runtime should be built next.

That split keeps reality and target state from collapsing into each other.

---

*If prose here conflicts with executable code, trust the code entrypoints and route wiring first: `api/cmd/main.go`, `api/cmd/api.go`, `app/lib/app/router.dart`, and `app/lib/app/providers.dart`.*
