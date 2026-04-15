# Milo — Vector Retrieval Pipeline

**Version:** 0.2
**Status:** Target-state subsystem design
**Last Updated:** April 2026

---

## 1. Purpose

This document defines Milo's vector retrieval subsystem.

It replaces earlier planning that assumed conversation memory pipelines and collection design without clearly separating canonical truth from derived retrieval.

This document owns:

- vector store purpose and boundaries
- collection design
- embedding document construction
- indexing/update triggers
- retrieval patterns
- operational and migration guidance

This document assumes memory-tier rules from [AI_MEMORY.md](./AI_MEMORY.md).

---

## 2. Current Reality Vs Target State

### Current reality

- Qdrant is not live in runtime code
- vector retrieval is not part of current chat or Discover path
- structured memory in PostgreSQL is current truth

### Target state

Qdrant-backed semantic retrieval supports:

- title similarity
- semantic taste expansion
- conversation recall
- rationale grounding

Vector retrieval improves quality. It does not replace canonical product truth.

---

## 3. Design Principles

1. **Canonical data stays outside Qdrant.** Vector store is retrieval layer, not primary database.
2. **Collections reflect retrieval jobs, not raw table mirroring.**
3. **Hybrid retrieval beats pure vector retrieval.** Structured filters from Go should remain first-class.
4. **Embeddings must be reproducible and versioned.**
5. **Quality matters more than indexing everything immediately.**

---

## 4. Collection Strategy

Recommended initial collections:

### `titles`

Purpose:

- title-to-title similarity
- preference-to-title matching
- recommendation expansion

Suggested payload fields:

- `unified_title_id`
- `canonical_name`
- `title_type`
- `year`
- `genres[]`
- `themes[]`
- `provider_refs`
- `embedding_version`

### `preference_memory`

Purpose:

- semantic lookup of durable and candidate taste memory
- similarity between user taste statements and title/theme spaces

Suggested payload fields:

- `memory_id`
- `user_id`
- `memory_type`
- `value`
- `confidence_tier`
- `source`
- `is_durable`
- `embedding_version`

### `conversation_chunks`

Purpose:

- chat recall and continuity
- similar past discussion retrieval

Suggested payload fields:

- `chunk_id`
- `user_id`
- `conversation_id`
- `turn_start`
- `turn_end`
- `summary_text`
- `created_at`
- `embedding_version`

Optional later collection:

### `rationale_examples`

Purpose:

- store internally-curated examples for style/grounding retrieval
- keep recommendation rationale quality consistent

---

## 5. Embedding Model Strategy

Use LiteLLM abstraction so embedding vendor can change without rewriting subsystem shape.

Recommended starting point:

- default class: low-cost general embedding model
- single embedding dimension across collections initially
- strict `embedding_version` field in payload for migration control

### Migration rule

Changing embedding model requires:

1. create new versioned collections or dual-write path
2. re-embed corpus in background
3. validate retrieval quality
4. atomically switch readers
5. retire old version after validation

---

## 6. Document Construction

### Title embedding document

Each title embedding should combine:

- canonical name
- synopsis
- genres
- themes
- creators/studio where available
- relevant tonal/content-warning descriptors where useful

Goal: represent semantic viewing experience, not just metadata labels.

### Preference-memory embedding document

Represent normalized user taste in natural language such as:

- “User prefers slow-burn pacing”
- “User avoids isekai with overpowered protagonists”
- “User responds well to revenge stories with historical settings”

Use durable normalized preference statements, not raw noisy event dumps.

### Conversation chunk embedding document

Use compact summaries or bounded chunks, not full raw transcripts when avoidable.

Include:

- key user asks
- key assistant recommendations
- major preference changes or corrections
- major accepted/rejected titles

---

## 7. Indexing And Update Triggers

### Title triggers

- new canonical title created
- metadata materially enriched
- major synopsis/theme/creator update

### Preference-memory triggers

- durable preference written or updated
- candidate memory promoted or reversed

### Conversation chunk triggers

- conversation reaches stable summary point
- conversation closes or is compacted

### Rule

Do not embed every tiny state change immediately if it creates noisy churn. Prefer summary-level or durable-state-triggered updates.

---

## 8. Retrieval Patterns

### Pattern 1 — title similarity

Use for:

- “something like Cowboy Bebop but darker”
- adjacent title expansion from known anchor

Flow:

1. resolve anchor title in Go
2. fetch title vector
3. apply semantic modifier embedding if needed
4. filter results by content intent, blocks, watched state, title type

### Pattern 2 — preference-to-title matching

Use for:

- cold-to-warm recommendation assistance
- Discover exploration section support

Flow:

1. build user memory snapshot
2. optionally compose query from top durable preferences
3. retrieve semantically aligned titles
4. apply structured filters in Go

### Pattern 3 — conversation recall

Use for:

- chat continuity
- long-range preference recall
- contradiction detection support

Flow:

1. build retrieval query from current turn + recent context
2. search `conversation_chunks` scoped to `user_id`
3. use top few grounded hits only
4. never treat retrieval hit as canonical truth without structured support

### Pattern 4 — hybrid retrieval

Use for:

- mixed semantic + metadata search
- explanation support with explicit filters

Rule:

Hybrid retrieval should be default. Vector search without structured filters is usually too loose for Milo's product needs.

---

## 9. Query Governance

### Hard filters always applied outside vector similarity

- blocked titles
- content intent constraints
- title-type constraints
- user-scoped retrieval for user memory/conversation data

### Soft signals may use vector ranking

- tone similarity
- semantic theme adjacency
- novelty exploration
- style or creator-adjacent expansion

---

## 10. Freshness And Deletion

### Freshness

- vector documents may lag canonical truth briefly
- readers should tolerate slightly stale vector hits
- stale vector hit must still pass canonical truth checks before final use

### Deletion

- account deletion must delete or tombstone user-scoped vector records
- title deletions or merges must re-map or remove related title vectors

---

## 11. Operational Guidance

### What to optimize first

- retrieval quality on top titles and strongest user preferences
- user-scoped filtering correctness
- latency under small bounded result sets

### What not to optimize first

- indexing massive catalog mirrors
- exotic multi-vector setups
- heavy background worker complexity before online retrieval proves useful

### Monitoring suggestions

- query latency p50/p95
- vector miss rate by retrieval type
- stale-hit discard rate
- re-embedding backlog
- retrieval usefulness rate in chat/discover runs

---

## 12. Final Recommendation

Build vector retrieval as **bounded semantic infrastructure**, not as magical memory source.

If Milo keeps canonical truth in Go/PostgreSQL and uses vectors for targeted expansion, vector retrieval will improve quality without destabilizing product behavior.
