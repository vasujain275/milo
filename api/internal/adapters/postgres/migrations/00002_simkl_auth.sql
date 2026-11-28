-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 2 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 2);

CREATE TABLE public.simkl_admin (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    simkl_user_id BIGINT NOT NULL UNIQUE,
    access_token_ciphertext TEXT NOT NULL,
    refresh_token_ciphertext TEXT NOT NULL,
    access_expires_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE public.auth_attempts (
    id UUID PRIMARY KEY,
    state_hash BYTEA NOT NULL UNIQUE,
    device_challenge TEXT NOT NULL,
    device_verifier_ciphertext TEXT,
    mode TEXT NOT NULL CHECK (mode IN ('login', 'setup', 'recovery')),
    status TEXT NOT NULL CHECK (status IN ('pending', 'callback_received', 'processing', 'complete', 'denied', 'cancelled', 'expired')),
    authorization_code_ciphertext TEXT,
    simkl_user_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX auth_attempts_expiry_idx ON public.auth_attempts (expires_at);
CREATE UNIQUE INDEX auth_recovery_single_open_idx ON public.auth_attempts (mode) WHERE mode = 'recovery' AND status IN ('pending', 'callback_received', 'processing');

CREATE TABLE public.milo_sessions (
    token_hash BYTEA PRIMARY KEY,
    simkl_user_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ
);

-- +goose Down
DROP TABLE public.milo_sessions;
DROP TABLE public.auth_attempts;
DROP TABLE public.simkl_admin;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 1 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 1);
