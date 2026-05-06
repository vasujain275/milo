-- 00006_chat_pending_actions.sql
-- +goose Up
-- +goose StatementBegin

CREATE TABLE chat_pending_actions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    conversation_id UUID REFERENCES conversations(id) ON DELETE SET NULL,
    kind TEXT NOT NULL,
    title_id UUID REFERENCES unified_titles(id) ON DELETE SET NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at TIMESTAMPTZ,
    CONSTRAINT chk_chat_pending_actions_status CHECK (
        status IN ('pending', 'confirmed', 'canceled', 'expired', 'failed')
    )
);

CREATE INDEX idx_chat_pending_actions_user_status ON chat_pending_actions (user_id, status);
CREATE INDEX idx_chat_pending_actions_id_user ON chat_pending_actions (id, user_id);

-- +goose StatementEnd
