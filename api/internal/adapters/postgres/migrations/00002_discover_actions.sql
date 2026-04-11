-- 00002_discover_actions.sql
-- +goose Up
-- +goose StatementBegin

CREATE TABLE discover_actions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    unified_title_id UUID NOT NULL REFERENCES unified_titles(id) ON DELETE CASCADE,
    action_type TEXT NOT NULL,
    feed_id TEXT NOT NULL,
    section_id TEXT NOT NULL,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_discover_actions_type CHECK (
        action_type IN ('add_to_watchlist', 'mark_watched', 'hide', 'block_title', 'more_like_this', 'less_like_this')
    )
);

CREATE INDEX idx_discover_actions_user_created ON discover_actions (user_id, created_at DESC);
CREATE INDEX idx_discover_actions_user_action_created ON discover_actions (user_id, action_type, created_at DESC);
CREATE INDEX idx_discover_actions_user_title_created ON discover_actions (user_id, unified_title_id, created_at DESC);
CREATE INDEX idx_discover_actions_active_hides ON discover_actions (user_id, expires_at DESC)
    WHERE action_type = 'hide';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS discover_actions;
-- +goose StatementEnd
