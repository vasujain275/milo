-- 00003_provider_api_cache.sql
-- +goose Up
-- +goose StatementBegin

CREATE TABLE provider_api_cache (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider TEXT NOT NULL,
    operation TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    request JSONB NOT NULL,
    response JSONB NOT NULL,
    status_code INT,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    stale_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_provider_api_cache_lookup UNIQUE (provider, operation, request_hash),
    CONSTRAINT chk_provider_api_cache_provider CHECK (provider IN ('tmdb', 'anilist'))
);

CREATE INDEX idx_provider_api_cache_expires_at ON provider_api_cache (expires_at);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS provider_api_cache;
-- +goose StatementEnd
