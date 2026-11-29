-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 6 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 6);

ALTER TABLE public.simkl_library_sync ADD COLUMN projection_dirty BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE public.simkl_episode_operations (
    id UUID PRIMARY KEY,
    simkl_user_id BIGINT NOT NULL CHECK (simkl_user_id > 0),
    media_type TEXT NOT NULL CHECK (media_type IN ('show', 'anime')),
    simkl_item_id BIGINT NOT NULL CHECK (simkl_item_id > 0),
    numbering TEXT NOT NULL CHECK (numbering IN ('season', 'absolute')),
    season INTEGER,
    episode_number INTEGER NOT NULL CHECK (episode_number > 0),
    state TEXT NOT NULL CHECK (state IN ('accepted', 'already_watched', 'rejected', 'temporarily_unavailable', 'uncertain')),
    verified_unwatched_at TIMESTAMPTZ,
    retry_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT simkl_episode_operations_target_check CHECK (
        (media_type = 'show' AND numbering = 'season' AND season IS NOT NULL AND season > 0) OR
        (media_type = 'anime' AND numbering = 'absolute' AND season IS NULL)
    )
);

CREATE UNIQUE INDEX simkl_episode_operations_target_idx
    ON public.simkl_episode_operations (simkl_user_id, media_type, simkl_item_id, numbering, COALESCE(season, 0), episode_number);

-- +goose Down
DROP INDEX public.simkl_episode_operations_target_idx;
DROP TABLE public.simkl_episode_operations;
ALTER TABLE public.simkl_library_sync DROP COLUMN projection_dirty;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 5 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 5);
