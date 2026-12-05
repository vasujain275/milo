-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 15 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 15);

ALTER TABLE public.simkl_admin ADD COLUMN taste_memory_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE public.simkl_members ADD COLUMN taste_memory_enabled BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE public.simkl_members DROP COLUMN taste_memory_enabled;
ALTER TABLE public.simkl_admin DROP COLUMN taste_memory_enabled;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 14 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 14);
