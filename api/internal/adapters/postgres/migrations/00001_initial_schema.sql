-- 00001_initial_schema.sql
-- +goose Up
-- +goose StatementBegin

-- Enable extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

------------------------------------------------------------
-- AUTH DOMAIN
------------------------------------------------------------

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    google_id TEXT NOT NULL,
    email TEXT NOT NULL,
    name TEXT NOT NULL,
    picture_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL,
    CONSTRAINT uq_users_google_id UNIQUE (google_id),
    CONSTRAINT uq_users_email UNIQUE (email)
);

CREATE INDEX idx_users_email ON users (email) WHERE deleted_at IS NULL;
CREATE INDEX idx_users_google_id ON users (google_id) WHERE deleted_at IS NULL;

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_name TEXT NOT NULL DEFAULT 'Unknown Device',
    device_type TEXT NOT NULL DEFAULT 'unknown',
    ip_address INET,
    user_agent TEXT,
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ NULL,
    CONSTRAINT chk_sessions_device_type CHECK (device_type IN ('android', 'ios', 'web', 'unknown'))
);

CREATE INDEX idx_sessions_user_id ON sessions (user_id);
CREATE INDEX idx_sessions_user_id_active ON sessions (user_id) WHERE revoked_at IS NULL;

CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id UUID NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    family_id UUID NOT NULL,
    generation INT NOT NULL DEFAULT 1,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_refresh_tokens_session_id ON refresh_tokens (session_id);
CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens (family_id);
CREATE INDEX idx_refresh_tokens_token_hash ON refresh_tokens (token_hash);

CREATE TABLE provider_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    provider_user_id TEXT NOT NULL,
    provider_username TEXT,
    access_token_encrypted TEXT NOT NULL,
    refresh_token_encrypted TEXT,
    token_nonce TEXT NOT NULL,
    expires_at TIMESTAMPTZ,
    scopes TEXT[],
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_provider_tokens_user_provider UNIQUE (user_id, provider),
    CONSTRAINT chk_provider_tokens_provider CHECK (provider IN ('anilist', 'trakt', 'mal', 'tmdb'))
);

CREATE INDEX idx_provider_tokens_user_id ON provider_tokens (user_id);

CREATE TABLE oauth_states (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    state TEXT NOT NULL,
    code_verifier TEXT,
    redirect_uri TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_oauth_states_state UNIQUE (state),
    CONSTRAINT chk_oauth_states_provider CHECK (provider IN ('anilist', 'trakt', 'mal', 'tmdb'))
);

CREATE INDEX idx_oauth_states_state ON oauth_states (state);
CREATE INDEX idx_oauth_states_expires_at ON oauth_states (expires_at);

------------------------------------------------------------
-- CORE DOMAIN
------------------------------------------------------------

CREATE TABLE conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT,
    summary TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

CREATE INDEX idx_conversations_user_id ON conversations (user_id);
CREATE INDEX idx_conversations_user_active ON conversations (user_id, updated_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    content TEXT NOT NULL,
    cards JSONB,
    tokens_used INT,
    model_used TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL,
    CONSTRAINT chk_messages_role CHECK (role IN ('user', 'assistant', 'system'))
);

CREATE INDEX idx_messages_conversation_id ON messages (conversation_id);
CREATE INDEX idx_messages_conversation_active ON messages (conversation_id, created_at ASC) WHERE deleted_at IS NULL;
CREATE INDEX idx_messages_cards ON messages USING GIN (cards) WHERE cards IS NOT NULL;

CREATE TABLE unified_titles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    canonical_name TEXT NOT NULL,
    title_type TEXT NOT NULL,
    year INT,
    poster_url TEXT,
    synopsis TEXT,
    genres TEXT[],
    themes TEXT[],
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_unified_titles_type CHECK (title_type IN ('anime', 'movie', 'tv_show', 'ova', 'special'))
);

CREATE INDEX idx_unified_titles_canonical_name ON unified_titles (canonical_name);
CREATE INDEX idx_unified_titles_type ON unified_titles (title_type);
CREATE INDEX idx_unified_titles_genres ON unified_titles USING GIN (genres);
CREATE INDEX idx_unified_titles_name_fts ON unified_titles USING GIN (to_tsvector('english', canonical_name));

CREATE TABLE title_provider_ids (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    unified_title_id UUID NOT NULL REFERENCES unified_titles(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    provider_id TEXT NOT NULL,
    provider_url TEXT,
    provider_title TEXT,
    confidence REAL NOT NULL DEFAULT 1.0,
    source TEXT NOT NULL DEFAULT 'api',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_title_provider_ids_provider_id UNIQUE (provider, provider_id),
    CONSTRAINT chk_title_provider_ids_provider CHECK (provider IN ('anilist', 'tmdb', 'trakt', 'mal', 'imdb', 'tvdb')),
    CONSTRAINT chk_title_provider_ids_confidence CHECK (confidence >= 0.0 AND confidence <= 1.0)
);

CREATE INDEX idx_title_provider_ids_unified ON title_provider_ids (unified_title_id);
CREATE INDEX idx_title_provider_ids_lookup ON title_provider_ids (provider, provider_id);

CREATE TABLE watch_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    unified_title_id UUID NOT NULL REFERENCES unified_titles(id) ON DELETE RESTRICT,
    source_provider TEXT NOT NULL,
    provider_entry_id TEXT,
    status TEXT NOT NULL DEFAULT 'unknown',
    progress INT NOT NULL DEFAULT 0,
    total_episodes INT,
    rating INT,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    last_watched_at TIMESTAMPTZ,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_watch_history_user_title_provider UNIQUE (user_id, unified_title_id, source_provider),
    CONSTRAINT chk_watch_history_status CHECK (status IN ('watching', 'completed', 'on_hold', 'dropped', 'plan_to_watch', 'unknown')),
    CONSTRAINT chk_watch_history_rating CHECK (rating IS NULL OR (rating >= 0 AND rating <= 100)),
    CONSTRAINT chk_watch_history_provider CHECK (source_provider IN ('anilist', 'trakt', 'mal', 'manual'))
);

CREATE INDEX idx_watch_history_user_id ON watch_history (user_id);
CREATE INDEX idx_watch_history_unified_title_id ON watch_history (unified_title_id);
CREATE INDEX idx_watch_history_user_status ON watch_history (user_id, status);

CREATE TABLE user_preferences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    preference_type TEXT NOT NULL,
    value TEXT NOT NULL,
    confidence REAL NOT NULL DEFAULT 0.5,
    source TEXT NOT NULL DEFAULT 'inferred',
    context TEXT,
    first_observed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_reinforced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    observation_count INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_preferences_user_type_value UNIQUE (user_id, preference_type, value),
    CONSTRAINT chk_user_preferences_confidence CHECK (confidence >= 0.0 AND confidence <= 1.0),
    CONSTRAINT chk_user_preferences_type CHECK (preference_type IN ('genre', 'theme', 'mood', 'pacing', 'era', 'studio', 'director', 'voice_actor', 'content_warning', 'dislike'))
);

CREATE INDEX idx_user_preferences_user_id ON user_preferences (user_id);
CREATE INDEX idx_user_preferences_user_type ON user_preferences (user_id, preference_type);

------------------------------------------------------------
-- USER FEATURES DOMAIN
------------------------------------------------------------

CREATE TABLE feedback (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    message_id UUID REFERENCES messages(id) ON DELETE SET NULL,
    unified_title_id UUID REFERENCES unified_titles(id) ON DELETE SET NULL,
    feedback_type TEXT NOT NULL,
    comment TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_feedback_type CHECK (feedback_type IN ('thumbs_up', 'thumbs_down', 'helpful', 'not_helpful', 'wrong', 'offensive')),
    CONSTRAINT chk_feedback_has_target CHECK (message_id IS NOT NULL OR unified_title_id IS NOT NULL)
);

CREATE INDEX idx_feedback_user_id ON feedback (user_id);
CREATE INDEX idx_feedback_message_id ON feedback (message_id) WHERE message_id IS NOT NULL;

CREATE TABLE blocked_titles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    unified_title_id UUID NOT NULL REFERENCES unified_titles(id) ON DELETE CASCADE,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_blocked_titles_user_title UNIQUE (user_id, unified_title_id)
);

CREATE INDEX idx_blocked_titles_user_id ON blocked_titles (user_id);

CREATE TABLE watchlist (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    unified_title_id UUID NOT NULL REFERENCES unified_titles(id) ON DELETE CASCADE,
    priority INT NOT NULL DEFAULT 0,
    notes TEXT,
    source TEXT NOT NULL DEFAULT 'manual',
    source_message_id UUID REFERENCES messages(id) ON DELETE SET NULL,
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_watchlist_user_title UNIQUE (user_id, unified_title_id),
    CONSTRAINT chk_watchlist_source CHECK (source IN ('manual', 'recommendation', 'import'))
);

CREATE INDEX idx_watchlist_user_id ON watchlist (user_id);
CREATE INDEX idx_watchlist_user_priority ON watchlist (user_id, priority DESC, added_at ASC);

CREATE TABLE notification_preferences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    push_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    push_new_recommendations BOOLEAN NOT NULL DEFAULT TRUE,
    push_provider_sync BOOLEAN NOT NULL DEFAULT FALSE,
    email_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    email_digest_frequency TEXT NOT NULL DEFAULT 'never',
    quiet_hours_start INT,
    quiet_hours_end INT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_notification_preferences_user UNIQUE (user_id),
    CONSTRAINT chk_notification_preferences_digest CHECK (email_digest_frequency IN ('never', 'daily', 'weekly', 'monthly'))
);

CREATE UNIQUE INDEX idx_notification_preferences_user ON notification_preferences (user_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS notification_preferences;
DROP TABLE IF EXISTS watchlist;
DROP TABLE IF EXISTS blocked_titles;
DROP TABLE IF EXISTS feedback;
DROP TABLE IF EXISTS user_preferences;
DROP TABLE IF EXISTS watch_history;
DROP TABLE IF EXISTS title_provider_ids;
DROP TABLE IF EXISTS unified_titles;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS conversations;
DROP TABLE IF EXISTS oauth_states;
DROP TABLE IF EXISTS provider_tokens;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
-- +goose StatementEnd
