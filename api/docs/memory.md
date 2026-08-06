# memory — the long-term memory subsystem (facts, summaries, embeddings, session state)

> `internal/memory/` implements Milo's durable user memory: structured **facts** (preferences, avoidances, personal context), **proposals** (inferred facts that need user confirmation before persisting), **summaries** (per-category compressions of facts), **embeddings** (optional pgvector semantic index over facts/summaries), and **session state** (per-conversation rolling context that chat compacts when the prompt budget runs out). It is the single owner of all `memory_*` / `chat_session_states` tables and is consumed by chat (`internal/chat`), the agent tool registry (`internal/agent`), profile readback (`internal/profile`), and onboarding (`internal/onboarding`).
> Status note: actively used by chat, agent tools, profile, and onboarding. The vector-embedding half is wired (storage + query + ranker) but **no embedder is configured in production** — see Gotchas §7.1.

## 1. Overview

The memory package is the backend's answer to "what does this user like, dislike, and want right now?". Everything is stored per-user in Postgres; the service layer (`service.go`) is the only code that writes it. Facts are the atom: a fact is one structured preference with a category, an optional typed key/value pair (e.g. `anime.genre` = `sci-fi`), an optional subject/predicate/object triple, sensitivity, source type, confidence and importance scores, evidence, and first/last-observed timestamps. The schema enforces a partial unique index on `(user_id, category, typed_key, normalized_value)` so typed facts dedupe on insert (`00004_memory_foundation.sql:53-55`, `queries/memory.sql:1-22`); the service additionally treats "same category + same subject/predicate/object/details" as a match for untyped facts (`service.go:606-617`).

Writes are gated by trust level. Explicit facts (user said it, a correction, an import, or system data) persist immediately via `RecordExplicitMemory` (`service.go:110`). Inferred facts — things the assistant guesses — never persist directly: `ProposeInferredMemory` (`service.go:185`) creates a `memory_proposals` row in `pending` status, and it becomes a fact only when the user confirms it (`ConfirmProposal`, `service.go:217`) or is discarded (`DismissProposal`, `service.go:278`). Every mutation writes an audit row to `memory_events` with an actor (`user`/`assistant`/`system`) and a JSON payload (`service.go:483-533`); the delete event deliberately strips fact content (`service.go:341-359`, asserted in `service_test.go:414-439`).

Summaries compress facts per type (`global_taste`, `anime_taste`, `western_taste`, `avoidances`, `current_context`). `RefreshMemorySummaries` (`service.go:399`) selects the facts belonging to each summary type (`service.go:754-770`), hands them to a `SummaryGenerator`, validates that every cited fact ID is in the selected set (`service.go:742-752`), and upserts the summary with an incrementing version. The only generator shipped is `TemplateSummaryGenerator` (`generator.go:12`) — a deterministic template, not an LLM — and `NewService` installs it when the caller passes nil (`service.go:99-101`).

Retrieval is two-tier. `Retrieve` (`retrieval.go:84`) lists all of the user's facts and summaries, optionally queries the pgvector index for cosine distances (`SearchMemoryEmbeddings`, `queries/memory.sql:148-166`), then ranks the candidates with `DefaultMemoryRanker` (`ranking.go:12`) using a deterministic weighted formula (vector similarity, confidence/importance, recency, source-type boost, category keyword match, sensitivity penalty; in the vector path facts/summaries with no hit are dropped — retrieval.go:146-154 — and only with no embedder does it rank every fact and summary). `GetMemoryContext` (`context.go:33`) is the bounded variant used by chat: it clamps the limit to 1–20 (`context.go:140-148`) and, when vector retrieval comes up empty, falls back to a plain recency-sorted list with `fallback:list` reasons (`context.go:37-88`). Chat injects that JSON into the agent prompt at the start of every run (`internal/chat/service.go:340-350`), and the agent exposes memory as tools (`internal/agent/memory_tools.go`).

Session state (`session_state.go`) is a per-`(user, conversation)` JSONB blob of rolling context: current intent, active constraints, source handoff, recent title decisions, pending confirm actions, unresolved questions, mood, tool-result/candidate-pool refs, last response summary, a raw turn window (capped at 6 turns, `session_state.go:19`), compaction metadata, and a prompt budget percentage. After every chat completion chat calls `UpsertSessionState` (`internal/chat/service.go:638`) and then `ShouldCompactSession` (`session_state.go:71`); if the budget or turn thresholds trip, chat calls `CompactSessionStateForConversation` (`session_state.go:87`), which pulls the memory context, writes a compact summary, and stores fact/summary refs plus metadata back into the state row.

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/memory/service.go` | 1000 | The `Service`: fact/proposal/summary CRUD, validation, event emission, transaction runner, pgtype/json helpers, the `Store`/`TxRunner`/`SummaryGenerator` interfaces |
| `internal/memory/types.go` | 277 | All public domain types: `Fact`, `FactInput`, `FactUpdate`, `Proposal`, `Summary`, session-state structs, and the category/sensitivity/source-type/event-type/summary-type/proposal-status constants (aliased to the pg enums) |
| `internal/memory/session_state.go` | 417 | Session-state read/write/merge/delete, compaction-trigger logic, list-cap helpers, and the `SessionCompactionResult`-persisting compaction flow |
| `internal/memory/embedding.go` | 425 | Embedding plumbing: `Embedder`/`MemoryIndex`/`MemoryRanker` interfaces, text-building for facts/summaries, content hashing, scoring math (similarity, token overlap, recency, source/category boosts), and validation (1536 dims) |
| `internal/memory/context.go` | 204 | The memory-context builder: `GetMemoryContext`/`SearchMemory` (with list fallback), `ReindexUser`, summary listing, limit clamping, compaction summary labels |
| `internal/memory/retrieval.go` | 224 | `Retrieve` (full ranked retrieval), `IndexFact`/`IndexSummary` (embed, delete old, upsert) |
| `internal/memory/postgres_store.go` | 108 | `postgresStore` and `postgresMemoryIndex`: thin adapters from the sqlc-generated `postgres.Queries` to the package interfaces, plus pgvector conversions |
| `internal/memory/ranking.go` | 95 | `DefaultMemoryRanker`: the deterministic fact/summary scoring formula |
| `internal/memory/generator.go` | 63 | `TemplateSummaryGenerator`: template-based summary generation (no LLM) |
| `internal/memory/service_test.go` | 559 | Unit tests with an in-memory `fakeStore`: fact lifecycle, proposal lifecycle, validation rules, summary refresh, delete-payload stripping |
| `internal/memory/retrieval_test.go` | 214 | Index/retrieve tests with `fakeEmbedder`/`fakeIndex`: embedding metadata, ranking order (explicit > inferred, avoidances first, recency), dims rejection, pgvector type-leak guard |
| `internal/memory/session_state_test.go` | 230 | `ShouldCompactSession` thresholds, upsert ensures conversation first, list caps, merge semantics, compaction persistence |
| `internal/memory/context_test.go` | 82 | Summary sort order, bounded `GetMemoryContext`, compaction summary/refs, `ReindexUser` config error |

Generated code (not documented individually, per contract): `internal/adapters/postgres/memory.sql.go`, `models.go`, `querier.go` — generated by sqlc from `internal/adapters/postgres/queries/memory.sql`, do not edit.

## 3. Key flows

### Flow 1: Explicit fact lifecycle (create → reinforce → update → delete)

```
Agent tool / onboarding / (future HTTP)
   │  FactInput
   ▼
RecordExplicitMemory (service.go:110)
   │  validateFactInput (service.go:535) — sensitivity ∈ {normal,private,sensitive},
   │    source_type ∈ {explicit,correction,import,system} (inferred rejected, service.go:113-118),
   │    confidence/importance ∈ [0,1] (service.go:581), typed_key ⟺ normalized_value both-or-neither
   │    (service.go:566), broad_personal_context needs evidence_quote or source_ids (service.go:556-558)
   │  withTx (service.go:461) — single transaction via pgxTxRunner (service.go:76)
   ▼
ListMemoryFactsForUser (queries/memory.sql:45)
   │  matchFact (service.go:597): same category + (typed key/value OR subject/predicate/object/details)
   ├─ existing? ──► UpdateMemoryFact (queries/memory.sql:57) with FirstObservedAt kept,
   │                 LastReinforcedAt=now (service.go:128-151) → emitFactEvent(EventTypeReinforce,
   │                 "explicit reinforcement", service.go:152-158)
   └─ new? ───────► UpsertMemoryFact (queries/memory.sql:1) — partial unique index
                     (user_id,category,typed_key,normalized_value) dedupes at the DB too;
                     first_observed_at=LEAST, last_reinforced_at=GREATEST on conflict (memory.sql:34-35)
                     → emitFactEvent(EventTypeCreate, service.go:172-181)
```

- **Update** — `UpdateMemoryFact` (`service.go:299`): reads the fact, merges only the non-nil `FactUpdate` fields via `mergeFact` (`service.go:619`), re-validates the merged result, writes with `FirstObservedAt` preserved and `LastReinforcedAt=now`, emits `EventTypeUpdate` (`service.go:335-338`). Used by profile PATCH (`internal/profile/service.go:97-102`) and the agent `update_memory_fact` tool (`internal/agent/memory_tools.go:248`).
- **Delete** — `DeleteMemoryFact` (`service.go:341`): **requires `confirmed=true`** (`errDeleteNotConfirmed`, `service.go:26`, guard at `service.go:343`), deletes the fact's embeddings first (`DeleteMemoryEmbeddingsForFact`, `queries/memory.sql:168`), then the fact (`queries/memory.sql:79`), then emits a delete event whose payload contains only `fact_id` + `operation` — no fact content (`service.go:356-358`, asserted at `service_test.go:414-439`).
- **Reinforce vs. new** — repeated identical explicit writes never create duplicates: the service matches (`service.go:597-604`) and reinforces, and the SQL partial-unique-index `DO UPDATE` branch (`queries/memory.sql:9-22`) is the same safety net for typed facts.

### Flow 2: Inferred proposals (propose → confirm / dismiss)

```
Agent tool (propose_inferred_memory, memory_tools.go:221)   User (profile confirm/dismiss)
   │  FactInput, SourceType=inferred required (service.go:189-191)      │
   ▼                                                                     │
ProposeInferredMemory (service.go:185)                                   │
   │  validateFactInput(input, inferred=true): source_type MUST be       │
   │    inferred (service.go:189-191), sensitive rejected (service.go:192-194, 560-562)
   │  CreateMemoryProposal (queries/memory.sql:249) status=pending       │
   │  → emitProposalEvent(EventTypePropose, actor="assistant") (service.go:206-212)
   ▼                                                                     │
memory_proposals (pending)                                               │
   │                                                                     │
   ├─────────────────────────────────────────────────────────────────────┤
   │  ConfirmProposal (service.go:217)          │  DismissProposal (service.go:278)
   │    status must be pending (service.go:224-226)  │  status must be pending (service.go:284-286)
   │    re-validates proposal fact (service.go:231-238) │  UpdateMemoryProposalStatus→dismissed (queries/memory.sql:274)
   │    UpsertMemoryFact → new fact (service.go:241-266) │  emitProposalEvent(EventTypeUpdate,
   │    UpdateMemoryProposalStatus→confirmed (service.go:268-274) │      operation="dismiss_proposal") (service.go:295-296)
   │    emitProposalEvent(EventTypeConfirm) + emitFactEvent(EventTypeCreate) (service.go:275-279)
```

No fact row is created while a proposal is pending (asserted in `service_test.go:331-361`). Proposals can be expired at the DB level (`status='expired'` exists in the enum, `00004_memory_foundation.sql:27`), and `ListPendingMemoryProposals` (`queries/memory.sql:268`) is available for sweeps, but no expiry job exists in code. The agent's `propose_inferred_memory` tool is the only producer; confirm/dismiss are only reachable through the profile API (`cmd/api.go:201-202`).

### Flow 3: Summary refresh (facts → generate → validate → upsert → event)

```
Agent tool refresh_memory_summaries (memory_tools.go:285)  (no types given → all five defaults, service.go:401-404)
   ▼
RefreshMemorySummaries (service.go:399)
   │  ListMemoryFactsForUser + ListMemorySummaries (service.go:405-410)
   │  per requested type (unsupported type → errInvalidSummaryType, service.go:417-419):
   │    selectFactsForSummaryType (service.go:754): category allow-list per type (service.go:772)
   │    generator.Generate (SummaryGenerateRequest{UserID, SummaryType, Facts}) — service.go:424-428
   │    validateSummaryOutput (service.go:742): non-blank text + every cited fact ID must be in the
   │      selected set, else errInvalidSummaryCitation (service.go:748)
   │    version = existing+1 or 1 (service.go:435-438)
   │    UpsertMemorySummary (queries/memory.sql:84) — ON CONFLICT (user_id, summary_type) (memory.sql:98-108)
   │    emitSummaryEvent(EventTypeSummarize, actor="system", source_ids = cited fact UUIDs, confidence=quality) (service.go:454-455, 515-533)
```

The shipped generator `TemplateSummaryGenerator.Generate` (`generator.go:14`) sorts facts by recency, renders each as `typed_key=value` or `subject predicate object` (`generator.go:35-53`), joins them into `"<type>: f1; f2; ..."` (or `"<type>: no grounded facts yet"`), cites every fact it used, and scores quality as `0.5 + 0.1×min(count,5)` (`generator.go:55-61`). The citation validation exists so an LLM generator can never cite facts outside the summary's category scope.

### Flow 4: Embeddings and retrieval (index → search → rank → inject)

```
IndexFact (retrieval.go:14) / IndexSummary (retrieval.go:49)   ← ReindexUser (context.go:101) loops all user facts+summaries
   │  BuildEmbeddingText (embedding.go:134): "fact" or "summary" key=value lines
   │    (embedding.go:155-184) — deterministic, includes category, typed key/value,
   │    sensitivity, source, scores, timestamps, evidence, details JSON
   │  embedder.Embed (Embedder interface, embedding.go:34) — MUST return 1536 floats (embedding.go:19, 240-248)
   │  DeleteMemoryEmbeddingsFor{Fact,Summary} (queries/memory.sql:168,172) — replace, not append
   │  UpsertMemoryEmbedding (queries/memory.sql:121) — ON CONFLICT (user_id, content_hash) (memory.sql:135-145)
   ▼
memory_embeddings (vector(1536), CHECK exactly-one-source, CHECK dims=1536 — 00004_memory_foundation.sql:81-99)

Retrieve (retrieval.go:84)  ← GetMemoryContext (context.go:33) / SearchMemory (context.go:29)
   │  list ALL facts+summaries (retrieval.go:103-111); limit default 5 (retrieval.go:97-99)
   │  if options carry a provider/model/dims (retrieval.go:88-91):
   │    embed the query, SearchMemoryEmbeddings (queries/memory.sql:148) — cosine distance
   │      `embedding <=> $5`, limit = 3× requested (retrieval.go:131); ANN index intentionally omitted
   │      (queries/memory.sql:147 comment)
   │  distance map per fact/summary; rank facts/summaries with a vector hit (or all of them
   │    when there are no hits / no embedder — retrieval.go:146-154):
   │    DefaultMemoryRanker.RankFact (ranking.go:12):
   │      +0.45×similarity(1−dist/2) (embedding.go:267-282)   [+reason "vector_distance"]
   │      +0.12×(0.18·confidence+0.22·importance) (ranking.go:24-27, embedding.go:392-394)
   │      +0.08×recency(1/(1+days/30) of last_reinforced_at) (ranking.go:28-34, embedding.go:320-329)
   │      +source boost: explicit .16, correction .12, import .06, system .04, inferred 0 (ranking.go:36-41, embedding.go:331-346)
   │      +0.2 category-keyword match (0.25 for avoidances) (ranking.go:43-46, embedding.go:348-367)
   │      −0.03 if sensitive (ranking.go:48-52)
   │    RankSummary (ranking.go:55): 0.45×similarity + 0.15×text overlap (embedding.go:301-318)
   │      + 0.12×quality + 0.08×recency(refreshed_or_generated)
   │  interleave facts+summaries by score, take top `limit` (retrieval.go:211-223)
   ▼
GetMemoryContext (context.go:33): empty result + includeFallback → recency-sorted list,
   reasons=["fallback:list"] (context.go:76, 82); limit clamped to 1..20 (context.go:140-148)
   ▼
chat injects the JSON retrieval result into the agent prompt (internal/chat/service.go:340-350);
the agent can also call get_memory_context / search_memory / reindex_memory tools (internal/agent/memory_tools.go:73, 100, 309)
```

When no embedder is configured (production default, see §7.1), `Retrieve` ranks with `distance=nil` for everything: the score is purely confidence/importance + recency + source boost + category match. That path is fully covered by `TestRetrieveRanksExplicitAndAvoidances` and `TestRetrieveExplicitBeatsInferredWhenSimilar` (`retrieval_test.go:110-170`).

### Flow 5: Session state (chat completion → upsert → compaction)

```
chat run completes (internal/chat/service.go:326, 404)
   ▼
recordCompletedSessionState (internal/chat/service.go:586)
   │  GetSessionState (session_state.go:28); pgx.ErrNoRows treated as empty state (session_state.go:55-56)
   │  append user+assistant SessionTurn, cap raw turns (internal/chat/service.go:606-611)
   │  SessionStateInput carrying all rolling fields + last_response_summary + prompt budget
   │    estimateSessionPromptBudgetPct (internal/chat/service.go:699)
   ▼
UpsertSessionState (session_state.go:39)
   │  EnsureConversation (queries/memory.sql:282) — conversations row must exist (FK, 00004_memory_foundation.sql:128)
   │  normalizeSessionStateInput (session_state.go:308): caps lists — 6 raw turns (session_state.go:19),
   │    20 recent title decisions (session_state.go:20), 20 refs/actions/constraints/questions (session_state.go:21),
   │    prompt_budget clamped to [0,1] (session_state.go:320-325)
   │  UpsertChatSessionState (queries/memory.sql:199) — ON CONFLICT (user_id, conversation_id)
   ▼
ShouldCompactSession (session_state.go:71) — true if: meaningful change (handoff/title decision/
   confirm action, internal/chat/service.go:646) OR budget ≥ 0.65 OR (budget ≥ 0.55 AND ≥ 8 user turns)
   OR ≥ 12 user turns (session_state.go:72-84)
   ▼ (if true)
CompactSessionStateForConversation (session_state.go:87)  ← internal/chat/service.go:650
   │  GetMemoryContext(query, limit=10) (session_state.go:89)
   │  compactSessionSummary (context.go:165): "compact session state [for <query>]: <3 fact labels>; <2 summary types>"
   │  refs: fact IDs + summary IDs → SessionRef{type:"fact"|"summary"} (session_state.go:370-379)
   │  new state input: LastResponseSummary=summary, ToolResultRefs=CandidatePoolRefs=refs,
   │    RawTurnWindow kept (capped 6), CompactionMetadata={query,limit,summary,fact_refs,summary_refs,created_at}
   │    (session_state.go:381-391), LastCompactedAt=now
   │  UpsertSessionState again (session_state.go:133-136)
```

`CompactSessionState` (`session_state.go:142`) is the same computation without persisting — it is what the agent's `compact_session_state` tool returns (a `SessionCompactionResult`, `context.go:90`).

## 4. Key types

### `Fact` (types.go:75-95) and `FactInput` (types.go:97-111)
The core memory atom. `FactInput` is the write shape (no IDs/timestamps); `Fact` is the persisted shape. Fields: `Category`, the optional pair `TypedKey`+`NormalizedValue` (must both be set or both nil — `service.go:566-579`), the optional `Subject`/`Predicate`/`Object` triple, free-form `Details json.RawMessage`, `Sensitivity`, `SourceType`, `SourceIDs []string` (message IDs etc.), `Confidence`/`Importance float32` (both must be in [0,1], DB CHECK too — `00004_memory_foundation.sql:49-50`), `EvidenceQuote`, `FirstObservedAt`, `LastReinforcedAt`, `CreatedAt`, `UpdatedAt`. Created in `service.go` flows, consumed by chat (embedded in retrieval results), profile readback, and the embedding text builder (`embedding.go:155`).

### `Category` and the enum aliases (types.go:11-22, 24-73)
`Category` is a plain string with 8 constants (`anime_taste`, `western_taste`, `avoidances`, `current_context`, `global_taste`, `broad_personal_context`, `recommendation_behavior`, `entertainment_taste` — types.go:13-21). `Sensitivity`, `SourceType`, `EventType`, `SummaryType`, `ProposalStatus` are **type aliases** to the sqlc-generated pg enums (types.go:24-32), and the constants mirror the DB enum members (types.go:34-73; DB enums at `00004_memory_foundation.sql:7-27`). `EventTypeCompactSession` exists in the enum but no code emits it.

### `Proposal` (types.go:137-147) and `ProposalInput` (types.go:149-154)
A pending inferred fact: the full `FactInput` JSON snapshot (`proposed_fact_json`), optional `Reasoning` JSON, `EvidenceMessageIDs`, `Status` (pending/confirmed/dismissed/expired), `ExpiresAt`, `ResolvedAt`. `ProposalInput`/`ProposalResult` (types.go:156-159) exist but are unused by current flows — the agent writes proposals directly via `ProposeInferredMemory`, and `ProposalResult` has no producer.

### `Summary` (types.go:161-174) and `GeneratedSummary` (types.go:186-191)
One row per `(user, summary_type)` (DB unique constraint, `00004_memory_foundation.sql:75`). `SummaryText`, cited `FactIDs []uuid.UUID` (stored as JSON array of strings, `service.go:849-858`), `Version` (incremented per refresh, `service.go:435-438`), `QualityScore`, `GeneratedAt`, `RefreshScheduledAt` (always written null by the current refresh path — `service.go:448`), `RefreshedAt`. `SummaryGenerateRequest` (types.go:180-184) is the generator input.

### `SessionState` / `SessionStateInput` / `SessionStateUpdate` (types.go:223-277)
Per-conversation rolling context. `SessionState` is the full read shape (includes `ID`/`UserID`/`ConversationID`/timestamps); `SessionStateInput` is the full-write shape (Upsert overwrites every column, `queries/memory.sql:199-237`); `SessionStateUpdate` is the partial-merge shape consumed only by `UpdateSessionState` (`session_state.go:54`), which is currently unused by production callers. Supporting value types: `SessionHandoff` (types.go:193-197), `SessionActionRef` (types.go:199-203), `SessionMoodContext` (types.go:205-209), `SessionRef` (types.go:211-215), `SessionTurn` (types.go:217-221). All JSONB columns default to `[]`/`{}` in the schema (`00004_memory_foundation.sql:130-140`).

### Interfaces (service.go:30-58, embedding.go:34-50, context.go)
- `Store` (service.go:30-50) — 19 sqlc-backed methods; implemented by `postgresStore` (`postgres_store.go:12-14`), faked by `fakeStore` in tests.
- `TxRunner` (service.go:52-54) — `WithinTx(ctx, fn(Store) error)`; implemented by `pgxTxRunner` (`service.go:71-89`): begin → `fn` on a tx-bound store → commit, rollback deferred.
- `SummaryGenerator` (service.go:56-58) — `Generate(ctx, SummaryGenerateRequest) (GeneratedSummary, error)`; implemented by `TemplateSummaryGenerator` (generator.go:12) and the test-only `SummaryGeneratorFunc` (service_test.go:553-556).
- `Embedder` (embedding.go:34-36), `MemoryIndex` (embedding.go:38-41), `MemoryRanker` (embedding.go:47-50), `MemoryRetriever` (embedding.go:43-45) — the pluggable semantic layer; `MemoryIndex` is implemented by `postgresMemoryIndex` (`postgres_store.go:16`), `MemoryRanker` by `DefaultMemoryRanker` (ranking.go:8). No production `Embedder` exists (see §7.4).

### `Service` (service.go:60-69)
Fields: `store Store`, `index MemoryIndex`, `tx TxRunner`, `generator SummaryGenerator`, `embedder Embedder`, `ranker MemoryRanker`, `embeddingConfig EmbeddingConfig`, `now func() time.Time` (injectable clock, default `time.Now().UTC()`, service.go:93). Constructed once in `cmd/main.go:187` as `memory.NewService(queries, dbPool, nil)` — note: no embedder, no embedding config, and the default template generator + default ranker get installed (`service.go:99-106`).

## 5. Function reference

### service.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewService` | `NewService(queries *postgres.Queries, db *pgxpool.Pool, generator SummaryGenerator) *Service` | Builds the service; installs `postgresStore`+`postgresMemoryIndex` if queries given, `TemplateSummaryGenerator` if generator nil, `DefaultMemoryRanker` if ranker nil, `pgxTxRunner` if queries+db given. Never sets `embedder`/`embeddingConfig` (service.go:92-108) | — | none | `cmd/main.go:187` |
| `RecordExplicitMemory` | `(ctx, userID uuid.UUID, input FactInput) (Fact, error)` | Validates, rejects `inferred` source, then in one tx: match → reinforce+event or insert+event (service.go:110-183) | `FactInput` | `errInvalidSourceType`, `errInvalidSensitivity/FactShape/Confidence/Importance`, evidence-required error | agent `record_explicit_memory` (`internal/agent/memory_tools.go:198`), onboarding quiz (`internal/onboarding/service.go:185`) |
| `ProposeInferredMemory` | `(ctx, userID uuid.UUID, input FactInput) (Proposal, error)` | Requires `SourceType=inferred` and non-sensitive; inserts pending proposal + `propose` event with actor "assistant" (service.go:185-215) | `FactInput` | `errInvalidSourceType`, sensitive-inferred error, validation errors | agent `propose_inferred_memory` (`internal/agent/memory_tools.go:221`) |
| `ConfirmProposal` | `(ctx, userID, proposalID uuid.UUID) (Fact, error)` | Pending-only; re-validates; inserts fact, marks proposal confirmed, emits confirm + create events (service.go:217-276) | — | "proposal is not pending" (service.go:224-226), sensitive-inferred error, validation errors | profile confirm route (`internal/profile/service.go:111-116`) |
| `DismissProposal` | `(ctx, userID, proposalID uuid.UUID) error` | Pending-only; marks dismissed, emits update event with `operation:"dismiss_proposal"` (service.go:278-297) | — | "proposal is not pending" | profile dismiss route (`internal/profile/service.go:120-123`) |
| `UpdateMemoryFact` | `(ctx, userID, factID uuid.UUID, input FactUpdate) (Fact, error)` | Merge-then-validate-then-update; preserves `FirstObservedAt`; emits `update` event (service.go:299-339) | partial `FactUpdate` | validation errors, store errors | profile PATCH (`internal/profile/service.go:97-102`), agent `update_memory_fact` (`internal/agent/memory_tools.go:248`) |
| `DeleteMemoryFact` | `(ctx, userID, factID uuid.UUID, confirmed bool) error` | Requires `confirmed=true`; deletes embeddings then fact; emits content-stripped delete event (service.go:341-359) | — | `errDeleteNotConfirmed` (service.go:343) | profile DELETE (`internal/profile/service.go:104-109`), agent `delete_memory_fact` (memory_tools.go:278) |
| `GetMemoryFact` | `(ctx, userID, factID uuid.UUID) (Fact, error)` | Single-fact read by id+user (service.go:361-367) | — | `pgx.ErrNoRows` passthrough | agent `get_memory_fact` (`internal/agent/memory_tools.go:148`) |
| `ListMemoryFacts` | `(ctx, userID uuid.UUID, filter FactListFilter) ([]Fact, error)` | Lists all user facts, filters in memory by categories/sensitivity/source-type (service.go:805-825), sorts by recency (service.go:793), applies offset/limit window (service.go:827) | `FactListFilter` | store errors | profile (`internal/profile/service.go:63, 86`) |
| `SearchMemoryFactsByCategory` | `(ctx, userID uuid.UUID, category Category) ([]Fact, error)` | Category-filtered list, recency-sorted (service.go:386-397) | — | store errors | **no production callers** (dead surface; the sqlc query is used nowhere else) |
| `RefreshMemorySummaries` | `(ctx, userID uuid.UUID, types ...SummaryType) error` | Generates + validates + version-bumps + upserts + events each requested summary type; defaults to all five (service.go:399-459). NOT run inside a tx — partial failure leaves earlier types refreshed (service.go:424-443) | varargs | `errInvalidSummaryType`, `errInvalidSummaryCitation`, empty-text error (service.go:745-747), generator errors | agent `refresh_memory_summaries` (`internal/agent/memory_tools.go:300`) |
| `withTx` | `(ctx, fn func(store Store) error) error` | Runs fn inside `tx.WithinTx`, or directly on the store when no tx runner is configured (service.go:461-469) | — | "memory store is not configured" (service.go:465-466) | internal (all fact/proposal mutations) |
| `emitFactEvent` | `(ctx, store Store, fact Fact, eventType EventType, sourceType SourceType, sourceIDs []string, actor string, payload eventPayload) error` | Inserts a `memory_events` row for a fact mutation (service.go:483-497) | — | store errors | internal |
| `emitProposalEvent` | `(ctx, store Store, userID uuid.UUID, proposal Proposal, eventType EventType, actor string, payload eventPayload) error` | Inserts a proposal event (service.go:499-513) | — | store errors | internal |
| `emitSummaryEvent` | `(ctx, store Store, userID uuid.UUID, summary Summary, facts []postgres.MemoryFact, eventType EventType, actor string, payload eventPayload) error` | Inserts a summary event; `source_ids` = cited fact UUID strings, confidence = quality (service.go:515-533) | — | store errors | internal (`RefreshMemorySummaries`, service.go:454) |
| `validateFactInput` | `(input FactInput, inferred bool) error` | The central validation gate: sensitivity set, source-type set, inferred-vs-explicit exclusivity (service.go:535-564) | — | `errInvalidSensitivity/SourceType/Confidence/Importance`, shape + evidence errors | all fact/proposal entry points |
| `validateTypedOrBroad` | `(input FactInput) error` | `TypedKey` and `NormalizedValue` must both be present or both absent, non-blank (service.go:566-579) | — | `errInvalidFactShape` | via `validateFactInput` |
| `validateUnitInterval` | `(value float32, base error) error` | Range-checks [0,1] (service.go:581-586) | — | wrapped `base` | via `validateFactInput` |
| `allowedExplicitSourceType` | `(sourceType SourceType) bool` | True for explicit/correction/import/system (service.go:588-595) | — | — | `RecordExplicitMemory` (service.go:113) |
| `matchFact` / `factsMatch` | `matchFact(facts []postgres.MemoryFact, input FactInput) *postgres.MemoryFact` / `factsMatch(fact postgres.MemoryFact, input FactInput) bool` | Finds an existing fact to reinforce: same category; typed facts match on key+value; untyped facts match on subject+predicate+object+normalized details (service.go:597-617) | — | — | `RecordExplicitMemory` (service.go:118) |
| `mergeFact` | `(existing postgres.MemoryFact, input FactUpdate) (FactInput, error)` | Overlays non-nil update fields onto the existing fact (service.go:619-675) | — | — | `UpdateMemoryFact` (service.go:307) |
| `proposalFactInput` | `(proposal postgres.MemoryProposal) (FactInput, error)` | Unmarshals `proposed_fact_json` back to `FactInput` (service.go:677-683) | — | JSON errors | `ConfirmProposal` (service.go:232) |
| `toFact` / `toProposal` / `toSummary` | `(row postgres.MemoryFact) Fact` etc. | Row→domain conversions (service.go:685-740) | — | (toProposal swallows unmarshal errors) | everywhere |
| `validateSummaryOutput` | `(allowed map[uuid.UUID]struct{}, generated GeneratedSummary) error` | Rejects blank text and citations outside the selected fact set (service.go:742-752) | — | `errInvalidSummaryCitation` | `RefreshMemorySummaries` (service.go:432) |
| `selectFactsForSummaryType` / `summaryCategories` / `supportedSummaryType` | see code | Category allow-list per summary type; `global_taste` = anime+western+avoidances+recommendation_behavior+entertainment; `current_context` = current_context+broad_personal_context (service.go:754-791) | — | — | `RefreshMemorySummaries` |
| `sortFacts` | `(facts []Fact)` | Stable sort: last_reinforced_at desc, created_at desc, id asc (service.go:793-803) | — | — | `ListMemoryFacts`, `SearchMemoryFactsByCategory`, fallback path |
| `matchesFactFilter` | `(fact Fact, filter FactListFilter) bool` | In-memory filter (service.go:805-825) | — | — | `ListMemoryFacts` |
| `sliceWindow` | `sliceWindow[T any](items []T, offset, limit int) []T` | Generic offset/limit pagination with negative-offset clamping (service.go:827-839) | — | — | `ListMemoryFacts` |
| JSON/pg helpers | `jsonBytes`, `jsonBytesUUID`, `mustJSON`, `fromJSONStrings`, `fromJSONUUIDs`, `cloneRaw`, `normalizedDetailsJSON`, `fromPgText`, `textPg`, `textValue`, `textValueFromPtr`, `pgTime`, `pgTimePtr`, `nullTime`, `nullUUID`, `floatPg`, `nowPg`, `ptrTime`, `uuidToPgtype` | pgtype↔Go conversions and JSON (de)serialization used throughout (service.go:841-1000) | — | mostly swallow errors (`mustJSON` returns nil on failure, service.go:860-866) | internal |
| Unused surface | `inputProposalExpiry` (service.go:969), `matchOrNil` (service.go:971), `proposalFromInput` (service.go:978), `init()` referencing `validateFactInput` (service.go:982-984), `emit*EventWithPayload` wrappers (service.go:986-996), `dummy()` (service.go:998) | Dead code: kept to suppress unused-identifier lint errors | — | — | nobody |

### session_state.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `GetSessionState` | `(ctx, userID, conversationID uuid.UUID) (SessionState, error)` | Reads one state row; returns `pgx.ErrNoRows` if absent (service guard: store nil → error) (session_state.go:28-37) | "memory store is not configured" (session_state.go:30-32), `pgx.ErrNoRows` | chat `recordCompletedSessionState` (`internal/chat/service.go:596`), compaction flows |
| `UpsertSessionState` | `(ctx, userID, conversationID uuid.UUID, input SessionStateInput) (SessionState, error)` | Normalizes caps, ensures the `conversations` row exists (FK requirement), upserts, returns the row (session_state.go:39-52) | "memory store is not configured", store errors | chat (`internal/chat/service.go:638`), `CompactSessionStateForConversation` (session_state.go:133) |
| `UpdateSessionState` | `(ctx, userID, conversationID uuid.UUID, input SessionStateUpdate) (SessionState, error)` | Read → `mergeSessionState` (session_state.go:246) → upsert; treats `ErrNoRows` as empty state (session_state.go:54-61) | store errors | **no production callers** |
| `DeleteSessionState` | `(ctx, userID, conversationID uuid.UUID) error` | Deletes the state row (session_state.go:63-69) | "memory store is not configured" | **no production callers** |
| `ShouldCompactSession` | `(state SessionState, budgetPct float32, userTurnCount int, meaningfulChange bool) bool` | Pure trigger: meaningful change OR budget ≥0.65 OR (budget ≥0.55 AND turns ≥8) OR turns ≥12 (session_state.go:71-85) | — | chat (`internal/chat/service.go:646`) |
| `CompactSessionStateForConversation` | `(ctx, userID, conversationID uuid.UUID, query string, limit int) (SessionCompactionResult, error)` | Retrieves context, builds summary+refs+metadata, upserts state with them, returns result (session_state.go:87-140) | store errors | chat (`internal/chat/service.go:650`) |
| `CompactSessionState` | `(ctx, userID uuid.UUID, query string, limit int) (SessionCompactionResult, error)` | Same computation, no persistence (session_state.go:142-168) | store errors | agent `compact_session_state` tool (`internal/agent/memory_tools.go:354`) |
| `sessionStateFromRow` | `(row postgres.ChatSessionState) (SessionState, error)` | Row→domain with per-column JSON decode (session_state.go:170-219) | "decode <column>: …" wrap errors | `GetSessionState`, `UpsertSessionState` |
| `sessionStateUpsertParams` | `(userID, conversationID uuid.UUID, input SessionStateInput) postgres.UpsertChatSessionStateParams` | Domain→sqlc params, applying caps (session_state.go:221-244) | — | `UpsertSessionState` (session_state.go:47) |
| `mergeSessionState` | `(current SessionState, update SessionStateUpdate) SessionStateInput` | Deep-copies current, overlays non-nil update fields, re-normalizes (session_state.go:246-306) | — | `UpdateSessionState` |
| `normalizeSessionStateInput` | `(input SessionStateInput) SessionStateInput` | Applies list caps + budget clamp + empty-map default (session_state.go:308-326) | — | `UpsertSessionState`, `mergeSessionState` |
| `capStrings`/`capUUIDs`/`capSessionActionRefs`/`capSessionRefs`/`capSessionTurns` | generic caps | Keep the **last N** items (tail, not head) (session_state.go:328-361) | — | normalization + upsert params |
| `decodeSessionJSON` | `(raw []byte, out any) error` | Empty-slice-safe unmarshal (session_state.go:363-368) | JSON errors | `sessionStateFromRow` |
| `compactResultRefs` | `(result SessionCompactionResult) []SessionRef` | fact/summary IDs → `SessionRef{ID, Type}` capped at 20 (session_state.go:370-379) | — | `CompactSessionStateForConversation` |
| `compactSessionMetadata` | `(result, query string, limit int) map[string]any` | Metadata blob: query, limit, summary, fact_refs, summary_refs, created_at (session_state.go:381-391) | — | `CompactSessionStateForConversation` |
| `uuidStrings` / `cloneAnyMap` / `ptrString` | helpers | UUID→string list; sorted shallow map copy (session_state.go:393-415); string pointer (session_state.go:417) | — | internal |

### embedding.go (interfaces + scoring)

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `BuildEmbeddingText` | `(v any) string` | Dispatches `Fact`/`*Fact`/`Summary`/`*Summary` to their text builders, else "" (embedding.go:134-153) | — | `IndexFact` (retrieval.go:31), `IndexSummary` (retrieval.go:66) |
| `buildFactEmbeddingText` | `(f Fact) string` | `fact\ncategory=…\ntyped_key=…\n…` key=value lines, skipping blanks (embedding.go:155-173) | — | `BuildEmbeddingText` |
| `buildSummaryEmbeddingText` | `(s Summary) string` | Same for summaries (embedding.go:175-184) | — | `BuildEmbeddingText` |
| `validateEmbeddingConfig` | `(config EmbeddingConfig) error` | Provider+model required, dims must equal 1536 (embedding.go:230-238) | "embedding provider and model are required", "embedding dims must be 1536" | `IndexFact`, `IndexSummary`, `Retrieve`, `ReindexUser` |
| `validateEmbeddingVector` | `(vec EmbeddingVector, config EmbeddingConfig) error` | Config + length must equal dims (embedding.go:240-248) | length-mismatch error | index + retrieve paths |
| `ToPGVector` / `embeddingVectorFromPG` | methods | pgvector conversions (embedding.go:250-256) | — | `postgresMemoryIndex` (postgres_store.go:34, 53), internal |
| `contentHash` | `(parts ...string) string` | SHA-256 over newline-joined parts (embedding.go:258-265) | — | `IndexFact`/`IndexSummary` (retrieval.go:43-44, 78-79) |
| `embeddingSimilarity` | `(distance *float64) float64` | `1 − dist/2`, clamped [0,1]; nil→0; negative→1 (embedding.go:267-282) | — | `vectorSimilarityScore` (embedding.go:407) |
| `normalizeTokenSet` / `splitTokens` | helpers | Lowercased alphanumeric token sets (embedding.go:284-299) | — | overlap/category scoring |
| `overlapScore` | `(a, b string) float64` | Shared-token Jaccard-ish ratio over the larger set (embedding.go:301-318) | — | `RankSummary` (ranking.go:68) |
| `recencyScore` | `(now, then time.Time) float64` | `1/(1+days/30)`, negative days clamped (embedding.go:320-329) | — | rankers (ranking.go:31, 78) |
| `sourceBoost` | `(sourceType SourceType) float64` | explicit 0.16, correction 0.12, import 0.06, system 0.04, inferred 0 (embedding.go:331-346) | — | `RankFact` (ranking.go:36) |
| `categoryBoost` | `(query string, category Category) float64` | +0.2 when a category alias token appears in the query; avoidances +0.25 on avoid-words (embedding.go:348-367) | — | `RankFact` (ranking.go:43) |
| `categoryAliases` | `(category Category) []string` | Keyword alias lists per category (embedding.go:369-390) | — | `categoryBoost` |
| `scoreConfidenceImportance` | `(confidence, importance float32) float64` | `0.18·conf + 0.22·imp` (embedding.go:392-394) | — | `RankFact` (ranking.go:24) |
| `sortByScoreDesc` | generic | Stable score-desc sort with tie-breaker (embedding.go:396-405) | — | unused in current code (dead) |
| `vectorDistancePtr` / `maybeFloatPtr` / `toUUIDPtr` / `fromPgUUID` | helpers | pointer conversions (embedding.go:411-425) | — | `Retrieve` (retrieval.go:131-134), `postgres_store.go` |

### context.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `ListMemorySummaries` | `(ctx, userID uuid.UUID) ([]Summary, error)` | All user summaries, sorted by generated_at desc / updated_at desc / type / id (context.go:13-27, sort at 150) | "memory store is not configured" (context.go:15-17) | agent `list_memory_summaries` (memory_tools.go:171), profile (`internal/profile/service.go:90`), fallback path (context.go:65) |
| `SearchMemory` | `(ctx, userID uuid.UUID, query string, limit int) (RetrievalResult, error)` | `retrieveMemory` **without** list fallback (context.go:29-31) | store errors | agent `search_memory` (memory_tools.go:117) |
| `GetMemoryContext` | `(ctx, userID uuid.UUID, query string, limit int) (RetrievalResult, error)` | `retrieveMemory` **with** list fallback (context.go:33-35) | store errors | chat prompt injection (`internal/chat/service.go:345`), agent `get_memory_context` (memory_tools.go:88), compaction flows |
| `retrieveMemory` | `(ctx, userID uuid.UUID, query string, limit int, includeFallback bool) (RetrievalResult, error)` | Clamps limit; tries `Retrieve`; on empty (or error) and `includeFallback`, returns recency-sorted facts+summaries with `reasons:["fallback:list"]`, score 0 (context.go:37-88) | store errors | `SearchMemory`, `GetMemoryContext` |
| `ReindexUser` | `(ctx, userID uuid.UUID, config EmbeddingConfig) ([]MemoryEmbeddingRecord, error)` | Re-embeds every fact then every summary (context.go:101-138); invalid config falls back to the service's config then errors if still invalid (context.go:110-116) | "memory embedder is not configured" (context.go:106-108, 117), store/index errors | agent `reindex_memory` (memory_tools.go:326) |
| `clampContextLimit` | `(limit int) int` | ≤0→10, >20→20 (context.go:140-148) | — | `retrieveMemory`, compaction |
| `compactSessionSummary` / `factCompactLabel` / `derefOrEmpty` | helpers | "compact session state [for query]: up to 3 fact labels; up to 2 summary types" (context.go:165-204) | — | compaction flows (session_state.go:103, 157) |
| `SessionCompactionResult` | struct (context.go:90-99) | `UserID`, `Query`, `Limit`, `Summary`, `FactRefs`, `SummaryRefs`, `Context RetrievalResult`, `CreatedAt` | — | chat/agent compaction returns |

### retrieval.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `IndexFact` | `(ctx, userID, factID uuid.UUID, config EmbeddingConfig) (MemoryEmbeddingRecord, error)` | Validates config; loads fact; builds text; embeds; validates vector; deletes prior embeddings for the fact; upserts with content hashes (retrieval.go:14-47) | "memory embedder is not configured" (retrieval.go:20-21), "memory store is not configured" (retrieval.go:23-24), embedder/store errors | `ReindexUser` (context.go:124) only |
| `IndexSummary` | `(ctx, userID, summaryID uuid.UUID, config EmbeddingConfig) (MemoryEmbeddingRecord, error)` | Same flow for summaries (retrieval.go:49-82) | same | `ReindexUser` (context.go:131) only |
| `Retrieve` | `(ctx, userID uuid.UUID, query string, options RetrieveOptions) (RetrievalResult, error)` | Full retrieval: list all, optional vector search (only when options carry provider/model/dims), rank everything, interleave top `limit` (default 5) (retrieval.go:84-224) | "memory store is not configured" (retrieval.go:87-89), config/embed errors (retrieval.go:89-91, 124-134) | `retrieveMemory` (context.go:38) |

### postgres_store.go (all unexported)

| Function | Signature | What it does | Called by |
|----------|-----------|--------------|-----------|
| `postgresStore` / `postgresMemoryIndex` | structs embedding `*postgres.Queries` (postgres_store.go:12-18) | `postgresStore` satisfies `Store`; `postgresMemoryIndex` satisfies `MemoryIndex` | `NewService` (service.go:95-96) |
| `(*postgresMemoryIndex) UpsertMemoryEmbedding` | `(ctx, input MemoryEmbeddingUpsertInput) (MemoryEmbeddingRecord, error)` | Converts UUIDs/vector and calls the sqlc query (postgres_store.go:20-36) | `IndexFact`/`IndexSummary` |
| `(*postgresMemoryIndex) SearchMemoryEmbeddings` | `(ctx, input SearchMemoryEmbeddingsInput) ([]MemoryEmbeddingSearchHit, error)` | Vector search passthrough (postgres_store.go:38-55) | `Retrieve` (retrieval.go:152) |
| `memoryEmbeddingRecordFromRow` / `memoryEmbeddingSearchHitFromRow` | row converters (postgres_store.go:57-86) | pgtype→domain | above |
| `uuidPtrToPgtype` / `uuidPtrFromPg` / `textPgPtr` | helpers (postgres_store.go:88-108) | nullable conversions | above |

### ranking.go

| Function | Signature | What it does | Called by |
|----------|-----------|--------------|-----------|
| `DefaultMemoryRanker.RankFact` | `(query string, fact Fact, distance *float64, now time.Time) RankedFact` | Weighted score (see Flow 4); reasons list per contribution; sensitive −0.03; clamp [0,1] (ranking.go:12-53) | `Retrieve` (retrieval.go:151, 156) |
| `DefaultMemoryRanker.RankSummary` | `(query string, summary Summary, distance *float64, now time.Time) RankedSummary` | similarity + text overlap + quality + recency (ranking.go:55-84) | `Retrieve` (retrieval.go:163, 168) |
| `clamp01` | `(v float64) float64` | [0,1] clamp (ranking.go:86-88) | rankers |
| `Summary.RefreshedAtOrGeneratedAt` | method | `RefreshedAt` if set else `GeneratedAt` (ranking.go:90-94) | `RankSummary` |

### generator.go

| Function | Signature | What it does | Called by |
|----------|-----------|--------------|-----------|
| `TemplateSummaryGenerator.Generate` | `(ctx context.Context, request SummaryGenerateRequest) (GeneratedSummary, error)` | Deterministic template summary (see Flow 3); never errors (generator.go:14-33) | `RefreshMemorySummaries` (service.go:424) when generator is the default |
| `describeFact` | `(f Fact) string` | `key=value` or `s p o` or category (generator.go:35-53) | `Generate` |
| `qualityScore` | `(count int) float32` | `0.5 + 0.1·min(count,5)` (generator.go:55-61) | `Generate` |

## 6. Dependencies

**Internal packages (imports):**
- `internal/adapters/postgres` — every DB access goes through the sqlc-generated `Queries` (Store methods, `postgresStore`, `postgresMemoryIndex`); the memory package imports no other internal package.
- Consumed **by**: `internal/chat` (session state + memory context via the `SessionMemory` interface, `internal/chat/service.go:31-36`), `internal/agent` (memory tools, `internal/agent/memory_tools.go:14-28`), `internal/profile` (fact/summary readback + mutations, `internal/profile/service.go:17-24`), `internal/onboarding` (`RecordExplicitMemory`, `internal/onboarding/service.go:25, 185`), `cmd/main.go:187`.

**External libraries:**
- `github.com/google/uuid` — fact/proposal/summary/embedding IDs
- `github.com/jackc/pgx/v5` + `pgtype` — pool (`pgxpool`), transactions, nullable types; `pgx.ErrNoRows` is the "not found" sentinel (`session_state.go:55-56`)
- `github.com/pgvector/pgvector-go` — `vector` type conversion for the 1536-dim column (`postgres_store.go:34, 53`)
- stdlib: `encoding/json`, `crypto/sha256` (content hashes), `sort`, `strings`, `time`, `context`, `errors`, `fmt`

**DB tables (migration `00004_memory_foundation.sql`):**
- `memory_facts` (00004:29-51), `memory_summaries` (00004:62-77), `memory_embeddings` (00004:81-99), `memory_events` (00004:105-119), `chat_session_states` (00004:125-147), `memory_proposals` (00004:155-165), plus `conversations` from migration 00001 (00001_initial_schema.sql:103) which `chat_session_states` FKs to (00004:128) and which `EnsureConversation` (queries/memory.sql:282-289) lazily creates.
- Postgres `vector` extension enabled by the migration (00004:5); the ANN index is deliberately omitted — see the comment above `SearchMemoryEmbeddings` (queries/memory.sql:147).

**Redis / external APIs:** none. The memory package touches no Redis and no external services; the embedder is a pluggable interface with no wired implementation (next section).

## 7. Gotchas & design decisions

1. **There is no production embedder.** `NewService` never sets `svc.embedder` or `svc.embeddingConfig` (service.go:92-108), no type in the repo implements `Embedder` (`embedding.go:34`), and `cmd/main.go:187` passes nil for the generator — so in the running API, `IndexFact`/`IndexSummary`/`ReindexUser` fail with "memory embedder is not configured" (retrieval.go:20-21) and `Retrieve` runs the *lexical* ranker only (no vector hits since `useVectorSearch` needs provider/model/dims in options, retrieval.go:88-91, and `s.embeddingConfig` is the zero value). Semantic retrieval is fully built and tested with fakes but dormant. The test `TestPublicEmbeddingTypesDoNotExposePgvector` (retrieval_test.go:203-214) pins the interface boundary so a real provider can be dropped in without leaking pgvector types. *ponytail: wiring an OpenAI-compatible embedder is the natural next step; nothing in the package blocks it.*

2. **`RefreshMemorySummaries` is not transactional.** Unlike every fact/proposal mutation (which run through `withTx`, service.go:461-469), the summary loop writes each summary directly with `s.store` (service.go:440-448) — if the generator or a later write fails, earlier types stay refreshed. Deliberate? The pattern matches the per-type independent units, but it's worth knowing when debugging partial refreshes.

3. **Fact updates do not re-index embeddings.** `UpdateMemoryFact` (service.go:299) changes fact content but never touches `memory_embeddings`; `DeleteMemoryFact` does delete embeddings first (service.go:347-350). A stale vector for an edited fact persists until `ReindexUser` runs. Hard-delete hygiene is honored (MEMORY_AND_RETRIEVAL.md's "hard delete means content and embeddings are removed"), but update hygiene is not.

4. **Delete events are privacy-stripped by design.** The delete event payload contains only `fact_id` and `operation` (service.go:356-358); the test asserts no fact content leaks into `memory_events` (service_test.go:414-439). Reinforces/creates carry full facts (service.go:158, 176).

5. **`ErrNoRows` is the "empty" sentinel for session state.** `UpdateSessionState` (session_state.go:55-56) and chat's `recordCompletedSessionState` (`internal/chat/service.go:596-601`) treat `pgx.ErrNoRows` as "no state yet" and proceed with empty state; other errors are logged and skipped — chat never fails a message because session state is broken.

6. **Caps keep the tail, not the head.** `capStrings`/`capUUIDs`/`capSessionRefs`/`capSessionTurns` drop the *oldest* items (session_state.go:328-361) — recent data wins. Raw turns are capped twice: memory caps at 6 (session_state.go:19), chat pre-caps at 12 before calling upsert (`internal/chat/service.go:623`), so the effective window is 6.

7. **List caps and budget thresholds are magic constants in one place.** `sessionStateMaxRecentTitleDecisions=20`, `sessionStateMaxSessionRefs=20`, `sessionStateBudgetSoftThreshold=0.55`, `sessionStateBudgetHardThreshold=0.65`, `sessionStateTurnSoftThreshold=8`, `sessionStateTurnHardThreshold=12` (session_state.go:18-26) drive both the DB writes and the compaction trigger; there's no config surface for them.

8. **`upsert` conflict handling is split between SQL and Go.** The typed-fact dedupe lives in SQL (partial unique index + `DO UPDATE`, queries/memory.sql:1-22, 00004:53-55), but the *reinforce* path with `LastReinforcedAt` bumping and a `Reinforce` event is Go-side matching (`matchFact`, service.go:597-617) — `RecordExplicitMemory` checks `matchFact` first, so the SQL conflict branch is a safety net that would silently update without emitting the reinforce event if the Go match ever diverged from the SQL predicate.

9. **Dead surface.** `SearchMemoryFactsByCategory` (service.go:386), `UpdateSessionState` (session_state.go:54), `DeleteSessionState` (session_state.go:63), `ProposalInput`/`ProposalResult` (types.go:149-159), `EventTypeCompactSession` (types.go:57), and several helpers (`sortByScoreDesc`, `inputProposalExpiry`, `matchOrNil`, `proposalFromInput`, the `emit*EventWithPayload` wrappers, `dummy`, `init()`) have no callers — scaffolding for planned flows (proposal expiry sweeps, session deletion on conversation cleanup) kept live to avoid lint failures (service.go:982-984).

10. **`mustJSON` and `jsonBytes` swallow marshal errors** (service.go:841-866) — payloads that fail to marshal become nil/`{}` silently. Acceptable because payloads are structs of JSON-safe primitives, but a corrupt fact's `Details` would silently produce an empty event payload.

11. **Fallback retrieval marks low-quality results honestly.** The `fallback:list` reason with score 0 (context.go:76, 82) lets consumers distinguish "ranked by heuristics" from "no semantic signal, just recency order" — chat doesn't distinguish, but the agent's YAML tool output exposes `reasons` so the model can weigh them.

12. **Determinism is a feature.** Sorting tie-breaks are stable by ID (service.go:793-803, retrieval.go:172-182), ranking is a closed formula, and the default summary generator is a template — matching MEMORY_AND_RETRIEVAL.md's "deterministic ranker first, then let the model explain" (§6).

## 8. Tests

**Files:** `service_test.go` (559), `retrieval_test.go` (214), `session_state_test.go` (230), `context_test.go` (82). All are pure unit tests with an in-memory `fakeStore` (service_test.go:15-272) and `fakeEmbedder`/`fakeIndex` (retrieval_test.go:11-46) — no Postgres, no network.

**Notable coverage:**
- Fact lifecycle: create + reinforce dedupe + event ordering (`TestRecordExplicitMemoryCreatesFactAndEvent`, service_test.go:289-329); details default to `{}`; delete requires confirmation and strips content from the payload (service_test.go:414-439).
- Proposal lifecycle: propose creates no fact (service_test.go:331-361); confirm creates fact + confirm/create events + status transition (service_test.go:363-392); dismiss marks + emits `dismiss_proposal` (service_test.go:441-463); sensitive-inferred rejected both at propose and confirm (service_test.go:394-403, 490-501).
- Validation: source-type exclusivity both directions (service_test.go:490-501); broad-personal-context evidence requirement (service_test.go:405-412); summary refresh rejects unknown citations and blank text (service_test.go:503-528); `SummaryGeneratorFunc` (service_test.go:553-556) injects a fake generator.
- Retrieval: avoidance fact ranks first for "what should I avoid" (retrieval_test.go:110-146); explicit outranks inferred at equal distance (retrieval_test.go:148-170); recency beats confidence (retrieval_test.go:171-190); unsupported dims rejected (retrieval_test.go:191-202); no pgvector type leaks into public structs (retrieval_test.go:203-214).
- Session state: `ShouldCompactSession` threshold table (session_state_test.go:12-34); `EnsureConversation` precedes the upsert (session_state_test.go:36-55); caps applied on write and preserved on read (session_state_test.go:57-124); merge semantics (session_state_test.go:126-152); compaction persists summary/refs/metadata/`LastCompactedAt` (session_state_test.go:154-230).
- Context: summaries sorted newest-first (context_test.go:13-32); `GetMemoryContext` bounded to requested limit (context_test.go:34-50); `CompactSessionState` builds refs + summary text (context_test.go:52-71); `ReindexUser` fails cleanly without an embedder (context_test.go:73-82).

**Run:** `cd api && go test ./internal/memory/`.

## See also

- [chat.md](./chat.md) — Flow 4 covers the post-completion session-state update + compaction from the chat side (docs/chat.md:146-172); chat's `SessionMemory` interface (internal/chat/service.go:31-36) is the memory surface chat depends on
- [agent.md](./agent.md) — written in wave 5, not yet present: the agent tool registry whose `MemoryService` field (internal/agent/read_only_tools.go:59) exposes the 11 memory tools of `internal/agent/memory_tools.go`
- [profile.md](./profile.md) — fact readback (`TasteMemory`, `ProfileMemory`) and the five memory mutation routes (docs/profile.md:52-71)
- [onboarding.md](./onboarding.md) — quiz answers written as explicit facts (internal/onboarding/service.go:157-200)
- [schema.md](./schema.md) — `memory_*` tables + `chat_session_states` in migration 00004 (internal/adapters/postgres/migrations/00004_memory_foundation.sql)
- Top-level plan: [docs/MEMORY_AND_RETRIEVAL.md](../../docs/MEMORY_AND_RETRIEVAL.md) — the target-state memory/retrieval design this module implements
