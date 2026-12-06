-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 24 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 24);

CREATE TABLE public.simkl_tonight_ai_requests (
    simkl_user_id BIGINT NOT NULL,
    request_id UUID NOT NULL,
    request_fingerprint BYTEA NOT NULL CONSTRAINT simkl_tonight_ai_requests_fingerprint_check CHECK (octet_length(request_fingerprint)=32),
    evidence_fingerprint BYTEA NOT NULL CONSTRAINT simkl_tonight_ai_requests_evidence_check CHECK (octet_length(evidence_fingerprint)=32),
    run_token UUID NOT NULL,
    state TEXT NOT NULL CONSTRAINT simkl_tonight_ai_requests_state_check CHECK (state IN ('pending','completed','terminal','indeterminate')),
    status TEXT NOT NULL CONSTRAINT simkl_tonight_ai_requests_status_check CHECK (status IN ('disabled','misconfigured','in_progress','conflict','success','no_fit','insufficient_evidence','provider_unavailable','timeout','invalid_model_output','stale_evidence','indeterminate')),
    response JSONB CONSTRAINT simkl_tonight_ai_requests_response_check CHECK (response IS NULL OR jsonb_typeof(response)='object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    reservation_expires_at TIMESTAMPTZ NOT NULL DEFAULT now() + interval '30 seconds',
    expires_at TIMESTAMPTZ NOT NULL DEFAULT now() + interval '30 days',
    CONSTRAINT simkl_tonight_ai_requests_owner_check CHECK (simkl_user_id > 0),
    CONSTRAINT simkl_tonight_ai_requests_pkey PRIMARY KEY (simkl_user_id,request_id),
    CONSTRAINT simkl_tonight_ai_requests_state_response_check CHECK ((state='pending' AND response IS NULL) OR (state<>'pending' AND response IS NOT NULL))
);
CREATE INDEX simkl_tonight_ai_requests_expiry_idx ON public.simkl_tonight_ai_requests(simkl_user_id,expires_at);

-- +goose Down
DROP TABLE public.simkl_tonight_ai_requests;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 23 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 23);
