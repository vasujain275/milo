# Milo — Go AI Runtime

**Version:** 1.0  
**Status:** Live runtime baseline; later-phase items remain target state  
**Last Updated:** April 2026

---

## 1. Purpose

This document defines the Go AI runtime for Milo.

It is the runtime plan for Phase 1 and beyond, and the core runtime is live code today in `api/internal/agent/` (see `ARCHITECTURE.md` for current reality). Later-phase refinements in this doc remain target state.

Related docs:

- `MILO.md` — product intent and phased behavior
- `ARCHITECTURE.md` — current repo/runtime reality
- `CHAT_EXPERIENCE.md` — chat run model and confirm cards
- `DISCOVER_SURFACE.md` — Discover behavior
- `MEMORY_AND_RETRIEVAL.md` — retrieval, memory, and ranking rules
- `SCHEMA.md` — current schema reality and target concerns

---

## 2. Locked Runtime Decisions

- Pure Go AI runtime
- One Go deploy first, modular internals
- No FastAPI target
- `goai` is the model/provider abstraction layer for chat
- OpenAI is the current chat provider, with default model `gpt-5.4-mini`
- PocketFlow-Go is required for bounded flows
- One bounded agent with tools
- No supervisor
- No multi-agent system
- No planner/executor split
- Postgres remains Milo's product truth
- pgvector in Postgres is the Phase 1 semantic retrieval layer
- No graph DB now; typed-graph-in-Postgres stays the model for later if needed

---

## 3. Runtime Responsibilities

The Go AI runtime owns orchestration only.

It should:

- build prompts and structured handoffs
- call `goai` for model/provider access
- use PocketFlow-Go for bounded tool flow execution
- read canonical product state from Postgres
- write back only through explicit product rules; memory tools persist explicit facts directly through the memory service with no separate confirm step (`record_explicit_memory`, `update_memory_fact`, `delete_memory_fact`, `refresh_memory_summaries`, `reindex_memory`)
- emit structured outputs for Chat and Discover

It should not become product truth.

---

## 4. Ownership Split

### Go AI runtime owns

- model selection and provider abstraction
- prompt assembly
- bounded flow orchestration
- explainability generation
- event shaping for chat and Discover
- proposal generation for inferred memory candidates

### Milo Go API + Postgres own

- durability
- user/session state
- watchlist/history state
- explicit preference writes
- confirmed memory persistence
- blocked/hide state
- title identity and product truth

### The model does not own

- canonical user data
- canonical title data
- long-term state by itself

---

## 5. Execution Model

The runtime should follow a bounded loop:

1. receive a product request
2. load canonical context from Postgres
3. choose the smallest useful flow
4. call tools if needed
5. rank deterministic candidates first
6. ask the model to explain, not to invent truth
7. emit a structured response

This keeps the runtime grounded and debuggable.

---

## 6. Data Format Policy

Use JSON for machine contracts:

- tool schemas and tool args
- HTTP request and response payloads
- SSE/event payloads
- persisted structured payloads

Use YAML for model-readable text:

- tool result strings consumed by the model
- handoff blocks
- contextual summaries meant for prompt injection

This keeps machine boundaries deterministic while making model-facing context easier to read.

## 7. Tooling Shape

Tools should stay narrow and product-owned.

Examples:

- fetch canonical title facts
- fetch memory summaries
- fetch candidate pools
- resolve provider fallbacks when Milo catalog is qualitatively weak or missing
- prepare explicit write confirmations
- prepare inferred memory proposals
- fetch bounded provider knowledge for TMDb and AniList
- run bounded public web lookup via `web_search` when local/catalog/provider tools are insufficient for current, external, or uncertain facts

### Provider Knowledge Tools

Provider knowledge tools are read-only, bounded, and trimmed.

They should:

- keep tool args and payloads in machine-boundary JSON
- keep model-facing summaries in YAML
- return the smallest useful response shape
- back live reads with the provider cache first
- avoid exposing secrets or OAuth tokens in cache keys or request JSON

TMDb knowledge tools source:

- movie metadata
- tv metadata
- person metadata
- watch metadata
- provider reference metadata

AniList knowledge tools source:

- anime metadata
- manga metadata
- character metadata
- staff metadata
- studio metadata
- public list metadata

Adult policy:

- TMDb `include_adult` defaults to `true`
- AniList does not expose an adult filter yet
- AniList outputs `isAdult` when available and does not pre-filter adult content

Cache architecture:

- Redis is the hot cache front
- Postgres `provider_api_cache` stores raw provider request/response snapshots
- on miss or stale hit, fetch the provider, write the raw response back to Postgres, then warm Redis
- `title_metadata_cache` remains the normalized title projection/cache layered on top of provider responses

The runtime should avoid broad autonomous tool freedom.

### Web Search Tool

Milo includes a read-only `web_search` tool backed by Tavily.

Use policy:

- use `web_search` when Milo-local/catalog/provider tools do not have enough information
- prefer it for recent, external, or uncertain facts
- keep calls bounded (`query`, optional `limit`)
- keep outputs normalized (`title`, `url`, `snippet`, `source`)

Configuration:

- `TAVILY_API_KEY` enables Tavily-backed search

---

## 8. Query And Retrieval Rules

- Postgres is canonical product truth
- pgvector handles Phase 1 semantic retrieval
- retrieval scope is title facts plus memory summaries, not raw transcripts
- candidate pool comes from Milo catalog first
- live provider fetch happens only when the catalog is weak or missing
- fetched provider data should be stored back into the Milo catalog

---

## 9. Quality And Latency Stance

The runtime should be quality-first.

That means:

- prefer grounded answers over fast but shaky ones
- keep candidate pools finite
- avoid speculative retrieval chains
- use deterministic rankers where possible
- use the model for explanation and synthesis, not raw truth invention

---

## 10. Target Module Boundaries

Suggested modular internals for the single Go deploy:

- request parsing
- canonical context loading
- candidate retrieval
- deterministic ranking
- model explanation
- explicit write confirmation
- persistence adapters

This is modular internals inside one deploy, not separate services.

---

## 11. Cross-Doc Alignment

This runtime plan is the source for:

- `CHAT_EXPERIENCE.md`
- `DISCOVER_SURFACE.md`
- `MEMORY_AND_RETRIEVAL.md`
- `UX_SURFACES.md`

If those docs conflict with this one, this document sets the runtime assumptions.
