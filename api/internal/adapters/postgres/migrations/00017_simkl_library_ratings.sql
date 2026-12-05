-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 17 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 17);

ALTER TABLE public.simkl_library_items
    ADD COLUMN user_rating SMALLINT CHECK (user_rating BETWEEN 1 AND 10);

-- NULL means an existing account still needs one full all-items snapshot to
-- establish the rating projection. The marker is advanced with that snapshot.
ALTER TABLE public.simkl_library_sync
    ADD COLUMN ratings_projected_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE public.simkl_library_sync DROP COLUMN ratings_projected_at;
ALTER TABLE public.simkl_library_items DROP COLUMN user_rating;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 16 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 16);
