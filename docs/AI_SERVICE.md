# Milo — AI Service Architecture

**Version:** 0.3
**Status:** Target architecture + phased rollout
**Last Updated:** April 2026

---

## 1. Purpose

This document is Milo's canonical AI architecture document.

It replaces earlier Discover-first planning with a chat-first agent architecture that matches current product direction and agreed system boundaries.

This document owns:

- target topology for Milo's AI system
- public and internal service boundaries
- transport strategy
- PocketFlow's role
- abstract run model and shared contracts
- phased rollout of chat, Discover, memory, vector, and graph layers

This document does **not** own detailed chat wire contracts, Discover ranking logic, memory promotion algorithms, or eval definitions. Those live in companion docs.

Related documents:

- [../MILO.md](../MILO.md) — product intent and UX rules
- [ARCHITECTURE.md](./ARCHITECTURE.md) — current implementation reality
- [SCHEMA.md](./SCHEMA.md) — current canonical data model
- [AI_CHAT.md](./AI_CHAT.md) — chat run lifecycle and SSE contract
- [AI_DISCOVER.md](./AI_DISCOVER.md) — Discover as bounded AI capability
- [AI_MEMORY.md](./AI_MEMORY.md) — durable, vector, and graph memory layers
- [VECTOR_PIPELINE.md](./VECTOR_PIPELINE.md) — vector subsystem design
- [AI_EVALS.md](./AI_EVALS.md) — metrics, gates, and evaluation loops

---

## 2. State Labels

This repo needs strict separation between current code and target plan.

### Current reality

- Flutter app and Go API are implemented
- chat UI exists but backend chat runtime does not
- Discover endpoints and UI scaffold exist
- PostgreSQL is source of truth
- Redis exists for cache/readiness/supporting infra
- FastAPI AI runtime, PocketFlow runtime, Qdrant, and graph runtime are not live yet

### Phase 1

First real AI runtime shipping target:

- Go remains only public edge
- internal FastAPI AI service added behind Go
- PocketFlow used in chat hot path
- SSE used for app-facing chat streaming
- phase-1 tools are read-only

### Target state

Later system adds:

- richer tool orchestration
- confirmed write tools
- vector retrieval
- graph retrieval/explanations
- push-to-talk and later live duplex voice transport

---

## 3. Architecture Decision Summary

These decisions are currently locked.

1. **Chat is architectural priority.** Milo is agent-first and conversation-first. AI architecture should reflect that.
2. **Go is only public backend edge.** Flutter does not call the AI service directly.
3. **Go remains source of truth.** Auth, provider tokens, metadata, watch history, onboarding, user profile, durable conversations, and durable preferences remain Go-owned.
4. **FastAPI is internal AI runtime.** It owns orchestration, model calls, tool planning, streaming event production, and later memory retrieval composition.
5. **PocketFlow is used from first real chat.** It is not deferred until much later.
6. **Phase-1 transport is SSE.** WebSocket is deferred until bidirectional control or live voice truly needs it.
7. **Phase-1 tools are read-only.** Writes are deferred until run control, cancellation, and confirmation semantics are mature.
8. **Transport follows run model.** Run IDs, event IDs, cancellation, and replay semantics are more important than picking WebSocket early.

---

## 4. Target System Shape

```text
Flutter App
  -> Go API (public edge / auth boundary / product truth)
       -> PostgreSQL
       -> Redis
       -> AniList / TMDb / Trakt / Google
       -> Internal FastAPI AI Service
            -> PocketFlow
            -> LiteLLM / model providers
            -> Qdrant (target-state)
            -> Graph store (target-state)
```

### Core rule

**FastAPI may orchestrate. Go authorizes and persists.**

That rule prevents the AI service from becoming a second product backend.

---

## 5. Responsibility Boundaries

### Flutter app owns

- user-facing chat and Discover UX
- local UI state
- auth token storage and refresh
- SSE client behavior and reconnect handling
- rendering streamed text and artifacts

### Go API owns

- public auth/session lifecycle
- provider OAuth and encrypted provider tokens
- user/profile/watch history/onboarding state
- canonical title and metadata resolution
- durable conversations, runs, messages, and action records
- policy enforcement, rate limiting, and authorization
- app-facing REST and SSE contracts
- internal tool APIs called by FastAPI

### FastAPI AI service owns

- PocketFlow graph execution
- LLM selection and prompt assembly
- run-time orchestration and tool planning
- streaming event production
- bounded retrieval composition from structured/vector/graph sources
- response drafting and artifact creation
- optional asynchronous memory proposals later

### Data stores own

- PostgreSQL: canonical durable truth
- Redis: cache, ephemeral coordination, optional replay buffer support
- Qdrant: semantic retrieval layer, not source of truth
- graph store: relationship retrieval layer, not source of truth

### LLM must not own

- raw provider tokens
- direct provider API access unless explicitly proxied by Go
- direct SQL writes to canonical product tables
- final authorization decisions
- exact product truth for watches, preferences, profile, or metadata

---

## 6. Internal Trust Boundary

The internal boundary between Go and FastAPI is security-sensitive.

### Required rules

- Go authenticates every internal call to FastAPI
- FastAPI receives scoped user identity, not raw client auth trust
- provider tokens remain Go-owned and are never exposed to client or model prompts
- FastAPI tools call Go-owned internal endpoints for durable state and provider-backed reads
- prompts must contain only redacted/minimized data needed for task quality

### Recommended internal auth options

- mTLS between Go and FastAPI in trusted infra
- or signed short-lived service tokens issued by Go
- or both for defense in depth

### Phase-1 rule

Even when FastAPI can read durable context, it should do so through coarse internal APIs rather than scattered direct database access.

---

## 7. Why Not Direct Client -> FastAPI

Direct Flutter -> FastAPI can reduce one network hop, but it weakens architecture where Milo most needs discipline.

### Benefits of keeping Go as public edge

- one trust boundary for auth and sessions
- one stable public contract for mobile clients
- one place for rate limiting and product policy
- one place for provider-token protection
- one place for durable writes and auditability
- easier rollback when AI contracts change
- easier coexistence of deterministic and AI features

### Latency stance

Go -> FastAPI adds overhead, but in practice that hop is usually smaller than model latency, retrieval latency, or tool latency.

The larger risk is not one extra hop. The larger risk is duplicated ownership, drift in app contracts, and exposing unstable agent runtime details directly to mobile.

### When this decision should be revisited

Only revisit if:

- measured first-token latency is unacceptable after tuning
- internal tool round-trips dominate total latency
- Milo introduces a separate realtime media plane for voice that needs a different edge

---

## 8. Transport Strategy

### App-facing phase-1 transport

Use **HTTP + SSE**.

Why:

- best match for model text streaming
- simple mobile client semantics
- easier reconnect and replay story than raw WebSocket-first design
- fits artifact streaming and tool progress events
- aligns with existing UX docs that already assume SSE-style streaming

### When to add WebSocket

Add WebSocket only when Milo needs one or more of:

- high-frequency bidirectional control during active run
- multi-step user approvals during run
- live duplex audio
- lower-latency session control than separate HTTP commands can provide

### Voice strategy

- push-to-talk can still work with HTTP upload + SSE output
- live duplex voice likely needs WebSocket or WebRTC later
- text clients should still keep SSE even after voice transport exists

### Internal Go <-> FastAPI transport

Two valid options remain open.

#### Option A — internal HTTP first

Pros:

- fastest to implement
- simplest debugging
- easiest incremental adoption

Cons:

- weaker typing for streaming envelopes
- more manual contract discipline

#### Option B — gRPC first

Pros:

- strongly typed request/response and stream contracts
- better long-term streaming ergonomics
- easier evolution of internal service APIs

Cons:

- more setup and tooling burden now
- slightly higher upfront complexity for a repo that does not yet have internal RPC infrastructure

### Decision

Document both. Choose by implementation phase:

- if speed of first chat runtime matters most, start with internal HTTP
- if typed streaming contracts and internal RPC stability matter most, start with gRPC

Public app contract does not change either way.

---

## 9. Shared Contracts Owned Here

This document owns shared cross-feature concepts. Exact wire payloads live in child docs.

### 9.1 Run model

Every AI interaction should map to a durable run model.

Minimum concepts:

- `conversation_id`
- `turn_id`
- `run_id`
- `event_id`
- `run_type` (`chat`, `discover_refresh`, later others)
- `run_status` (`queued`, `running`, `completed`, `failed`, `canceled`, `superseded`)
- `started_at`
- `completed_at`
- `superseded_by_run_id`

### 9.2 Artifact model

AI output should support more than plain text.

Shared artifact families:

- text deltas
- recommendation cards
- graph snippets
- tool progress records
- citations or grounding references

### 9.3 Tool call envelope

All internal tool calls should carry:

- `run_id`
- `tool_call_id`
- `tool_name`
- `input_schema_version`
- `idempotency_key`
- `timeout_ms`
- `initiator` (`chat`, `discover`, later others)

### 9.4 Memory snapshot contract

Chat and Discover should consume memory through a compact normalized memory snapshot, not raw store-specific records.

Memory snapshot may include:

- structured preferences
- recent watch anchors
- blocked titles / strong dislikes
- recent conversation summary
- vector retrieval hits
- graph relationship hits

Detailed structure lives in [AI_MEMORY.md](./AI_MEMORY.md).

---

## 10. PocketFlow Role

PocketFlow is Milo's orchestration layer inside the AI service.

### Use PocketFlow for

- bounded chat orchestration
- tool-routing and sequencing
- retrieval selection
- controlled branching
- later memory proposal workflows

### Do not use PocketFlow for

- public API routing
- auth/session management
- durable product truth
- generic business logic already handled well in Go

### Phase-1 graph shape

Keep first graph intentionally small:

1. load run context
2. build memory snapshot
3. decide bounded tools
4. execute tools
5. draft response
6. stream text + artifacts
7. finalize run

This is enough to justify PocketFlow without turning Milo into a speculative overbuilt agent platform.

---

## 11. Discover As AI Capability

Discover remains important, but it is not the parent architecture driver anymore.

### Boundary

- Go owns deterministic candidate generation, feedback persistence, cache invalidation, and app-facing Discover response contract
- FastAPI may rerank bounded candidates, write narration, and help with rationale quality

### Rule

Discover should use the same internal AI platform, but with much tighter constraints than chat.

Detailed design lives in [AI_DISCOVER.md](./AI_DISCOVER.md).

---

## 12. Memory, Vector, and Graph Layers

Milo's memory system has multiple tiers.

### Tier 0 — ephemeral run memory

Contains:

- recent conversation window for active run
- current tool outputs
- temporary planner state

### Tier 1 — canonical structured memory

Current and durable truth in PostgreSQL:

- `user_preferences`
- `taste_quiz_responses`
- `watch_history`
- `discover_actions`
- `blocked_titles`

### Tier 2 — summarized conversation memory

Derived durable summaries and candidate preference records.

### Tier 3 — vector retrieval memory

Semantic retrieval for:

- title similarity
- preference-to-title matching
- conversation recall
- rationale grounding

### Tier 4 — graph retrieval memory

Relationship retrieval for:

- creator/title/user affinity paths
- franchise/adjacency reasoning
- explanation snippets

### Rule

Vector and graph layers improve retrieval and explanation. They do not become canonical truth.

Detailed design lives in:

- [AI_MEMORY.md](./AI_MEMORY.md)
- [VECTOR_PIPELINE.md](./VECTOR_PIPELINE.md)

---

## 13. Phased Rollout

### Phase 1 — first real chat runtime

- add internal FastAPI AI service
- add PocketFlow orchestration for chat
- add Go-owned run records and conversation persistence
- expose chat via Go using HTTP + SSE
- ship read-only tools only
- use minimal structured memory snapshot composition
- support stop-and-replace cancellation

### Phase 2 — richer grounded agent

- add better tool progress events
- add confirmed write tools
- add compact conversation summaries
- improve replay and resumption semantics
- optionally move internal transport to gRPC if not done already

### Phase 3 — semantic memory and graph grounding

- add Qdrant-backed retrieval
- add graph-backed explanation and adjacency retrieval
- add conservative memory proposal/promotion pipeline
- improve Discover and chat with shared memory snapshots

### Phase 4 — multimodal expansion

- push-to-talk flows
- later live duplex voice transport
- richer real-time control channels where justified

---

## 14. Out Of Scope For Phase 1

- direct client access to FastAPI
- broad autonomous background agents
- direct provider API access from model runtime
- live duplex voice sessions
- freeform memory writes bypassing Go-owned rules
- graph as canonical truth store

---

## 15. Open Questions

These remain intentionally open.

1. internal HTTP first or gRPC first between Go and FastAPI
2. exact persistence model for event replay buffers
3. exact graph store choice and deployment shape
4. which read-only tools ship in first chat runtime beyond recommendation, title detail, and taste-memory reads

---

## 16. Final Recommendation

Milo should ship a **chat-first internal AI runtime** behind Go.

That means:

- Go stays public edge and source of truth
- FastAPI + PocketFlow become orchestration layer
- SSE is first streaming transport
- Discover becomes bounded sibling capability, not primary AI architecture driver
- vector and graph retrieval are planned as later accelerants, not reasons to distort phase-1 boundaries

That path fits Milo's product, current repo shape, and long-term agent ambitions without giving away core product control to the AI runtime.
