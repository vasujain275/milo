-- 00002_local_first_watch_history.sql
-- +goose Up
-- +goose StatementBegin

-- Rename source_provider to source
ALTER TABLE watch_history RENAME COLUMN source_provider TO source;

-- Drop the old unique constraint
ALTER TABLE watch_history DROP CONSTRAINT uq_watch_history_user_title_provider;

-- Drop the old CHECK constraint
ALTER TABLE watch_history DROP CONSTRAINT chk_watch_history_provider;

-- Add new CHECK constraint with updated values
ALTER TABLE watch_history ADD CONSTRAINT chk_watch_history_source CHECK (source IN ('manual_chat', 'manual_ui', 'import_trakt', 'import_anilist', 'import_mal'));

-- Add new unique constraint (one entry per user per title)
ALTER TABLE watch_history ADD CONSTRAINT uq_watch_history_user_title UNIQUE (user_id, unified_title_id);

-- Drop synced_at column
ALTER TABLE watch_history DROP COLUMN synced_at;

-- Add provider-specific sync timestamp columns
ALTER TABLE watch_history ADD COLUMN provider_trakt_synced_at TIMESTAMPTZ;
ALTER TABLE watch_history ADD COLUMN provider_anilist_synced_at TIMESTAMPTZ;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- Remove provider-specific sync columns
ALTER TABLE watch_history DROP COLUMN provider_anilist_synced_at;
ALTER TABLE watch_history DROP COLUMN provider_trakt_synced_at;

-- Re-add synced_at column
ALTER TABLE watch_history ADD COLUMN synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

-- Drop the new unique constraint
ALTER TABLE watch_history DROP CONSTRAINT uq_watch_history_user_title;

-- Drop the new CHECK constraint
ALTER TABLE watch_history DROP CONSTRAINT chk_watch_history_source;

-- Re-add old CHECK constraint
ALTER TABLE watch_history ADD CONSTRAINT chk_watch_history_provider CHECK (source_provider IN ('anilist', 'trakt', 'mal', 'manual'));

-- Re-add old unique constraint
ALTER TABLE watch_history ADD CONSTRAINT uq_watch_history_user_title_provider UNIQUE (user_id, unified_title_id, source_provider);

-- Rename source back to source_provider
ALTER TABLE watch_history RENAME COLUMN source TO source_provider;

-- +goose StatementEnd
