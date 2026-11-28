-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 3 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 3);

ALTER TABLE public.auth_attempts DROP CONSTRAINT auth_attempts_mode_check;
ALTER TABLE public.auth_attempts ADD CONSTRAINT auth_attempts_mode_check CHECK (mode IN ('login', 'setup', 'recovery', 'invite'));
ALTER TABLE public.auth_attempts ADD COLUMN invite_id UUID;

CREATE TABLE public.simkl_invites (
    id UUID PRIMARY KEY,
    code_hash BYTEA NOT NULL UNIQUE,
    status TEXT NOT NULL CHECK (status IN ('active', 'used', 'revoked')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    used_at TIMESTAMPTZ,
    used_by BIGINT,
    revoked_at TIMESTAMPTZ
);
CREATE INDEX simkl_invites_expiry_idx ON public.simkl_invites (expires_at);

CREATE TABLE public.simkl_members (
    simkl_user_id BIGINT PRIMARY KEY,
    name TEXT NOT NULL,
    access_token_ciphertext TEXT,
    refresh_token_ciphertext TEXT,
    access_expires_at TIMESTAMPTZ,
    status TEXT NOT NULL CHECK (status IN ('active', 'revoked')),
    invite_id UUID NOT NULL UNIQUE REFERENCES public.simkl_invites(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at TIMESTAMPTZ,
    CHECK ((status = 'active' AND access_token_ciphertext IS NOT NULL AND refresh_token_ciphertext IS NOT NULL AND access_expires_at IS NOT NULL AND revoked_at IS NULL)
        OR (status = 'revoked' AND access_token_ciphertext IS NULL AND refresh_token_ciphertext IS NULL AND access_expires_at IS NULL AND revoked_at IS NOT NULL))
);

ALTER TABLE public.auth_attempts ADD CONSTRAINT auth_attempts_invite_id_fkey FOREIGN KEY (invite_id) REFERENCES public.simkl_invites(id);
CREATE INDEX auth_attempts_invite_expiry_idx ON public.auth_attempts (invite_id, expires_at);

-- +goose Down
DROP INDEX public.auth_attempts_invite_expiry_idx;
ALTER TABLE public.auth_attempts DROP CONSTRAINT auth_attempts_invite_id_fkey;
ALTER TABLE public.auth_attempts DROP COLUMN invite_id;
DROP TABLE public.simkl_members;
DROP INDEX public.simkl_invites_expiry_idx;
DROP TABLE public.simkl_invites;
ALTER TABLE public.auth_attempts DROP CONSTRAINT auth_attempts_mode_check;
ALTER TABLE public.auth_attempts ADD CONSTRAINT auth_attempts_mode_check CHECK (mode IN ('login', 'setup', 'recovery'));
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 2 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 2);
