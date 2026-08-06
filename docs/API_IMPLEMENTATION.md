# Milo — API Overview

**Version:** 0.2
**Status:** Current implementation overview
**Last Updated:** April 2026

---

## Overview

Milo's backend API is a Go service built around a small number of feature modules.

Current responsibilities:

- authenticate Milo users with Google-backed sign-in
- manage Milo sessions and refresh tokens
- connect external providers like AniList and Trakt
- resolve and store canonical media titles
- manage local-first watch history
- run onboarding and taste capture flows
- fetch and cache provider metadata
- aggregate profile data for the app

This document is intentionally high-level. The source of truth for live routes is `api/cmd/api.go`.

---

## Stack

- Go
- `chi` router
- PostgreSQL
- `pgx`
- `sqlc`
- `goose`
- Redis

The API follows a simple feature-based structure:

- `handler.go` for HTTP entrypoints
- `service.go` for business logic
- `types.go` for request/response/domain types

---

## Route Groups

### Health

- `GET /health`
- `GET /ready`
- `GET /api/v1/health`

Used for liveness/readiness checks.

### Auth

- `POST /api/v1/auth/google`
- `POST /api/v1/auth/refresh`
- protected:
  - `POST /logout`
  - `POST /logout-all`
  - `GET /sessions`
  - `POST /sessions/{id}/revoke`

This is Milo account authentication, not provider OAuth.

### Providers

- protected `GET /api/v1/providers/`
- `GET /{provider}/auth`
- `POST /{provider}/callback`
- `DELETE /{provider}`
- `GET /{provider}/token`
- `POST /{provider}/refresh`

Currently focused on AniList and Trakt.

### Titles / Entities

- protected `GET /api/v1/titles/search`
- `GET /{id}`
- `GET /{id}/detail`
- `POST /`
- `GET /provider/{provider}/{provider_id}`

This module owns canonical Milo title identity and provider-ID resolution.

### Watch History

- protected `POST /api/v1/watch/log`
- `GET /history`
- `GET /history/{title_id}`
- `PUT /history/{title_id}`
- `DELETE /history/{title_id}`
- `POST /import/{provider}`

This is the local-first watch tracking API used by the library flow.

### Watchlist

- protected `GET /api/v1/watchlist`
- `DELETE /api/v1/watchlist/{titleId}`

Per-user planned/future watch queue managed from the app.

### Onboarding

- `GET /api/v1/onboarding/posters` (public — the only onboarding route without auth)
- protected:
  - `GET /status`
  - `PUT /nickname`
  - `PUT /intent`
  - `GET /quiz/questions`
  - `GET /quiz/content/{genre}`
  - `POST /quiz/submit`

This module persists onboarding state and converts quiz answers into stored preference signals.

### Metadata

- protected `GET /api/v1/metadata/{provider}/{id}`

Used to fetch provider-backed metadata through Milo's server-side cache.

Important note:

- `provider_api_cache` stores raw TMDb/AniList request/response snapshots
- `title_metadata_cache` remains the normalized title projection/cache
- metadata cache identity is type-aware
- TMDB lookups can use `title_type`
- if `title_type` is omitted for TMDB, the backend preserves compatibility by trying movie first, then TV

### Profile

- protected `GET /api/v1/profile`
- `GET /profile/memory`
- `PATCH /profile/memory/facts/{id}`
- `DELETE /profile/memory/facts/{id}`
- `POST /profile/memory/proposals/{id}/confirm`
- `POST /profile/memory/proposals/{id}/dismiss`

`GET /profile` aggregates account, provider, onboarding, and taste data for the profile screen. The memory routes expose taste-memory read, edit, delete, and proposal confirm/dismiss.

### Discover

- protected `GET /api/v1/discover`
- `POST /api/v1/discover/actions`
- `POST /api/v1/discover/refresh`

Serves the Discover feed and records per-user card interactions (watchlist, watched, hide, block, more/less like this).

---

## Auth Pattern

The API has two auth layers:

1. **Milo auth**
   - Google sign-in
   - Milo-issued access/refresh tokens
   - server-side session tracking

2. **Provider auth**
   - AniList and Trakt OAuth connections
   - encrypted provider token storage

Most application routes are protected by Milo auth middleware.

---

## Data Model Boundaries

The most important API-side domain split is:

- `unified_titles`: Milo's canonical title records
- `title_provider_ids`: type-aware mapping from provider IDs to canonical titles
- `watch_history`: one local-first row per user/title
- `title_metadata_cache`: bounded provider-native metadata snapshots

Important type distinction:

- entities use Milo types: `anime | movie | series`
- metadata cache uses provider-native types: `anime | movie | tv`

The API normalizes between those two vocabularies where needed.

---

## Runtime Shape

At startup, `api/cmd/main.go` wires together:

- database connection and queries
- Redis client
- auth service and middleware
- provider clients
- entities service
- watch history service
- onboarding service
- metadata service
- profile service
- discover service (with the shared recommendation facade)
- chat service and agent runtime

The API is manually wired with explicit dependency injection.

---

## Current Gaps

Older design docs described more than the current API implements.

Not live yet in this repo:

- real Redis Streams workers

Current reality:

- chat endpoints are live: `GET/POST /api/v1/chat/messages`, `GET /chat/runs/{runId}/events` (run-aware SSE), `POST /chat/runs/{runId}/stop`, `POST /chat/actions/{actionId}/confirm` and `/cancel`
- conversations and messages persist to Postgres via the chat service; durable pending actions are confirmed/cancelled through the API

Note: `POST /api/v1/chat/stream` is not a real route — legacy design docs referenced it, but the live surface is the run/event routes above.

The API today is strongest in:

- auth
- provider linking
- onboarding
- watch history
- metadata caching
- profile aggregation

---

## Source Of Truth

If you want the live implementation details, read in this order:

1. `api/cmd/api.go`
2. `api/cmd/main.go`
3. `api/internal/auth/`
4. `api/internal/providers/`
5. `api/internal/entities/`
6. `api/internal/watchhistory/`
7. `api/internal/onboarding/`
8. `api/internal/metadata/`
9. `api/internal/profile/`

For database-backed behavior, pair that with:

- `docs/SCHEMA.md`
- `api/internal/adapters/postgres/migrations/00001_initial_schema.sql`
- `api/internal/adapters/postgres/queries/*.sql`

---

This document is intentionally short so it stays aligned with the actual API instead of turning back into an implementation dump.
