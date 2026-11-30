-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 8 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 8);

CREATE TABLE public.simkl_watchlist_operations (
    id UUID PRIMARY KEY,
    simkl_user_id BIGINT NOT NULL CHECK (simkl_user_id > 0),
    media_type TEXT NOT NULL CHECK (media_type IN ('movie', 'show', 'anime')),
    simkl_item_id BIGINT NOT NULL CHECK (simkl_item_id > 0),
    requested_status TEXT NOT NULL,
    expected_status TEXT,
    actual_status TEXT,
    state TEXT NOT NULL CHECK (state IN ('submitting', 'accepted', 'already_set', 'rejected', 'retryable', 'temporarily_unavailable', 'uncertain')),
    retry_at TIMESTAMPTZ,
    verified_unset_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT simkl_watchlist_operations_status_check CHECK (
        (media_type = 'movie' AND requested_status IN ('plantowatch', 'completed', 'dropped')) OR
        (media_type IN ('show', 'anime') AND requested_status IN ('watching', 'plantowatch', 'hold', 'completed', 'dropped'))
    )
);

CREATE INDEX simkl_watchlist_operations_account_idx
    ON public.simkl_watchlist_operations (simkl_user_id, created_at DESC);
CREATE UNIQUE INDEX simkl_watchlist_operations_open_target_idx
    ON public.simkl_watchlist_operations (simkl_user_id, media_type, simkl_item_id)
    WHERE state IN ('submitting', 'accepted', 'retryable', 'temporarily_unavailable', 'uncertain');

-- +goose Down
DROP INDEX public.simkl_watchlist_operations_open_target_idx;
DROP INDEX public.simkl_watchlist_operations_account_idx;
DROP TABLE public.simkl_watchlist_operations;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 7 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 7);
