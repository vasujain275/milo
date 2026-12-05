-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 14 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 14);

CREATE TABLE public.simkl_taste_preferences (
    id UUID PRIMARY KEY,
    simkl_user_id BIGINT NOT NULL CONSTRAINT simkl_taste_preferences_account_check CHECK (simkl_user_id > 0),
    admin_user_id BIGINT REFERENCES public.simkl_admin(simkl_user_id) ON DELETE CASCADE,
    member_user_id BIGINT REFERENCES public.simkl_members(simkl_user_id) ON DELETE CASCADE,
    scope TEXT NOT NULL CONSTRAINT simkl_taste_preferences_scope_check CHECK (scope IN ('all', 'movie', 'show', 'anime')),
    preference_key TEXT NOT NULL CONSTRAINT simkl_taste_preferences_key_check CHECK (preference_key IN ('genre', 'tone', 'pacing', 'runtime', 'language', 'format')),
    value TEXT NOT NULL CONSTRAINT simkl_taste_preferences_value_check CHECK (length(value) BETWEEN 1 AND 80 AND value = lower(btrim(value))),
    polarity TEXT NOT NULL CONSTRAINT simkl_taste_preferences_polarity_check CHECK (polarity IN ('like', 'avoid')),
    source TEXT NOT NULL CONSTRAINT simkl_taste_preferences_source_check CHECK (source IN ('user_explicit', 'user_correction', 'confirmed_inference')),
    evidence_type TEXT,
    evidence_id BIGINT,
    confidence DOUBLE PRECISION,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT simkl_taste_preferences_owner_check CHECK (
        (admin_user_id IS NOT NULL AND member_user_id IS NULL AND admin_user_id = simkl_user_id) OR
        (admin_user_id IS NULL AND member_user_id IS NOT NULL AND member_user_id = simkl_user_id)
    ),
    CONSTRAINT simkl_taste_preferences_evidence_check CHECK (
        (evidence_type IS NULL AND evidence_id IS NULL) OR
        (evidence_type IS NOT NULL AND evidence_id IS NOT NULL AND evidence_type IN ('movie', 'show', 'anime') AND evidence_id > 0)
    ),
    CONSTRAINT simkl_taste_preferences_confidence_check CHECK (
        (source = 'confirmed_inference' AND confidence IS NOT NULL AND confidence BETWEEN 0 AND 1) OR
        (source <> 'confirmed_inference' AND confidence IS NULL)
    )
);

CREATE UNIQUE INDEX simkl_taste_preferences_value_idx
    ON public.simkl_taste_preferences (simkl_user_id, scope, preference_key, value);
CREATE INDEX simkl_taste_preferences_account_idx
    ON public.simkl_taste_preferences (simkl_user_id, created_at, id);

-- +goose Down
DROP TABLE public.simkl_taste_preferences;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 13 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 13);
