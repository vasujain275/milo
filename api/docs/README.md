# api/docs — Milo Go API Code Reference

> **Status: complete.** All 20 module docs are written and PASS-reviewed. This index is the entry point: start here, follow the reading order, and use the module map to jump straight to any package.

## What this is

Canonical, code-level documentation of the Milo Go API (`api/`). Written by reading the actual code — every claim is cited with `file:line`. This is the place to learn how the backend works and the place to update when code changes.

**Maintenance contract:** any change to Go code, SQL migrations, or SQL queries under `api/` must update the matching doc here in the same change — the docs are canonical, stale docs are a bug. See [AGENTS.md](../../AGENTS.md) (repo root, §1) for the full contract and [TEMPLATE.md](./TEMPLATE.md) for the per-doc format.

## Module map

All docs follow [TEMPLATE.md](./TEMPLATE.md). Size: small <150 lines, large >350, else medium. Status flags note dead code / gaps; details live in each doc's §7 Gotchas.

| Doc | Package | What it documents | Size | Key status flags |
|-----|---------|-------------------|------|------------------|
| [cmd.md](./cmd.md) | `cmd/` | Boot, service wiring, chi routes, background refreshers, graceful shutdown | medium | Production entrypoint; `stream` producer is a no-op ("POST-MVP") |
| [auth.md](./auth.md) | `internal/auth` | Google sign-in, JWT + refresh tokens, sessions, RequireAuth middleware | medium | Fully live; no Redis, only startup OIDC discovery |
| [schema.md](./schema.md) | `internal/adapters/postgres` | 6 migrations (25 tables, 5 enums), 17 sqlc query files, generated code | large | Sole data-access layer; generated code — do not edit |
| [plumbing.md](./plumbing.md) | `internal/{crypto,env,logging,stream,utils}` | Shared infra: token encryption, env, zap logging, job queue seam, HTTP helpers | medium | `stream/` effectively dead — only `noopProducer`; kept as the POST-MVP seam |
| [providers.md](./providers.md) | `internal/providers` | AniList & Trakt OAuth linking, token encryption, 429 cooldown primitive | medium | Live; `ProviderConfig.AuthURL/TokenURL/Scopes` are dead fields |
| [tmdb.md](./tmdb.md) | `internal/tmdb` | TMDB raw + cached client, domain types, key helpers | medium | Live; `WarmCache` is dead code, legacy `Key*` helpers unused |
| [anilist.md](./anilist.md) | `internal/anilist` | AniList GraphQL raw + cached client, models, key helpers | medium | Live; legacy `anilist:*` keys, `decodeGraphQLValue`, `MediaPage` dead |
| [entities.md](./entities.md) | `internal/entities` | Canonical title identity, provider-ID mapping, resolver, `/titles` routes | medium | Live; `SearchParams`/`ProviderIDMapping` dead, dead error paths |
| [metadata.md](./metadata.md) | `internal/metadata` | Normalized `TitleMetadata` enrichment, three-tier cache, hourly refresher | medium | Live; `MetadataKey`/`DiscoverFilters`/`shouldRefresh`/`RegisterRoutes` dead |
| [watchhistory.md](./watchhistory.md) | `internal/watchhistory` | Per-user/title status, progress, rating; local-first merge; provider import | medium | Live; `UpdateRating` + `type` filter dead surface; import is a no-op (noop stream) |
| [watchlist.md](./watchlist.md) | `internal/watchlist` | Plan-to-watch queue (list + delete); writes happen via discover | medium | Live; deliberately read-slim |
| [profile.md](./profile.md) | `internal/profile` | Aggregated user view (user, providers, watch counts, memory); memory mutations | medium | Live, read-mostly |
| [onboarding.md](./onboarding.md) | `internal/onboarding` | Taste quiz, content intent, poster grids, memory seeding | medium | Live; taste-quiz read queries generated but unused |
| [discover.md](./discover.md) | `internal/discover` | Browse feed, actions, source-cache refresher, Redis refresh locks | medium | Live; ranking delegated to recommendation |
| [recommendation.md](./recommendation.md) | `internal/recommendation` | Pure deterministic feed-ranking brain (Discover + Chat) | medium | Live; `currentAnimeSeason` dead |
| [chat.md](./chat.md) | `internal/chat` | Conversation persistence, SSE streaming, pending-action lifecycle | large | Live; falls back to placeholder when `OPENAI_API_KEY` missing |
| [memory.md](./memory.md) | `internal/memory` | Facts, proposals, summaries, embeddings, session state, compaction | large | Live; **no embedder configured in production** — embeddings stored but never generated |
| [agent.md](./agent.md) | `internal/agent` | goai/PocketFlow runtime, 38-tool registry, YAML tool results | large | Live only when `OPENAI_API_KEY` set |
| [providercache.md](./providercache.md) | `internal/providercache` | Shared two-tier (Redis → Postgres) response cache with stale-while-revalidate | medium | Live; beneath every TMDB/AniList read |
| [websearch.md](./websearch.md) | `internal/websearch` | Normalized Tavily search client for the agent tool | small | Live (agent tool only); `advanced` depth unused |

## Reading order (for learning)

1. **[cmd.md](./cmd.md)** — boot, service wiring, and every route. Gives the whole system's skeleton.
2. **[plumbing.md](./plumbing.md)** + **[schema.md](./schema.md)** — the foundations everything stands on: shared infra packages, migrations, sqlc.
3. **Catalog layer** — [providers.md](./providers.md), [tmdb.md](./tmdb.md), [anilist.md](./anilist.md). (Optionally read [providercache.md](./providercache.md) here too — it is the cache beneath tmdb/anilist; it also appears in step 7.)
4. **[entities.md](./entities.md)** + **[metadata.md](./metadata.md)** — canonical titles and normalized metadata on top of the catalog.
5. **User content** — [watchhistory.md](./watchhistory.md), [watchlist.md](./watchlist.md), [profile.md](./profile.md).
6. **Intelligence** — [onboarding.md](./onboarding.md), [discover.md](./discover.md), [recommendation.md](./recommendation.md), [chat.md](./chat.md).
7. **AI core** — [memory.md](./memory.md), [agent.md](./agent.md), [providercache.md](./providercache.md), [websearch.md](./websearch.md).

## Dependency graph

`A ──> B` means **A imports B**; arrows point down the stack. Verified against `go` imports and each doc's §6.

```
                       cmd/  (boot, wiring, routes)
        ─────── imports every package below ───────

┌────────────── HTTP + service layer ──────────────┐
│ chat ──> agent                                   │
│ agent ──> entities, discover, recommendation,    │
│           memory, profile, watchhistory,         │
│           watchlist, tmdb, anilist, websearch    │
│ discover ──> recommendation, entities, metadata, │
│              onboarding, tmdb, anilist,          │
│              providercache                       │
│ recommendation ──> onboarding (intents),         │
│                    anilist (season consts)       │
│ onboarding ──> tmdb, anilist, memory             │
│ profile ──> memory, providers                    │
│ entities ──> metadata, tmdb, anilist             │
│ metadata ──> tmdb, anilist                       │
│ watchhistory ──> stream   watchlist ──> entities │
└──────────────────────────────────────────────────┘
   (watchhistory reaches entities only via the
    cmd-level entitiesAdapter — no direct import)

┌────────────── catalog + infra layer ─────────────┐
│ tmdb ──> providercache, providers (cooldown)     │
│ anilist ──> providercache, providers (cooldown)  │
│ providercache ──> postgres                       │
│ providers ──> crypto                             │
│ websearch ──> (stdlib only)                      │
└──────────────────────────────────────────────────┘

┌────────────── plumbing layer ────────────────────┐
│ crypto, env, logging, stream, utils — stdlib     │
│ only; consumed by cmd + the feature layer        │
│ auth ──> postgres, utils                         │
│ memory ──> postgres (only)                       │
│ postgres (sqlc) — bottom of the stack,           │
│ imported by every module                         │
└──────────────────────────────────────────────────┘
```

Notable edges verified against the code: `providers ← tmdb/anilist` is cooldown-only (no OAuth coupling); `metadata` and `recommendation` do **not** import `entities` (despite their names, both work off provider/postgres data directly); `memory` imports nothing but postgres — everything else consumes it through interfaces; `chat` depends one-way on `discover` (no cycle); Redis is touched by `providercache`, `metadata`, and `discover` (refresh locks).

## Dead code & empty dirs

The following directories contain no Go code and are not documented: `internal/flow/`, `internal/goai/`, `internal/llm/`, `internal/pocketflow/`. Per-module dead code (noop `stream`, `WarmCache`, legacy AniList keys, unconfigured memory embedder, …) is flagged in the module map above and detailed in each doc's §7.

## Stale findings

Contradictions between top-level `docs/` and current code are collected in [STALE_FINDINGS.md](./STALE_FINDINGS.md).

## Related top-level docs

- [docs/ARCHITECTURE.md](../../docs/ARCHITECTURE.md) — system architecture
- [docs/API_IMPLEMENTATION.md](../../docs/API_IMPLEMENTATION.md) — API overview
- [docs/AUTH.md](../../docs/AUTH.md) — authentication design
- [docs/SCHEMA.md](../../docs/SCHEMA.md) — database schema
