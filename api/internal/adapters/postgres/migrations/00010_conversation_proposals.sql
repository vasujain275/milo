-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 10 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 10);

CREATE TABLE public.simkl_conversation_proposals (
    simkl_user_id BIGINT NOT NULL CONSTRAINT simkl_conversation_proposals_account_check CHECK (simkl_user_id > 0),
    thread_id UUID NOT NULL,
    turn_id UUID NOT NULL,
    id UUID NOT NULL,
    session_hash BYTEA NOT NULL CONSTRAINT simkl_conversation_proposals_session_hash_check CHECK (octet_length(session_hash) = 32),
    action TEXT NOT NULL CONSTRAINT simkl_conversation_proposals_action_check CHECK (action IN ('watchlist', 'episode_watched')),
    target JSONB NOT NULL,
    state TEXT NOT NULL CONSTRAINT simkl_conversation_proposals_state_check CHECK (state IN ('pending', 'claimed', 'confirmed', 'canceled', 'expired')),
    operation_id UUID,
    outcome JSONB,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (simkl_user_id, id),
    UNIQUE (simkl_user_id, thread_id, turn_id),
    FOREIGN KEY (simkl_user_id, thread_id, turn_id)
      REFERENCES public.simkl_conversation_turns(simkl_user_id, thread_id, turn_id) ON DELETE CASCADE,
    CONSTRAINT simkl_conversation_proposals_operation_shape_check CHECK ((state IN ('pending','expired','canceled') AND operation_id IS NULL) OR (state IN ('claimed','confirmed') AND operation_id IS NOT NULL))
);
CREATE INDEX simkl_conversation_proposals_expiry_idx ON public.simkl_conversation_proposals (expires_at) WHERE state = 'pending';

-- +goose Down
DROP INDEX public.simkl_conversation_proposals_expiry_idx;
DROP TABLE public.simkl_conversation_proposals;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 9 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 9);
