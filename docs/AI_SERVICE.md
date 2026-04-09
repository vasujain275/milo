# Milo - AI Service Architecture

**Version:** 0.1
**Status:** Proposed v1 architecture
**Last Updated:** April 2026

---

## Overview

This document defines the intended architecture for Milo's AI service.

The product is agent-first, but the first AI service should be recommendation-first. Its main job is to power:

- chat recommendations and follow-up refinement
- discover feed generation
- recommendation rationale and explainability
- durable taste-memory extraction from conversations

It is not intended to be a broad autonomous assistant in v1.

This document is implementation-facing. It describes the architecture Milo should build next, not functionality that already exists in the repo today.

---

## Current Reality

Current repo state:

- the Flutter app and Go API exist today
- the Go API already owns auth, providers, entities, watch history, onboarding, metadata, and profile
- chat UI exists in the app, but it still uses a fake repository
- chat routes, SSE chat streaming, and the Python AI service are not implemented yet

Important existing files and modules:

- `api/cmd/main.go` - backend bootstrap and dependency wiring
- `api/cmd/api.go` - current HTTP routes
- `api/internal/entities/` - canonical title resolution and provider ID mapping
- `api/internal/metadata/` - Redis + Postgres metadata cache and provider fetches
- `api/internal/watchhistory/` - local-first watch tracking and provider import
- `api/internal/onboarding/` - taste seeding and explicit preference storage
- `api/internal/profile/` - profile and memory-facing aggregation
- `app/lib/features/chat/` - current chat UI shell and fake repository

---

## Goals

### Product goals

- make Milo feel like a real recommendation agent, not a metadata browser
- support both Chat and Discover from the same recommendation core
- preserve explainability as a product requirement, not an afterthought
- accumulate durable memory carefully over time

### Engineering goals

- keep Go as the only public backend edge
- keep the AI service narrow, explicit, and easy to reason about
- keep deterministic domain logic outside the LLM
- make streaming mobile-safe and replayable
- design a clear path to richer agent behavior later without overbuilding now

---

## Non-Goals

The v1 AI service will not initially handle:

- broad open-ended autonomous planning
- direct provider API calls from the LLM
- direct writes into Milo's core Postgres tables
- graph memory or graph database infrastructure
- generic web browsing or arbitrary external tool use
- unlimited multi-step agent loops

---

## Architecture Summary

```text
Flutter App
  -> Go API
       - auth/session
       - conversation persistence
       - onboarding/profile/watch history
       - metadata/entity resolution
       - SSE edge + replay
       - action execution
       -> PostgreSQL
       -> Redis
       -> AniList / TMDB / Trakt
       -> Internal Python AI Service
            - PocketFlow orchestration kernel
            - recommendation reasoning
            - candidate reranking
            - response composition
            - discover section generation
            - memory extraction
            -> LiteLLM
            -> Qdrant
            -> Redis Streams
```

Core rule:

- the app talks only to the Go API
- the Go API talks to the internal AI service
- the AI service never becomes a second public backend in v1

---

## Runtime Boundaries

### Go API owns

- public authentication and session handling
- provider linking and token lifecycle
- conversations and messages as canonical product records
- title/entity resolution
- metadata cache and provider fetches
- watch history, feedback, watchlist, and block writes
- request idempotency
- SSE connection handling and replay to the app
- deterministic guardrails and business rules

### AI service owns

- bounded recommendation reasoning workflows
- recommendation candidate reranking over a supplied candidate pool
- rationale generation and recommendation-card composition
- discover section narration
- conversation summary generation
- memory extraction proposals
- semantic retrieval over derived memory artifacts

### The LLM must not own

- provider credentials
- raw SQL access
- direct writes to user/product truth tables
- authorization decisions
- direct provider catalog crawling

---

## Why PocketFlow

PocketFlow fits Milo because it is intentionally small and explicit.

Relevant PocketFlow ideas:

- Graph + Shared Store as the core abstraction
- `Node` lifecycle: `prep -> exec -> post`
- `Flow` transitions based on explicit actions
- built-in retry and fallback behavior at the node level
- shared state passed explicitly instead of hidden framework magic

This matches Milo's needs well because the first AI service should be a bounded orchestration layer, not a framework-heavy agent platform.

### Milo's PocketFlow policy

Milo should vendor a minimal PocketFlow core directly into the repo rather than depend on it as a package.

The vendored subset should be small and local:

- `Node`
- `Flow`
- minimal shared-store contract
- only the exact code Milo needs

Milo should not vendor unrelated utilities. It should build its own wrappers around:

- LiteLLM
- Qdrant
- Redis Streams
- tracing/logging
- internal tool adapters
- schema validation helpers

PocketFlow is the orchestration kernel only. It does not replace the rest of the system.

---

## Why Not Graph In v1

Graph is intentionally out of scope for the first AI service.

Reasons:

- Milo already has strong structured relational data in Postgres
- v1 value comes more from good retrieval, ranking, and rationale than graph traversal
- graph would add modeling and operational complexity too early
- Discover and Chat can both ship well using structured memory, summaries, and vectors

The architecture should leave room for graph later, but should not depend on it now.

---

## Core Technology Decisions

| Area | Decision |
|---|---|
| Public backend edge | Go API only |
| AI runtime | Python |
| AI web framework | FastAPI |
| Orchestration | Vendored PocketFlow core |
| LLM abstraction | LiteLLM |
| Primary model strategy | One best model first, provider left abstract |
| Vector store | Qdrant |
| Async/event backbone | Redis Streams |
| Canonical product truth | PostgreSQL via Go API |
| Streaming to app | SSE terminated at Go |
| Memory strategy | structured memory + summaries + vectors |
| Discover generation | on-demand with caching |

### Why Qdrant instead of pgvector

Qdrant is the better fit for v1 because Milo is introducing a separate AI service with its own derived retrieval layer.

Reasons:

- keeps vector retrieval clearly owned by the AI service
- avoids pushing AI-specific retrieval logic back into the main relational system
- keeps canonical product truth in Postgres and semantic retrieval in a separate derived store
- fits future growth if Milo expands memory retrieval or title-embedding usage

`pgvector` would be a good fit if Milo wanted to keep vectors inside the same operational boundary as the main API. That is not the chosen direction here.

---

## AI Service Scope

### Main capabilities

1. chat recommendation generation
2. follow-up refinement
3. discover section generation
4. conversation summarization
5. durable memory extraction proposals

### Example supported prompts

- "Recommend me something like Perfect Blue but less intense"
- "Give me a short sci-fi series, not a movie"
- "Why did you pick this one?"
- "Show me something more character-driven"
- "I want three stronger options"

### Example unsupported prompts for v1

- broad autonomous research tasks outside content discovery
- open-world general assistant behavior
- arbitrary multi-tool planning unrelated to recommendations

---

## Recommendation Architecture

The AI service should not search the full universe of titles by itself.

Recommendation generation should be split into two layers:

1. deterministic candidate retrieval in Go-backed domain logic
2. bounded AI reranking and response composition in the AI service

### Deterministic candidate retrieval should use

- onboarding intent and stored preferences
- recent watch history
- explicit feedback and blocks
- watchlist state
- title type constraints: `anime | movie | series`
- curated recommendation corpus
- on-demand provider-backed enrichment where needed

### AI reasoning should do

- interpret the user request in context
- choose between recommend, refine, or clarify
- rerank a bounded candidate set
- produce grounded rationales
- package results for Chat or Discover

### Candidate pool guideline

The AI service should receive a bounded candidate pool, ideally around `20-50` titles per generation.

That keeps:

- latency lower
- model cost controlled
- reasoning grounded
- explainability manageable

### Canonical run model

The primary execution pattern for v1 is asynchronous and event-driven.

The canonical hot path is:

1. app calls `POST /api/v1/chat/turns` on Go
2. Go persists the user message and creates a run record in accepted state
3. Go builds a `ContextBundle` and `CandidateBundle`
4. Go publishes `run.requested` to Redis Streams
5. AI workers consume the event and run the PocketFlow workflow
6. AI writes ordered run events to Redis Streams
7. Go fans out or replays those events over SSE to the app
8. when a terminal event arrives, Go persists the assistant message, canonical conversation summary, and memory proposal records
9. Qdrant indexing runs asynchronously from durable persisted records, not from transient in-flight AI output

This is the only primary generation path in v1.

### Ownership rules

- Go owns canonical run state, user-visible messages, summaries, and memory proposal records
- AI owns bounded execution of a run and emits artifacts or proposals only
- Redis Streams is the operational event log for in-flight and replayable run events
- Qdrant is derived retrieval state only

### Run claim semantics

Redis Streams is at-least-once delivery, so duplicate worker execution must be prevented explicitly.

The authoritative claim rule for v1 is:

1. a worker receives `run.requested`
2. before any model call, it must claim the run through a narrow internal claim step
3. the claim atomically transitions the Go-owned run record from `accepted` to `running`
4. the claim records `lease_owner` and `lease_expires_at`
5. if the claim fails, the worker stops and emits no user-visible events

Only the active lease owner may emit valid run events. Go must ignore late or duplicate events whose `lease_owner` does not match the current run lease.

If a run is cancelled, late events from the old lease owner are ignored the same way.

### Context bundle contract

Go should send one versioned `ContextBundle` per run.

Minimum fields:

- `bundle_version`
- `run_id`
- `conversation_id`
- `user_id`
- `surface`
- `user_message`
- `recent_messages`
- `conversation_summary`
- `structured_memory`
- `ephemeral_constraints`
- `content_intent`
- `linked_providers`
- `request_metadata`

### Candidate bundle contract

Go should send the AI service one explicit `CandidateBundle` per run.

Minimum fields:

- `run_id`
- `user_id`
- `surface`
- `request_type`
- `content_intent`
- `conversation_summary`
- `ephemeral_constraints`
- `exclusions_applied`
- `candidates[]`

Each candidate should include at least:

- `unified_title_id`
- `title_type`
- `canonical_name`
- `source_reason`
- `feature_scores`
- `matched_preferences`
- `anchor_titles`
- `provider_availability` when available
- `metadata_summary`

The AI service should not fetch a fresh candidate pool on the hot path in v1.

---

## PocketFlow Workflow Shape

PocketFlow should coordinate small explicit flows.

### Chat flow

Suggested nodes:

1. `IngressNode`
2. `ContextNode`
3. `MemoryRetrieveNode`
4. `RouteNode`
5. `RankNode`
6. `ComposeNode`
7. `SummaryNode`
8. `MemoryExtractNode`

Suggested action space:

- `recommend`
- `refine`
- `clarify`
- `retrieve_more`
- `stop`

### Discover flow

Suggested nodes:

1. `DiscoverContextNode`
2. `DiscoverMemoryRetrieveNode`
3. `DiscoverDiversifyNode`
4. `DiscoverComposeNode`
5. `DiscoverFinalizeNode`

### PocketFlow shared store

The shared store should be explicit and versioned. It should not become a dumping ground for arbitrary intermediate state.

Suggested top-level fields:

- `run_id`
- `user_id`
- `conversation_id`
- `surface`
- `user_message`
- `recent_messages`
- `conversation_summary`
- `structured_memory`
- `ephemeral_constraints`
- `candidate_titles`
- `memory_snippets`
- `ranked_titles`
- `artifacts`
- `memory_proposals`
- `telemetry`

`MemoryRetrieveNode` is allowed to query Qdrant for supporting memory snippets. It is not responsible for pulling a new title candidate pool from Go.

---

## What PocketFlow Does Not Solve

PocketFlow is deliberately small. Milo must build the production parts around it.

PocketFlow does not solve:

- HTTP serving
- SSE streaming
- conversation persistence
- request idempotency
- auth and tenant isolation
- structured schema validation for every boundary
- vector retrieval implementation
- memory storage policy
- observability and tracing
- evaluation harnesses
- provider rate limiting and fallback behavior

Milo must own all of those explicitly.

---

## Memory Model

### v1 memory layers

#### Structured canonical memory in Postgres

Canonical memory should remain in Go-owned Postgres tables and existing domain modules:

- onboarding-derived preferences
- explicit user preferences
- watch history
- ratings and progress
- blocked titles
- watchlist
- feedback
- conversations and messages

#### Conversation summaries

Each conversation should maintain a rolling summary used for continuity and context compaction.

This summary is short-term working memory, not a replacement for structured taste memory.

### Canonical persistence rules

The AI service does not directly persist canonical memory.

Instead:

- AI emits `summary_candidate` and `memory_proposals` as run artifacts
- Go persists the canonical conversation summary version
- Go persists memory proposal records with provenance and timestamps
- downstream embedding jobs read from those durable records and update Qdrant

This keeps retries and replays idempotent and auditable.

#### Vector retrieval in Qdrant

Qdrant should store derived embeddings for:

- conversation summaries
- memory snippets that survive extraction
- title evidence snippets where useful

The goal is semantic recall, not canonical truth.

### Qdrant collection design

The initial Qdrant design should stay simple:

- `memory_snippets`
  - user-scoped
  - stores summary chunks and accepted memory snippets
- `title_evidence`
  - global or environment-scoped
  - stores title-level evidence or retrieval text used to support ranking and rationale

Each point payload should include:

- `record_id`
- `user_id` for user-scoped collections
- `source_type`
- `source_id`
- `title_type` when relevant
- `embedding_version`
- `created_at`
- `updated_at`

Re-embedding should be asynchronous and versioned. User deletion must remove user-scoped Qdrant data by payload filter.

### Memory write policy

Long-term memory writes should be conservative.

Persist when signals are:

- explicitly stated by the user
- repeated or reinforced over time
- clearly supported by user actions like positive or negative feedback

Do not automatically persist every one-off mood or short-lived constraint.

Examples of ephemeral constraints:

- "not anime tonight"
- "shorter than 10 episodes"
- "nothing too sad right now"

---

## Discover Strategy

Discover should use the same recommendation core as Chat.

It is a separate surface, not a separate intelligence system.

### v1 discover behavior

- generated on demand
- cached by Go with stale-while-revalidate
- finite and curated, not infinite scroll
- narrated in Milo's voice
- backed by the same candidate retrieval and reranking logic as chat

### Discover cache rules

The first discover cache policy should be:

- cache key scoped by `user_id`
- initial TTL of `6h`
- stale-while-revalidate behavior on read
- invalidation on:
  - onboarding completion
  - watch history mutation
  - provider import completion
  - explicit preference change
  - feedback, block, or watchlist mutation

Discover should use durable profile, watch, and feedback state only. It should not depend on ephemeral conversational working memory.

### Discover output shape

Each discover response should contain sections with:

- section title
- short narrated framing
- ranked recommendation cards
- evidence or rationale summary

---

## API Shape

### App to Go API

#### `POST /api/v1/chat/turns`

Creates and persists a user turn, returns a stream handle.

#### `GET /api/v1/chat/turns/{turn_id}/events`

SSE event stream for assistant output.

#### `GET /api/v1/chat/turns/{turn_id}`

Final turn fetch for reconnect or fallback.

#### `POST /api/v1/chat/turns/{turn_id}/cancel`

Cancels an in-flight run when the app explicitly requests it.

#### `GET /api/v1/discover`

Returns cached or newly generated discover feed.

#### `POST /api/v1/discover/refresh`

Triggers explicit discover refresh.

#### Feedback/action endpoints

These should exist as deterministic Go-owned actions:

- add to watchlist
- block title
- mark watched
- thumbs up/down
- more like this
- less like this

### Go to AI service

The primary generation path does not use synchronous HTTP run creation.

Instead:

- Go publishes `run.requested` events to Redis Streams
- AI workers consume those events and execute PocketFlow flows
- AI writes ordered run events back to Redis Streams

The AI service HTTP surface should stay minimal in v1:

- `GET /health`
- `GET /ready`
- internal admin or debug endpoints only if needed

### AI to Go internal tools

The hot path should be pull-free in v1.

That means:

- Go prepares `ContextBundle` and `CandidateBundle` up front
- AI does not call back into Go for retrieval during normal generation
- AI emits artifacts and proposals only

The only allowed hot-path callback in v1 is the narrow run-claim step needed to prevent duplicate worker execution.

Any future AI-to-Go callbacks must use narrow internal authentication and should not be introduced until the basic path is stable.

### Service-to-service trust

Internal does not mean unauthenticated.

For v1:

- Redis, Qdrant, and AI HTTP endpoints stay on private network boundaries only
- any HTTP call between Go and AI must use service authentication, such as a signed internal token or mTLS
- AI must trust user identity only when it comes from Go-issued run payloads
- all run requests and terminal events should carry `trace_id` and `run_id`

---

## Event Model

### Generation events

- `run.requested`
- `run.accepted`
- `run.started`
- `text.delta`
- `artifact.added`
- `run.completed`
- `run.failed`
- `run.cancelled`

### Artifact kinds

- `recommendation_card`
- `discover_section`
- `explanation_block`
- `summary_candidate`
- `memory_proposal`
- `action_proposal`

Rules:

- `text.delta` may stream incrementally
- artifacts should be emitted atomically
- all events need ordered sequence IDs
- Go should support replay or resume semantics for mobile reconnects
- terminal events must include a final status and final artifact references
- every event must include `run_id`, `trace_id`, `lease_owner`, and `seq`

### Run lifecycle rules

v1 should keep the lifecycle simple:

- only one active assistant run per conversation
- a new turn against a conversation with an active run returns `409 conflict`
- cancellation is explicit through the cancel endpoint
- run states are `accepted`, `running`, `completed`, `failed`, or `cancelled`
- replay retention in Redis Streams should be at least `15m`
- terminal events are the only source that allows Go to finalize the assistant message
- only the active lease owner may emit accepted events for a run

---

## Streaming Model

Streaming to the app should terminate at Go, not the AI service.

### Why

- Go already owns auth and persistence
- mobile reconnect handling belongs at the public edge
- the app should not know about internal AI topology
- Go can provide replay and fallback from persisted state

### Required streaming behavior

- idempotent turn creation
- user turn persisted before generation starts
- ordered event stream
- replay support for reconnects
- polling fallback when SSE fails
- final assistant output persisted after completion

### Go server requirement

SSE will not work correctly with the current short write timeout on the Go server. The implementation must raise or disable the HTTP write timeout for SSE endpoints.

---

## Output Contracts

All user-facing AI outputs must be schema validated.

Freeform text alone is not sufficient for product rendering.

### Recommendation card output should include

- canonical title ID
- title type
- short rationale
- matched preferences
- supporting anchors or evidence
- confidence signal
- optional caveat

### App-facing assistant message envelope

The Go API should expose a canonical message envelope to the app rather than leaking AI-internal artifacts directly.

For v1, the app-facing assistant content kinds should be:

- `text`
- `recommendation_card`
- `discover_section`
- `status`

Graph snippet content is out of scope in v1 and should not appear in the app contract yet.

### Discover section output should include

- section identifier
- section title
- narration
- ranked cards

Pydantic models should define these contracts inside the AI service.

### Action semantics

The AI service must never directly execute state-changing user actions.

In v1 it may only emit `action_proposal` artifacts. The app or Go API then calls deterministic endpoints after explicit user action.

---

## Reliability And Guardrails

### Failure classes

- duplicate turn
- active run conflict
- invalid input
- model timeout
- model unavailable
- empty candidate set
- invalid structured output
- title grounding failure
- replay window expired
- upstream provider unavailable

### Fallback behavior

If generation fails:

1. prefer deterministic fallback recommendations if available
2. otherwise return a graceful failure state
3. never silently lose the user turn

If discover generation fails:

- serve the last good cached discover payload when possible

### PocketFlow safeguards

- max step count per run
- bounded action set
- per-node retry limits
- explicit fallback paths
- validation before advancing to the next node

### Finalization rules

Go should finalize a run only after receiving a terminal event.

Finalization persists:

- assistant message content
- canonical summary version
- memory proposal records
- final run status and timestamps

Qdrant writes must happen asynchronously after finalization.

---

## Observability

The AI service should emit structured telemetry per run and per node.

Minimum fields:

- `trace_id`
- `run_id`
- `conversation_id`
- `user_id`
- `surface`
- `node_name`
- `model_name`
- `prompt_version`
- `candidate_count`
- `selected_titles`
- `memory_proposal_count`
- `latency_ms`
- `time_to_first_token_ms`
- `token_usage`
- `failure_code`

PocketFlow node boundaries are a natural tracing boundary.

---

## Evaluation

Evaluation should be a first-class part of the AI service, even in v1.

### Offline evaluation areas

- recommendation relevance
- ranking quality
- rationale grounding
- memory extraction precision
- contradiction rate in memory writes
- refinement quality on follow-up turns

### Online evaluation areas

- click-through on recommendation cards
- add-to-watchlist rate
- mark-watched conversion
- block/hide rate
- discover refresh usage
- follow-up dissatisfaction rate
- return usage after recommendations

---

## Implementation Plan

### Phase 1 - service skeleton

- create internal Python AI service
- add FastAPI app and health endpoints
- vendor minimal PocketFlow core into the repo
- add LiteLLM wrapper and Pydantic schemas
- add Redis Streams integration for `run.requested` and run event streams
- add run status persistence and idempotency in Go

### Phase 2 - chat generation path

- add Go conversation endpoints and SSE route
- add `POST /api/v1/chat/turns/{turn_id}/cancel`
- implement PocketFlow chat workflow
- integrate schema-validated recommendation card output
- persist assistant messages, summaries, and memory proposal records in Go

### Phase 3 - vector retrieval

- add Qdrant integration
- embed summaries and memory snippets from persisted records
- add semantic retrieval into `MemoryRetrieveNode`
- keep writes conservative and explicit

### Phase 4 - discover

- implement PocketFlow discover workflow
- add Go discover cache and refresh behavior
- add discover invalidation rules and stale-while-revalidate behavior
- reuse the same recommendation core as chat

### Phase 5 - hardening

- add evaluation harnesses
- improve observability and tracing
- tighten retries, fallbacks, and mobile replay behavior

---

## Open Questions

These are still intentionally open and should be resolved during implementation:

- which exact model becomes the default first-class model behind LiteLLM
- what the minimum curated recommendation corpus should be for launch quality
- how aggressive candidate generation should be for mixed anime/western users
- which embedding model should back the first Qdrant collections
- how much memory visibility should ship in the first chat-backed profile experience

---

## Final Recommendation

Build a small internal Python AI service now.

Use PocketFlow, but use it in the narrow way it is strongest:

- vendor the tiny orchestration core locally
- keep workflows explicit and bounded
- keep Go as the public edge and product source of truth
- use structured memory, summaries, and Qdrant-backed vectors
- use one recommendation core for both Chat and Discover

That path is consistent with Milo's agent-first product direction without prematurely turning v1 into a graph-heavy or framework-heavy system.
