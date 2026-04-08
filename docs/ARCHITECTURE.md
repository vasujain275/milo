# Milo — System Architecture

**Version:** 0.2
**Status:** Current implementation + near-term target
**Last Updated:** April 2026

---

## Overview

Milo is currently a mobile-first app with:

- a Flutter client in `app/`
- a Go API in `api/`
- PostgreSQL as the primary store
- Redis for cache/readiness/supporting async infrastructure
- provider integrations for Google auth, AniList, TMDB, and Trakt

Important reality check:

- the Go API and Flutter app are implemented now
- the Python AI service described in older architecture drafts is not yet present in this repo
- SSE chat streaming, vector memory, graph memory, and Drift-backed offline persistence are still planned, not live in code today

---

## Current System Shape

```text
Flutter App
  -> Go API (chi)
    -> PostgreSQL
    -> Redis
    -> AniList / TMDB / Trakt / Google
```

### App

Implemented stack:

- Flutter
- Riverpod
- `go_router`
- Dio
- Freezed / JSON codegen

Implemented app areas:

- auth bootstrap and route gating
- onboarding flow
- AniList connect
- Trakt connect
- library/watch history UI
- profile/taste memory UI
- chat UI shell with fake repository

Not yet implemented end-to-end:

- real chat backend integration
- SSE client flow
- Drift-backed local persistence
- real discover experience beyond placeholder UI

### API

Implemented stack:

- Go
- chi router
- pgx
- sqlc
- goose
- Redis

Implemented API modules:

- `auth`
- `providers`
- `entities`
- `watchhistory`
- `onboarding`
- `metadata`
- `profile`

Not yet implemented end-to-end:

- chat routes
- SSE streaming routes
- real Redis Streams worker implementation

---

## Repository Layout

### App

Important paths:

- `app/lib/app/router.dart` — route gating and shell
- `app/lib/app/providers.dart` — Riverpod graph
- `app/lib/core/api/` — API clients
- `app/lib/features/onboarding/`
- `app/lib/features/chat/`
- `app/lib/features/library/`
- `app/lib/features/profile/`

### API

Important paths:

- `api/cmd/main.go` — process bootstrap and dependency wiring
- `api/cmd/api.go` — HTTP routes
- `api/internal/adapters/postgres/` — SQLC + migrations
- `api/internal/auth/`
- `api/internal/providers/`
- `api/internal/entities/`
- `api/internal/watchhistory/`
- `api/internal/onboarding/`
- `api/internal/metadata/`
- `api/internal/profile/`

---

## Runtime Boundaries

### Mobile Client Responsibilities

- Google sign-in
- auth token storage and refresh
- onboarding and provider connect UX
- library/profile rendering
- chat UI shell
- route gating based on auth + onboarding + provider state

### Go API Responsibilities

- Google auth verification
- JWT/session lifecycle
- provider OAuth flows
- title creation and provider-ID resolution
- local-first watch history writes/reads
- onboarding answer capture and preference derivation
- metadata caching and provider fetches
- profile aggregation

### External Providers

- Google: identity
- AniList: canonical anime metadata + anime account link/history import
- TMDB: canonical western movie/TV metadata
- Trakt: optional western history import and mapping support

---

## API Surface

Current route groups in `api/cmd/api.go`:

### Public / health

- `GET /health`
- `GET /ready`
- `GET /api/v1/health`

### Auth

- `POST /api/v1/auth/google`
- `POST /api/v1/auth/refresh`
- protected:
  - `POST /logout`
  - `POST /logout-all`
  - `GET /sessions`
  - `POST /sessions/{id}/revoke`

### Providers

- protected `GET /api/v1/providers/`
- `GET /{provider}/auth`
- `POST /{provider}/callback`
- `DELETE /{provider}`
- `GET /{provider}/token`
- `POST /{provider}/refresh`

### Titles / entities

- protected `GET /api/v1/titles/search`
- `GET /{id}`
- `POST /`
- `GET /provider/{provider}/{provider_id}`

### Watch history

- protected `POST /api/v1/watch/log`
- `GET /history`
- `GET /history/{title_id}`
- `PUT /history/{title_id}`
- `DELETE /history/{title_id}`
- `POST /import/{provider}`

### Onboarding

- protected `GET /api/v1/onboarding/status`
- `PUT /nickname`
- `PUT /intent`
- `GET /quiz/questions`
- `GET /quiz/content/{genre}`
- `POST /quiz/submit`

### Metadata

- protected `GET /api/v1/metadata/{provider}/{id}`
- for TMDB, `title_type` can be supplied explicitly; if omitted, the backend preserves compatibility by trying movie first, then TV

### Profile

- protected `GET /api/v1/profile`

---

## Data Architecture

### PostgreSQL

Primary structured store for:

- auth/session state
- provider tokens and OAuth state
- conversations/messages schema groundwork
- unified title identity
- type-aware provider ID mappings
- local-first watch history
- onboarding answers and preferences
- bounded provider metadata cache

Schema source of truth:

- `api/internal/adapters/postgres/migrations/00001_initial_schema.sql`

### Redis

Used today for:

- readiness dependency
- metadata cache warming / hot reads
- AniList/TMDB client-side cache wrappers

Not fully used yet for:

- durable background job processing
- real streaming buffers

### Metadata Layer

Milo uses a three-tier metadata flow:

1. Redis
2. PostgreSQL `title_metadata_cache`
3. provider fetch

Important implementation detail:

- cache identity is `(provider, provider_id, title_type)`
- metadata cache uses provider-native type vocabulary: `movie | tv | anime`
- `unified_titles` uses Milo's canonical type vocabulary: `movie | series | anime`

This split avoids TMDB movie/TV ID collisions while still keeping the app-facing canonical model clean.

---

## Entity Resolution

Milo resolves media identity in two layers:

### Canonical entity layer

- `unified_titles`
- `title_provider_ids`

### Provider-native metadata layer

- `title_metadata_cache`

Important design rules:

- AniList anime is canonical for anime metadata
- TMDB is canonical for western movie/TV metadata
- Trakt is mainly a history import and mapping source, not the canonical metadata source
- provider ID mappings are type-aware: `(provider, provider_id, title_type)`

Current behavior on provider ID lookup:

- existing mapping lookup is type-aware
- TMDB lookups accept `series`, `tv`, or `tv_show` at the API edge and normalize internally
- cache misses can bootstrap new unified titles from AniList or TMDB by provider ID

---

## Watch History Model

Milo is explicitly local-first.

Important consequences:

- one row per `(user_id, unified_title_id)`
- providers do not own separate watch rows
- `source` captures how the row was created
- provider sync timestamps exist for future export/write-back flows

Current source values:

- `manual_chat`
- `manual_ui`
- `import_trakt`
- `import_anilist`
- `import_mal`

Current write/read path:

- backend writes watch history through SQLC queries in `watch_history.sql`
- app library screen reads `/api/v1/watch/history`

---

## Onboarding Architecture

Onboarding is real persisted backend state, not temporary UI-only flow state.

State lives in:

- `users.content_intent`
- `users.nickname`
- `users.onboarding_completed_at`
- `taste_quiz_responses`
- derived `user_preferences`

Current onboarding policy:

- `western_only` can proceed with no provider
- `anime_only` and `mixed` require AniList before anime-enabled onboarding finishes
- Trakt is optional and post-onboarding

---

## Security And Auth

Current auth model:

- Google sign-in for identity
- short-lived access token + refresh token rotation
- session rows validated server-side
- encrypted provider tokens at rest

Important tables:

- `users`
- `sessions`
- `refresh_tokens`
- `provider_tokens`
- `oauth_states`

---

## What Is Planned But Not In The Repo Yet

These were described in earlier architecture drafts, but are not implemented in this codebase today:

- Python AI service (`FastAPI` / `PocketFlow`)
- SSE chat streaming end-to-end
- Qdrant integration in runtime code
- FalkorDB integration in runtime code
- Mem0 integration in runtime code
- Drift-backed offline persistence in app code
- real Redis Streams workers

Keep those as target architecture, not current implementation assumptions.

---

## Practical Read Order

If you want to understand the implemented system quickly:

1. `MILO.md`
2. `api/cmd/main.go`
3. `api/cmd/api.go`
4. `api/internal/adapters/postgres/migrations/00001_initial_schema.sql`
5. `api/internal/entities/`
6. `api/internal/watchhistory/`
7. `api/internal/onboarding/`
8. `api/internal/metadata/`
9. `app/lib/app/router.dart`
10. `app/lib/app/providers.dart`

---

This document intentionally distinguishes between current implementation and planned architecture so it can stay useful while the codebase is still moving.
