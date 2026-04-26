# Milo — Memory And Retrieval

**Version:** 1.0  
**Status:** Target state, aligned to final AI plan  
**Last Updated:** April 2026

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
- memory should be explicit and inspectable
- Phase 1 memory writes come only from explicit prefs and direct corrections
- no automatic transcript-to-memory promotion in Phase 1
- watch history, imports, and ratings may improve recommendations as inputs, but they do not become durable AI memory writes in Phase 1
- memory summaries are persisted compact summaries, not full transcript recall

---

## 3. Memory Write Scope

Phase 1 writes may come from:

- explicit preference statements
- direct correction from the user

Phase 1 does not write from:

- raw assistant inference alone
- hidden transcript mining
- speculative long-term memory extraction

---

## 4. Retrieval Scope

Semantic retrieval in Phase 1 should use:

- title facts
- memory summaries

It should not depend on raw transcripts as the primary retrieval source.

Provider-backed lookups may refresh factual context, but they are not the primary memory surface.

---

## 5. Storage And Retrieval Layer

- Postgres stores the canonical data
- pgvector in Postgres handles Phase 1 semantic retrieval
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

User-facing memory summaries should be:

- short
- persisted compact summaries
- editable through explicit confirmation where appropriate
- aligned with actual stored product state

---

## 8. What Not To Promise Yet

- full transcript recall
- automatic durable memory extraction from chat
- graph DB-backed recall system
- perfect semantic coverage of every prior conversation

---

## 9. Schema Alignment

If the schema lags this target, treat this as the plan and `SCHEMA.md` as the honest current state.
