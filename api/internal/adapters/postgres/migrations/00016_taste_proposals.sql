-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 16 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 16);

CREATE TABLE public.simkl_taste_proposals (
    id UUID PRIMARY KEY,
    simkl_user_id BIGINT NOT NULL CHECK (simkl_user_id > 0),
    thread_id UUID NOT NULL,
    turn_id UUID NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('explicit', 'inferred', 'correction')),
    scope TEXT,
    preference_key TEXT,
    value TEXT,
    polarity TEXT,
    previous_value TEXT,
    preference_id UUID,
    state TEXT NOT NULL CHECK (state IN ('pending', 'saved', 'cancelled')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (simkl_user_id, thread_id, turn_id),
    FOREIGN KEY (simkl_user_id, thread_id, turn_id)
        REFERENCES public.simkl_conversation_turns(simkl_user_id, thread_id, turn_id) ON DELETE CASCADE,
    CONSTRAINT simkl_taste_proposals_content_check CHECK (
        (state = 'pending' AND scope IS NOT NULL AND preference_key IS NOT NULL AND value IS NOT NULL AND polarity IS NOT NULL) OR
        (state <> 'pending' AND scope IS NULL AND preference_key IS NULL AND value IS NULL AND polarity IS NULL AND previous_value IS NULL AND preference_id IS NULL)
    )
);
CREATE INDEX simkl_taste_proposals_expiry_idx
    ON public.simkl_taste_proposals (expires_at) WHERE state = 'pending';

-- +goose Down
DROP TABLE public.simkl_taste_proposals;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 15 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 15);
