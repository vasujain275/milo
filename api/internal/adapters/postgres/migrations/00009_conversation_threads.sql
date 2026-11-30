-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 9 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 9);

CREATE TABLE public.simkl_conversation_threads (
    id UUID PRIMARY KEY,
    simkl_user_id BIGINT NOT NULL CONSTRAINT simkl_conversation_threads_account_check CHECK (simkl_user_id > 0),
    generation UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    turn_count INTEGER NOT NULL DEFAULT 0 CONSTRAINT simkl_conversation_threads_turn_count_check CHECK (turn_count BETWEEN 0 AND 100),
    UNIQUE (simkl_user_id, id)
);

CREATE TABLE public.simkl_conversation_turns (
    simkl_user_id BIGINT NOT NULL CONSTRAINT simkl_conversation_turns_account_check CHECK (simkl_user_id > 0),
    thread_id UUID NOT NULL,
    turn_id UUID NOT NULL,
    request_hash BYTEA NOT NULL CONSTRAINT simkl_conversation_turns_hash_check CHECK (octet_length(request_hash) = 32),
    request_json JSONB NOT NULL,
    state TEXT NOT NULL CONSTRAINT simkl_conversation_turns_state_check CHECK (state IN ('pending', 'completed', 'failed', 'canceled')),
    reply TEXT,
    recommendations JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    lease_until TIMESTAMPTZ,
    run_token UUID,
    completed_at TIMESTAMPTZ,
    PRIMARY KEY (simkl_user_id, thread_id, turn_id),
    FOREIGN KEY (simkl_user_id, thread_id)
        REFERENCES public.simkl_conversation_threads(simkl_user_id, id) ON DELETE CASCADE,
    CONSTRAINT simkl_conversation_turns_pending_shape_check CHECK ((state = 'pending' AND lease_until IS NOT NULL AND completed_at IS NULL) OR
           (state <> 'pending' AND lease_until IS NULL AND completed_at IS NOT NULL)),
    CONSTRAINT simkl_conversation_turns_result_shape_check CHECK ((state = 'completed' AND reply IS NOT NULL AND recommendations IS NOT NULL) OR
           (state <> 'completed' AND reply IS NULL AND recommendations IS NULL))
);

CREATE INDEX simkl_conversation_threads_account_idx
    ON public.simkl_conversation_threads (simkl_user_id, updated_at DESC);
CREATE INDEX simkl_conversation_turns_thread_idx
    ON public.simkl_conversation_turns (simkl_user_id, thread_id, created_at DESC);
CREATE INDEX simkl_conversation_turns_lease_idx
    ON public.simkl_conversation_turns (lease_until)
    WHERE state = 'pending';

-- +goose Down
DROP INDEX public.simkl_conversation_turns_lease_idx;
DROP INDEX public.simkl_conversation_turns_thread_idx;
DROP INDEX public.simkl_conversation_threads_account_idx;
DROP TABLE public.simkl_conversation_turns;
DROP TABLE public.simkl_conversation_threads;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 8 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 8);
