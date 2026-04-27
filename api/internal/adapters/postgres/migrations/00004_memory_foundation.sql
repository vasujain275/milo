-- 00004_memory_foundation.sql
-- +goose Up
-- +goose StatementBegin

CREATE EXTENSION IF NOT EXISTS vector;

CREATE TYPE memory_sensitivity AS ENUM ('normal', 'private', 'sensitive');
CREATE TYPE memory_source_type AS ENUM ('explicit', 'correction', 'inferred', 'import', 'system');
CREATE TYPE memory_summary_type AS ENUM (
    'global_taste',
    'anime_taste',
    'western_taste',
    'avoidances',
    'current_context'
);
CREATE TYPE memory_event_type AS ENUM (
    'create',
    'update',
    'reinforce',
    'propose',
    'confirm',
    'delete',
    'reindex',
    'summarize',
    'compact_session'
);
CREATE TYPE memory_proposal_status AS ENUM ('pending', 'confirmed', 'dismissed', 'expired');

CREATE TABLE memory_facts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category TEXT NOT NULL,
    typed_key TEXT,
    normalized_value TEXT,
    subject TEXT,
    predicate TEXT,
    object TEXT,
    details_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    sensitivity memory_sensitivity NOT NULL DEFAULT 'normal',
    source_type memory_source_type NOT NULL,
    source_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    confidence REAL NOT NULL DEFAULT 1.0,
    importance REAL NOT NULL DEFAULT 0.5,
    first_observed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_reinforced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    evidence_quote TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_memory_facts_confidence CHECK (confidence BETWEEN 0.0 AND 1.0),
    CONSTRAINT chk_memory_facts_importance CHECK (importance BETWEEN 0.0 AND 1.0)
);

CREATE UNIQUE INDEX uq_memory_facts_typed_lookup
    ON memory_facts (user_id, category, typed_key, normalized_value)
    WHERE typed_key IS NOT NULL AND normalized_value IS NOT NULL;

CREATE INDEX idx_memory_facts_user_sensitivity_reinforced
    ON memory_facts (user_id, sensitivity, last_reinforced_at DESC);
CREATE INDEX idx_memory_facts_category ON memory_facts (user_id, category);
CREATE INDEX idx_memory_facts_details_json ON memory_facts USING GIN (details_json);

CREATE TABLE memory_summaries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    summary_type memory_summary_type NOT NULL,
    summary_text TEXT NOT NULL,
    fact_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    version INT NOT NULL DEFAULT 1,
    quality_score REAL NOT NULL DEFAULT 0.0,
    generated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    refresh_scheduled_at TIMESTAMPTZ,
    refreshed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_memory_summaries_user_type UNIQUE (user_id, summary_type),
    CONSTRAINT chk_memory_summaries_quality_score CHECK (quality_score BETWEEN 0.0 AND 1.0)
);

CREATE INDEX idx_memory_summaries_user_type ON memory_summaries (user_id, summary_type);

CREATE TABLE memory_embeddings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    memory_fact_id UUID REFERENCES memory_facts(id) ON DELETE CASCADE,
    memory_summary_id UUID REFERENCES memory_summaries(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    model TEXT NOT NULL,
    dims INT NOT NULL DEFAULT 1536,
    embedding vector(1536) NOT NULL,
    content_hash TEXT NOT NULL,
    source_text_hash TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_memory_embeddings_exactly_one_source CHECK (
        ((memory_fact_id IS NOT NULL)::int + (memory_summary_id IS NOT NULL)::int) = 1
    ),
    CONSTRAINT chk_memory_embeddings_dims CHECK (dims = 1536),
    CONSTRAINT uq_memory_embeddings_user_content_hash UNIQUE (user_id, content_hash)
);

CREATE INDEX idx_memory_embeddings_user_fact ON memory_embeddings (user_id, memory_fact_id);
CREATE INDEX idx_memory_embeddings_user_summary ON memory_embeddings (user_id, memory_summary_id);
CREATE INDEX idx_memory_embeddings_user_provider_model ON memory_embeddings (user_id, provider, model);

CREATE TABLE memory_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    memory_fact_id UUID REFERENCES memory_facts(id) ON DELETE SET NULL,
    memory_summary_id UUID REFERENCES memory_summaries(id) ON DELETE SET NULL,
    session_state_id UUID,
    event_type memory_event_type NOT NULL,
    source_type memory_source_type NOT NULL,
    source_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    actor TEXT NOT NULL,
    confidence REAL,
    payload_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_memory_events_confidence CHECK (confidence IS NULL OR confidence BETWEEN 0.0 AND 1.0)
);

CREATE INDEX idx_memory_events_user_created_at ON memory_events (user_id, created_at DESC);
CREATE INDEX idx_memory_events_fact_created_at ON memory_events (memory_fact_id, created_at DESC);
CREATE INDEX idx_memory_events_summary_created_at ON memory_events (memory_summary_id, created_at DESC);

CREATE TABLE chat_session_states (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    current_intent TEXT,
    active_constraints_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    source_handoff_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    recent_title_decision_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    pending_confirm_actions_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    unresolved_user_questions_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    current_mood_context_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    tool_result_refs_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    candidate_pool_refs_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    last_response_summary TEXT,
    raw_turn_window_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    compaction_metadata_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    prompt_budget_pct REAL NOT NULL DEFAULT 0.0,
    last_compacted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_chat_session_states_user_conversation UNIQUE (user_id, conversation_id),
    CONSTRAINT chk_chat_session_states_prompt_budget CHECK (prompt_budget_pct BETWEEN 0.0 AND 1.0)
);

CREATE INDEX idx_chat_session_states_user_conversation ON chat_session_states (user_id, conversation_id);

ALTER TABLE memory_events
    ADD CONSTRAINT fk_memory_events_session_state
    FOREIGN KEY (session_state_id) REFERENCES chat_session_states(id) ON DELETE SET NULL;

CREATE TABLE memory_proposals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    proposed_fact_json JSONB NOT NULL,
    reasoning_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    evidence_message_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    status memory_proposal_status NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ,
    resolved_at TIMESTAMPTZ
);

CREATE INDEX idx_memory_proposals_user_status_created_at ON memory_proposals (user_id, status, created_at DESC);
CREATE INDEX idx_memory_proposals_expires_at ON memory_proposals (expires_at);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS memory_proposals;
DROP TABLE IF EXISTS chat_session_states;
DROP TABLE IF EXISTS memory_events;
DROP TABLE IF EXISTS memory_embeddings;
DROP TABLE IF EXISTS memory_summaries;
DROP TABLE IF EXISTS memory_facts;
DROP TYPE IF EXISTS memory_proposal_status;
DROP TYPE IF EXISTS memory_event_type;
DROP TYPE IF EXISTS memory_summary_type;
DROP TYPE IF EXISTS memory_source_type;
DROP TYPE IF EXISTS memory_sensitivity;
DROP EXTENSION IF EXISTS vector;

-- +goose StatementEnd
