# Milo — Memory Plan

**Version:** 0.1  
**Status:** Target implementation plan  
**Last Updated:** April 2026

---

## 1. Purpose

This document is the implementation plan for Milo's short-term and long-term memory system.

It is a planning doc, not current runtime truth.

Related docs:

- `ARCHITECTURE.md`
- `SCHEMA.md`
- `GO_AI_RUNTIME.md`
- `CHAT_EXPERIENCE.md`
- `MEMORY_AND_RETRIEVAL.md`
- `UX_SURFACES.md`
- `screens/SCREENS.md`

### Non-goals

- no raw transcript embedding store
- no graph DB dependency
- no legacy compatibility layer
- no automatic inferred writes without confirmation in Phase 1
- no full chat replay as memory truth

---

## 2. Final Decisions Summary

- Phase 1 durable memory includes explicit preferences/corrections plus lightweight inferred signals.
- Explicit preference statements write directly when clear.
- Inferred writes require inline confirmation before persistence.
- Long-term memory is tiered: canonical product state, atomic facts, compact summaries, inferred signals, explicit corrections.
- Broad personal context is allowed only with explicit user control.
- Profile/Settings is the primary memory UI, with chat memory cards as the secondary surface.
- Deletes are hard deletes: content, embeddings, and evidence references are removed.
- Postgres is canonical; vector indexes are derived.
- `user_preferences` has been retired in favor of clean memory tables, centered on `memory_facts`.
- Retrieval is hybrid and weighted, not pure vector similarity.
- Short-term memory is bounded session state with compacted summaries and strict caps.

Note: `MEMORY_AND_RETRIEVAL.md` now reflects the final Phase 1 hybrid plan here.

---

## 3. Architecture Overview

```text
Chat / Profile / Settings
  -> memory tool layer
     -> memory service
        -> Postgres canonical tables
             -> derived pgvector index
```

Core shape:

- canonical memory lives in Postgres
- retrieval reads from summaries + facts + current session state
- embeddings are derived, provider-agnostic, and replaceable later
- memory events provide auditability for create/update/reinforce/propose/confirm/delete

Memory tiers:

1. canonical product state
2. atomic facts / preferences
3. compact summaries
4. lightweight inferred signals
5. explicit corrections

---

## 4. Data Model Proposal

### 4.1 Core tables

#### `memory_facts`

Canonical atomic memory row.

Suggested fields:

- `id`
- `user_id`
- `category` — broad category like `anime`, `western`, `recommendation_behavior`, `entertainment_taste`, `broad_personal_context`
- `typed_key` — normalized key for common prefs/facts
- `normalized_value` — normalized value for typed prefs
- `subject` / `predicate` / `object` — optional broad-context shape
- `details_json` — optional structured context
- `sensitivity` — `normal | private | sensitive`
- `source_type` — `explicit | correction | inferred | import | system`
- `source_ids` — references to supporting events/messages/proposals
- `confidence`
- `importance`
- `first_observed_at`
- `last_reinforced_at`
- `created_at`
- `updated_at`
- no soft-delete content fields in Phase 1; deletes remove the row and derived vectors
- `evidence_quote` for explicit statements only

Key rules:

- explicit preference statements create/refresh facts directly
- inferred facts are always proposal-first in Phase 1
- negative prefs are facts too, but only hard constraints when explicit and clearly hard-avoid
- grouped facets are allowed, but facts remain atomic

#### `memory_summaries`

Persisted compact summaries.

Initial summary set: max 5

- `global_taste`
- `anime_taste`
- `western_taste`
- `avoidances`
- `current_context`

Suggested fields:

- `id`
- `user_id`
- `summary_type`
- `summary_text`
- `fact_ids` used in generation
- `version`
- `quality_score`
- `generated_at`
- `refresh_scheduled_at`
- `refreshed_at`
- `created_at`
- `updated_at`

#### `memory_embeddings`

Derived embedding table or embedded vector column.

Suggested fields:

- `id`
- `user_id`
- `memory_fact_id` nullable
- `memory_summary_id` nullable
- `provider`
- `model`
- `dims`
- `embedding vector(dims)`
- `content_hash`
- `source_text_hash`
- `created_at`
- `updated_at`
- `deleted_at`

Notes:

- Postgres + pgvector is canonical for Phase 1
- the retrieval adapter should treat this as a derived index
- provider/model/dims must be stored for future migrations

#### `memory_events`

Audit log for every mutation and proposal.

Suggested event types:

- `create`
- `update`
- `reinforce`
- `propose`
- `confirm`
- `delete`
- `reindex`
- `summarize`
- `compact_session`

Suggested fields:

- `id`
- `user_id`
- `memory_fact_id` nullable
- `memory_summary_id` nullable
- `session_state_id` nullable
- `event_type`
- `source_type`
- `source_ids`
- `actor` — user, assistant, system, tool
- `confidence`
- `payload_json`
- `created_at`

#### `chat_session_states`

Bounded session memory for the active conversation.

Suggested fields:

- `id`
- `user_id`
- `conversation_id`
- `current_intent`
- `active_constraints_json`
- `source_handoff_json`
- `recent_title_decision_ids` limited to 20
- `pending_confirm_actions_json`
- `unresolved_user_questions_json`
- `current_mood_context_json`
- `tool_result_refs_json`
- `candidate_pool_refs_json`
- `last_response_summary`
- `raw_turn_window_json` limited to last 4-6 turns
- `compaction_metadata_json`
- `prompt_budget_pct`
- `last_compacted_at`
- `created_at`
- `updated_at`

#### `memory_proposals` optional

Useful for inferred suggestions awaiting inline confirmation.

Suggested fields:

- `id`
- `user_id`
- `proposed_fact_json`
- `reasoning_json`
- `evidence_message_ids`
- `status` — `pending | confirmed | dismissed | expired`
- `created_at`
- `expires_at`
- `resolved_at`

### 4.2 Indexes and constraints

- `memory_facts`: `(user_id, category, typed_key, normalized_value)` for common prefs
- `memory_facts`: `(user_id, sensitivity, last_reinforced_at desc)`
- `memory_facts`: GIN on `details_json` where useful
- `memory_summaries`: `(user_id, summary_type)` unique
- `memory_embeddings`: `(user_id, memory_fact_id)` and `(user_id, memory_summary_id)`
- `memory_embeddings`: pgvector ANN index on embedding column
- `memory_events`: `(user_id, created_at desc)` and `(memory_fact_id, created_at desc)`
- `chat_session_states`: `(user_id, conversation_id)` unique

### 4.3 Deletion semantics

- hard delete means the row content is removed
- delete embeddings and evidence quotes with the source row
- delete derived cache/index entries as part of the same action
- no content retention in soft-deleted shadow tables
- only audit metadata needed for compliance should remain, and without payload content

### 4.4 Replacement note

`user_preferences` has been retired and replaced by `memory_facts`.

No legacy compatibility layer was added.

---

## 5. Retrieval Adapter Design

Design the retrieval layer as an adapter, not a direct pgvector dependency.

### Interface concepts

- `Embedder` — provider/model/dims aware embedding generator
- `MemoryStore` — canonical CRUD and search surface
- `MemoryRetriever` — ranked retrieval API
- `MemoryRanker` — hybrid scoring policy
- `MemoryIndex` — vector index abstraction

### Swappability goals

- pgvector-first implementation in Postgres
- Qdrant-compatible retrieval adapter later, without changing the caller contract
- canonical data remains in Postgres even if vector storage changes

### Retrieval ranking

Use a weighted ranker with these signals:

- vector similarity
- confidence
- recency
- source
- importance
- category match

Conflict policy:

1. explicit wins
2. then latest/reinforced
3. then highest confidence/importance
4. then category-specific relevance

Negative prefs:

- explicit hard avoid = hard constraint
- softer dislikes = lower rank, not absolute filters

---

## 6. Short-Term Memory / Session State Design

Session state is the active working memory for one conversation.

### Contents

- last 4-6 raw turns only
- compact YAML session summary
- active constraints
- pending confirm actions
- unresolved questions
- candidate pool refs, not full lists
- tool result refs, not raw payloads
- recent title decision ids, max 20

### Compaction policy

Compact when any of these trigger:

- prompt budget exceeds ~55-65%
- after ~8-12 user turns
- meaningful state change occurs
- tool-heavy thread accumulates too much raw state

### Compaction output

Produce a compact YAML summary with:

- `current_intent`
- `active_constraints`
- `source_handoff`
- `recent_decisions`
- `pending_actions`
- `open_questions`
- `mood_context`
- `tool_refs`
- `last_response_summary`

Rules:

- refs only, no full payload blobs
- keep state bounded and cheap to resend
- reuse compacted summaries in subsequent prompt assembly

### Chat transcript policy

- no global raw transcript retrieval
- use recent turns + session summaries by default
- support targeted current-thread lookup only when the user asks about earlier turns in the same chat

---

## 7. Long-Term Memory Write / Extract / Summarize Pipeline

### Write path

1. capture user statement or correction
2. classify as explicit, correction, or inferred candidate
3. if explicit and clear, write immediately
4. if inferred, create proposal and inline confirm card
5. on confirm, persist fact and emit event
6. on dismissal, keep only the proposal/event trail needed for traceability

### Extraction path

- explicit preference statements are highest trust
- direct corrections override prior facts
- broad personal context requires explicit user control and policy fit
- avoid raw transcript mining as a primary source

### Summarization path

Quality-first hybrid summarizer:

1. deterministically select grounded fact candidates
2. pass selected facts plus citations to the LLM
3. compress into summary text with cited fact ids
4. validate against source facts
5. store summary only after validation

Do not cheap out on summary quality.

### Refresh behavior

- summary refresh is debounced and batched
- refresh when facts materially change
- refresh on compaction or user-visible memory edits
- preserve a stable maximum of 5 initial summaries

---

## 8. Tool / API Surface

Phase 1 memory tools:

- `get_memory_context`
- `search_memory`
- `get_memory_fact`
- `list_memory_summaries`
- `record_explicit_memory`
- `propose_inferred_memory`
- `update_memory_fact`
- `delete_memory_fact`
- `refresh_memory_summaries`
- `reindex_memory`
- `compact_session_state`

Tool contract rules:

- inputs are JSON
- outputs are YAML
- writes must emit audit events
- no hard delete without Profile/user-confirmed action
- profile-originated edits may bypass chat confirmation when the user is already in a settings flow

---

## 9. Profile / Settings UX Plan

Memory should be visible and controllable from Profile first.

### Profile-first surfaces

- current taste summaries
- editable facts by category
- visibility labels for normal/private/sensitive
- delete controls with hard-delete confirmation
- source and confidence details for trust

### Chat memory cards

In chat, surface memory cards for:

- show/undo clear explicit preference writes when useful
- confirm inferred memory proposals
- edit or delete a surfaced fact
- jump to Profile/Settings for broader controls

### Broad personal context

Allowed only with explicit user control.

Must be:

- visible
- editable
- deletable
- sensitivity-labeled
- accessible from Profile/Settings

---

## 10. Prompt / Context Assembly Policy

Default prompt budget should stay moderate and bounded.

Use:

- relevant summaries
- top 10-20 facts grouped by category
- current session summary
- recent turns only
- targeted current-thread lookup when requested

Do not use:

- raw global transcript retrieval
- full memory dumps
- uncapped candidate lists
- raw tool payloads

Assembly order:

1. task intent
2. session state
3. relevant summaries
4. ranked memory facts
5. recent conversation turns
6. tool refs / title facts as needed

---

## 11. Privacy / Safety / User-Control Rules

- explicit user control is required for broad personal context
- sensitivity levels: `normal`, `private`, `sensitive`
- category policy can further restrict sensitive memory types
- sensitive facts are explicit-only
- sensitive facts are visible in Profile
- sensitive facts are retrieved only with high relevance
- hard delete removes content and embeddings completely
- no hidden transcript mining for durable memory
- every write path should preserve provenance and auditability

---

## 12. Slice-Wise Implementation Plan

### Slice 1 — Docs update

Scope:

- add this plan
- update `MEMORY_AND_RETRIEVAL.md` to remove explicit-only language and align it to the final Phase 1 hybrid policy
- align `SCHEMA.md` and `ARCHITECTURE.md` language around the new target tables and user-controlled broad context

Acceptance criteria:

- docs agree on hybrid explicit + confirmed inferred memory
- docs reflect `user_preferences` retirement
- docs mention Profile-first visibility and hard delete semantics

Validation commands:

- `grep -n "explicit-only\|inferred\|user_preferences" docs/MEMORY_AND_RETRIEVAL.md docs/SCHEMA.md docs/ARCHITECTURE.md docs/MEMORY_PLAN.md`
- `git diff -- docs/MEMORY_PLAN.md docs/MEMORY_AND_RETRIEVAL.md docs/SCHEMA.md docs/ARCHITECTURE.md`

### Slice 2 — Schema / sqlc

Scope:

- add `memory_facts`, `memory_summaries`, `memory_embeddings`, `memory_events`, `chat_session_states`, optional `memory_proposals`
- add pgvector extension wiring
- add indexes, constraints, and delete semantics
- `user_preferences` has been retired

Acceptance criteria:

- new tables exist with canonical keys and indexes
- delete path removes content + vectors
- schema is Postgres-canonical with no legacy compatibility tables

Validation commands:

- `cd api && go test ./...`
- `cd api && go test ./internal/adapters/postgres/...`
- `git diff --check`

### Slice 3 — Service layer

Scope:

- implement memory service CRUD and audit events
- enforce sensitivity/category policy
- implement explicit-write vs inferred-proposal flow
- implement summary generation/validation pipeline

Acceptance criteria:

- explicit facts persist directly
- inferred writes generate proposals and require confirm
- every mutation emits a memory event

Validation commands:

- `cd api && go test ./...`
- targeted service tests for explicit, inferred, update, delete, summarize

### Slice 4 — Embeddings / retrieval

Scope:

- provider-agnostic embedding interface
- pgvector-backed retrieval
- ranking with similarity, confidence, recency, source, importance, category
- adapter boundary that can later swap to Qdrant

Acceptance criteria:

- retrieval returns ranked facts and summaries from Postgres
- embedding metadata stores provider/model/dims
- adapter contract does not expose pgvector-only assumptions

Validation commands:

- `cd api && go test ./...`
- retrieval ranking tests with deterministic fixtures

### Slice 5 — Memory tools

Scope:

- add the Phase 1 tool surface
- JSON input, YAML output
- add hard-delete guardrails and audit logging

Acceptance criteria:

- tools can read/write/list/search/compact/reindex
- delete requires confirmed action from Profile or user flow
- tool responses include stable ids and summary refs

Validation commands:

- `cd api && go test ./...`
- tool contract tests

### Slice 6 — Session state

Scope:

- store bounded chat session state
- compact after budget/turn triggers
- preserve refs only, not raw payloads

Acceptance criteria:

- session state stays within strict caps
- compaction produces stable YAML summaries
- current-thread lookup works without global transcript retrieval

Validation commands:

- `cd api && go test ./...`
- session compaction tests
- prompt budget tests

### Slice 7 — Profile API / UI

Scope:

- expose memory facts and summaries in Profile/Settings
- add edit/delete controls and sensitivity labels
- support broad personal context visibility and control

Acceptance criteria:

- user can inspect and edit/delete facts from Profile
- sensitive memory is clearly labeled
- controls are reachable without chat-only flows

Validation commands:

- `cd api && go test ./...`
- `cd app && flutter analyze`
- API integration tests
- Flutter widget/integration tests for profile memory cards

### Slice 8 — Chat integration completed

Scope:

- memory proposal cards stream in chat for inferred proposals
- chat uses session state + summaries in prompt assembly
- targeted "earlier in this chat" lookup uses only bounded session state

Acceptance criteria:

- chat uses bounded session memory plus retrieved facts/summaries
- memory confirm cards appear for inferred proposals
- no global raw transcript retrieval is introduced

Validation commands:

- `cd api && go test ./...`
- chat integration tests
- prompt assembly snapshot tests

### Slice 9 — Cleanup / replacement of `user_preferences` completed

Scope:

- reads/writes have been migrated off `user_preferences`
- dead code paths and docs that described it as canonical were removed
- no legacy compatibility layer exists

Acceptance criteria:

- all memory reads use new tables
- `user_preferences` is no longer the source of truth
- docs no longer claim explicit-only memory policy

Validation commands:

- repo-wide grep for `user_preferences`
- `cd api && go test ./...`

---

## 13. Open Questions / Risks

- how aggressive should the category policy be for sensitive broad-context facts
- what exact inline confirmation UX best balances trust and speed
- how to keep summary quality high while staying debounced and batched
- how to prevent noisy inferred signals from polluting ranked retrieval
- whether `memory_proposals` should exist as a durable table or remain a transient service artifact
- how much of Profile memory editing should be available offline on mobile

---

## 14. Next Documentation Follow-Ups

- keep `MEMORY_AND_RETRIEVAL.md` aligned with this plan as implementation details land
- update `SCHEMA.md` once the new memory tables are finalized
- update Profile/Chat UX docs again when memory management screens and cards are implemented
