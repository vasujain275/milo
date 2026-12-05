-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 18 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 18);

ALTER TABLE public.simkl_taste_preferences
    ADD COLUMN hard BOOLEAN NOT NULL DEFAULT false,
    ADD CONSTRAINT simkl_taste_preferences_hard_check CHECK (
        NOT hard OR (preference_key = 'genre' AND polarity = 'avoid' AND source IN ('user_explicit', 'user_correction'))
    );

-- +goose Down
ALTER TABLE public.simkl_taste_preferences
    DROP CONSTRAINT simkl_taste_preferences_hard_check,
    DROP COLUMN hard;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 17 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 17);
