-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 4 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 4);

CREATE TABLE public.simkl_library_sync (
    simkl_user_id BIGINT PRIMARY KEY CHECK (simkl_user_id > 0),
    activity_cursor TIMESTAMPTZ,
    last_success_at TIMESTAMPTZ,
    last_attempt_at TIMESTAMPTZ,
    retry_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE public.simkl_library_items (
    simkl_user_id BIGINT NOT NULL CHECK (simkl_user_id > 0),
    media_type TEXT NOT NULL CHECK (media_type IN ('movie', 'show', 'anime')),
    simkl_item_id BIGINT NOT NULL CHECK (simkl_item_id > 0),
    title TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('watching', 'completed', 'plantowatch', 'hold', 'dropped')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (simkl_user_id, media_type, simkl_item_id)
);

CREATE INDEX simkl_library_items_user_type_status_idx
    ON public.simkl_library_items (simkl_user_id, media_type, status);

-- +goose Down
DROP INDEX public.simkl_library_items_user_type_status_idx;
DROP TABLE public.simkl_library_items;
DROP TABLE public.simkl_library_sync;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 3 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 3);
