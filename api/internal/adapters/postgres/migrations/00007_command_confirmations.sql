-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 7 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 7);

CREATE TABLE public.simkl_command_confirmations (
    id UUID PRIMARY KEY,
    session_token_hash BYTEA NOT NULL REFERENCES public.milo_sessions(token_hash) ON DELETE CASCADE,
    simkl_user_id BIGINT NOT NULL CHECK (simkl_user_id > 0),
    media_type TEXT NOT NULL CHECK (media_type IN ('show', 'anime')),
    simkl_item_id BIGINT NOT NULL CHECK (simkl_item_id > 0),
    numbering TEXT NOT NULL CHECK (numbering IN ('season', 'absolute')),
    season INTEGER,
    episode_number INTEGER NOT NULL CHECK (episode_number > 0),
    series_title TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'claimed', 'canceled')),
    operation_id UUID REFERENCES public.simkl_episode_operations(id),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT simkl_command_confirmations_target_check CHECK (
        (media_type = 'show' AND numbering = 'season' AND season IS NOT NULL AND season > 0) OR
        (media_type = 'anime' AND numbering = 'absolute' AND season IS NULL)
    ),
    CONSTRAINT simkl_command_confirmations_claim_check CHECK (
        (status IN ('pending', 'canceled') AND operation_id IS NULL) OR (status = 'claimed' AND operation_id IS NOT NULL)
    )
);

CREATE INDEX simkl_command_confirmations_expiry_idx
    ON public.simkl_command_confirmations (expires_at);

-- +goose Down
DROP INDEX public.simkl_command_confirmations_expiry_idx;
DROP TABLE public.simkl_command_confirmations;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 6 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 6);
