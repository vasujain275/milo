-- name: UpsertMemoryFact :one
INSERT INTO memory_facts (
    user_id,
    category,
    typed_key,
    normalized_value,
    subject,
    predicate,
    object,
    details_json,
    sensitivity,
    source_type,
    source_ids,
    confidence,
    importance,
    first_observed_at,
    last_reinforced_at,
    evidence_quote
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16
)
ON CONFLICT (user_id, category, typed_key, normalized_value)
    WHERE typed_key IS NOT NULL AND normalized_value IS NOT NULL
DO UPDATE SET
    subject = EXCLUDED.subject,
    predicate = EXCLUDED.predicate,
    object = EXCLUDED.object,
    details_json = EXCLUDED.details_json,
    sensitivity = EXCLUDED.sensitivity,
    source_type = EXCLUDED.source_type,
    source_ids = EXCLUDED.source_ids,
    confidence = EXCLUDED.confidence,
    importance = EXCLUDED.importance,
    first_observed_at = LEAST(memory_facts.first_observed_at, EXCLUDED.first_observed_at),
    last_reinforced_at = GREATEST(memory_facts.last_reinforced_at, EXCLUDED.last_reinforced_at),
    evidence_quote = EXCLUDED.evidence_quote,
    updated_at = NOW()
RETURNING *;

-- name: GetMemoryFact :one
SELECT *
FROM memory_facts
WHERE id = $1 AND user_id = $2;

-- name: ListMemoryFactsForUser :many
SELECT *
FROM memory_facts
WHERE user_id = $1
ORDER BY last_reinforced_at DESC, created_at DESC;

-- name: SearchMemoryFactsByCategory :many
SELECT *
FROM memory_facts
WHERE user_id = $1 AND category = $2
ORDER BY last_reinforced_at DESC, created_at DESC;

-- name: UpdateMemoryFact :one
UPDATE memory_facts
SET
    category = $3,
    typed_key = $4,
    normalized_value = $5,
    subject = $6,
    predicate = $7,
    object = $8,
    details_json = $9,
    sensitivity = $10,
    source_type = $11,
    source_ids = $12,
    confidence = $13,
    importance = $14,
    first_observed_at = $15,
    last_reinforced_at = $16,
    evidence_quote = $17,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING *;

-- name: DeleteMemoryFact :one
DELETE FROM memory_facts
WHERE id = $1 AND user_id = $2
RETURNING *;

-- name: UpsertMemorySummary :one
INSERT INTO memory_summaries (
    user_id,
    summary_type,
    summary_text,
    fact_ids,
    version,
    quality_score,
    generated_at,
    refresh_scheduled_at,
    refreshed_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
ON CONFLICT (user_id, summary_type)
DO UPDATE SET
    summary_text = EXCLUDED.summary_text,
    fact_ids = EXCLUDED.fact_ids,
    version = EXCLUDED.version,
    quality_score = EXCLUDED.quality_score,
    generated_at = EXCLUDED.generated_at,
    refresh_scheduled_at = EXCLUDED.refresh_scheduled_at,
    refreshed_at = EXCLUDED.refreshed_at,
    updated_at = NOW()
RETURNING *;

-- name: ListMemorySummaries :many
SELECT *
FROM memory_summaries
WHERE user_id = $1
ORDER BY summary_type;

-- name: GetMemorySummary :one
SELECT *
FROM memory_summaries
WHERE id = $1 AND user_id = $2;

-- name: UpsertMemoryEmbedding :one
INSERT INTO memory_embeddings (
    user_id,
    memory_fact_id,
    memory_summary_id,
    provider,
    model,
    dims,
    embedding,
    content_hash,
    source_text_hash
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
ON CONFLICT (user_id, content_hash)
DO UPDATE SET
    memory_fact_id = EXCLUDED.memory_fact_id,
    memory_summary_id = EXCLUDED.memory_summary_id,
    provider = EXCLUDED.provider,
    model = EXCLUDED.model,
    dims = EXCLUDED.dims,
    embedding = EXCLUDED.embedding,
    source_text_hash = EXCLUDED.source_text_hash,
    updated_at = NOW()
RETURNING *;

-- NOTE: ANN index migration intentionally omitted for now; cosine search relies on this query and the existing btree filters until a safe HNSW/IVFFlat migration is validated.
-- name: SearchMemoryEmbeddings :many
SELECT
    id,
    user_id,
    memory_fact_id,
    memory_summary_id,
    provider,
    model,
    dims,
    content_hash,
    source_text_hash,
    CAST(embedding <=> $5 AS double precision) AS distance
FROM memory_embeddings
WHERE user_id = $1
  AND provider = $2
  AND model = $3
  AND dims = $4
ORDER BY embedding <=> $5, updated_at DESC
LIMIT $6;

-- name: DeleteMemoryEmbeddingsForFact :exec
DELETE FROM memory_embeddings
WHERE user_id = $1 AND memory_fact_id = $2;

-- name: DeleteMemoryEmbeddingsForSummary :exec
DELETE FROM memory_embeddings
WHERE user_id = $1 AND memory_summary_id = $2;

-- name: CreateMemoryEvent :one
INSERT INTO memory_events (
    user_id,
    memory_fact_id,
    memory_summary_id,
    session_state_id,
    event_type,
    source_type,
    source_ids,
    actor,
    confidence,
    payload_json
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
RETURNING *;

-- name: ListMemoryEventsForUser :many
SELECT *
FROM memory_events
WHERE user_id = $1
ORDER BY created_at DESC;

-- name: UpsertChatSessionState :one
INSERT INTO chat_session_states (
    user_id,
    conversation_id,
    current_intent,
    active_constraints_json,
    source_handoff_json,
    recent_title_decision_ids,
    pending_confirm_actions_json,
    unresolved_user_questions_json,
    current_mood_context_json,
    tool_result_refs_json,
    candidate_pool_refs_json,
    last_response_summary,
    raw_turn_window_json,
    compaction_metadata_json,
    prompt_budget_pct,
    last_compacted_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16
)
ON CONFLICT (user_id, conversation_id)
DO UPDATE SET
    current_intent = EXCLUDED.current_intent,
    active_constraints_json = EXCLUDED.active_constraints_json,
    source_handoff_json = EXCLUDED.source_handoff_json,
    recent_title_decision_ids = EXCLUDED.recent_title_decision_ids,
    pending_confirm_actions_json = EXCLUDED.pending_confirm_actions_json,
    unresolved_user_questions_json = EXCLUDED.unresolved_user_questions_json,
    current_mood_context_json = EXCLUDED.current_mood_context_json,
    tool_result_refs_json = EXCLUDED.tool_result_refs_json,
    candidate_pool_refs_json = EXCLUDED.candidate_pool_refs_json,
    last_response_summary = EXCLUDED.last_response_summary,
    raw_turn_window_json = EXCLUDED.raw_turn_window_json,
    compaction_metadata_json = EXCLUDED.compaction_metadata_json,
    prompt_budget_pct = EXCLUDED.prompt_budget_pct,
    last_compacted_at = EXCLUDED.last_compacted_at,
    updated_at = NOW()
RETURNING *;

-- name: GetChatSessionState :one
SELECT *
FROM chat_session_states
WHERE user_id = $1 AND conversation_id = $2;

-- name: DeleteChatSessionState :one
DELETE FROM chat_session_states
WHERE user_id = $1 AND conversation_id = $2
RETURNING *;

-- name: CreateMemoryProposal :one
INSERT INTO memory_proposals (
    user_id,
    proposed_fact_json,
    reasoning_json,
    evidence_message_ids,
    status,
    expires_at,
    resolved_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: GetMemoryProposal :one
SELECT *
FROM memory_proposals
WHERE id = $1 AND user_id = $2;

-- name: ListPendingMemoryProposals :many
SELECT *
FROM memory_proposals
WHERE user_id = $1 AND status = 'pending'
ORDER BY created_at ASC;

-- name: UpdateMemoryProposalStatus :one
UPDATE memory_proposals
SET
    status = $3,
    resolved_at = $4
WHERE id = $1 AND user_id = $2
RETURNING *;

-- name: EnsureConversation :exec
INSERT INTO conversations (
    id,
    user_id
) VALUES (
    $1, $2
)
ON CONFLICT (id) DO NOTHING;
