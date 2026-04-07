-- +goose Up

-- Metadata cache table for storing provider responses
CREATE TABLE title_metadata_cache (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Provider identification
    provider TEXT NOT NULL CHECK (provider IN ('tmdb', 'anilist')),
    provider_id TEXT NOT NULL,
    title_type TEXT NOT NULL CHECK (title_type IN ('movie', 'tv', 'anime')),
    
    -- Cached data
    payload JSONB NOT NULL,
    
    -- Status for refresh logic
    status TEXT NOT NULL DEFAULT 'unknown' CHECK (status IN ('released', 'completed', 'airing', 'upcoming', 'unknown')),
    next_airing_at TIMESTAMPTZ,
    
    -- Cache metadata
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Unique constraint
    UNIQUE (provider, provider_id)
);

-- Index for lookups
CREATE INDEX idx_metadata_cache_lookup ON title_metadata_cache (provider, provider_id);
CREATE INDEX idx_metadata_cache_status ON title_metadata_cache (status) WHERE status IN ('airing', 'upcoming');
CREATE INDEX idx_metadata_cache_next_airing ON title_metadata_cache (next_airing_at) WHERE next_airing_at IS NOT NULL;

-- Add user columns for anime feature gating
ALTER TABLE users ADD COLUMN IF NOT EXISTS content_intent TEXT;
ALTER TABLE users ADD CONSTRAINT IF NOT EXISTS chk_users_content_intent CHECK (
    content_intent IS NULL OR content_intent IN ('western_only', 'anime_only', 'mixed')
);

-- +goose Down
ALTER TABLE users DROP CONSTRAINT IF EXISTS chk_users_content_intent;
ALTER TABLE users DROP COLUMN IF EXISTS content_intent;
DROP TABLE IF EXISTS title_metadata_cache;
