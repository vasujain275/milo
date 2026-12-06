# Milo — Memory And Retrieval

**Version:** 1.0  
**Status:** Historical pre-SIMKL design
**Last Updated:** April 2026

This is a historical design document; current saved-thread preference writes require confirmation when Taste memory is enabled. See the [conversation API](../api/docs/conversation.md) and [taste-preferences API](../api/docs/taste_preferences.md).

---

## 1. Purpose

This document defines Milo's Phase 1 memory and retrieval rules.

Related docs:

- `MILO.md`
- `ARCHITECTURE.md`
- `GO_AI_RUNTIME.md`
- `CHAT_EXPERIENCE.md`
- `DISCOVER_SURFACE.md`
- `SCHEMA.md`

---

## 2. Memory Philosophy

- Postgres is canonical product truth
- Phase 1 durable memory = explicit preference/correction writes plus lightweight inferred signals only after inline or user confirmation
- clear explicit preference statements and direct corrections require Taste Memory consent and a separate proposal confirmation before persistence
- inferred writes are proposal-first and require confirmation before persistence
- no automatic raw transcript mining
- no global raw transcript semantic retrieval
- memory summaries are compact, persisted summaries, not full transcript recall
- runtime memory now uses `memory_facts` as canonical taste memory; `user_preferences` has been retired from the schema and query layer

---

## 3. Memory Write Scope

Phase 1 writes may come from:

- explicit preference statements after the user confirms a Taste Memory proposal
- direct corrections after the user confirms a proposal tied to the existing preference
- inferred signals only after the user confirms an inline proposal; the current typed-discussion reaction path does not infer a durable preference

Confirmed writes preserve provenance: explicit statements use `user_explicit`, corrections use `user_correction`, and inferred statements use `confirmed_inference`.

Phase 1 does not write from:

- raw assistant inference alone
- a title-specific viewing reaction such as “I liked this episode,” which stays in the discussion thread and does not establish a general preference
- hidden transcript mining
- speculative long-term memory extraction
- global raw transcript replay

Go/runtime layers may prepare inferred memory proposals, but Postgres-backed product services own persistence.

---

## 4. Retrieval Scope

Short-term continuity should use:

- recent turns
- session summaries
- targeted current-thread lookup when the user asks about earlier turns in the same chat

Semantic retrieval in Phase 1 should use:

- title facts
- memory summaries

It should not depend on raw transcripts as the primary retrieval source.

Provider-backed lookups may refresh factual context, but they are not the primary memory surface.

---

## 5. Storage And Retrieval Layer

- Postgres stores the canonical data
- pgvector in Postgres is the planned Phase 1 semantic retrieval layer; a cosine-distance search query exists (`queries/memory.sql`), but no embedder is wired in production (`memory.NewService(queries, dbPool, nil)`), so no embeddings are written and live retrieval ranks lexically only
- typed-graph-in-Postgres layers should stay in Postgres, not a separate graph DB for now
- `provider_api_cache` stores raw TMDb/AniList request/response snapshots for bounded, read-only provider knowledge tools
- `title_metadata_cache` stores normalized provider-native title projections cached from provider responses
- provider cache keys and request JSON must not expose secrets or OAuth tokens

---

## 6. Ranking Rule

Use a deterministic ranker first, then let the model explain.

This preserves trust and makes debugging easier.

---

## 7. Memory Visibility

Memory should be visible and controllable from Profile/Settings first.

User-facing memory should be:

- short
- persisted compact summaries
- editable and deletable in Profile/Settings
- secondary in chat via memory cards
- aligned with actual stored product state

Hard delete means content and embeddings are removed.

---

## 8. What Not To Promise Yet

- full transcript recall
- automatic durable memory extraction from chat
- graph DB-backed recall system
- perfect semantic coverage of every prior conversation
- `memory_facts` tables already exist in the implemented schema

---

## 9. Schema Alignment

If the schema lags this target, treat this as the plan and `SCHEMA.md` as the honest current state.
