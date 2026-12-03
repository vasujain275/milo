-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 13 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 13);

ALTER TABLE public.simkl_library_sync
    ADD COLUMN account_tier TEXT NOT NULL DEFAULT 'unknown'
    CHECK (account_tier IN ('free', 'pro', 'vip', 'unknown'));

-- +goose Down
ALTER TABLE public.simkl_library_sync DROP COLUMN account_tier;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 12 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 12);
