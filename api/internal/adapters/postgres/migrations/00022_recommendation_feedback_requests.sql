-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 22 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 22);

ALTER TABLE public.simkl_recommendation_feedback
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT now();
UPDATE public.simkl_recommendation_feedback SET updated_at=created_at;

CREATE TABLE public.simkl_recommendation_feedback_requests (
    simkl_user_id BIGINT NOT NULL,
    request_id UUID NOT NULL,
    candidate_impression_id UUID NOT NULL,
    operation TEXT NOT NULL CONSTRAINT simkl_recommendation_feedback_requests_operation_check CHECK (operation IN ('post','revise','delete')),
    request_fingerprint BYTEA NOT NULL CONSTRAINT simkl_recommendation_feedback_requests_fingerprint_check CHECK (octet_length(request_fingerprint)=32),
    response JSONB NOT NULL CONSTRAINT simkl_recommendation_feedback_requests_response_check CHECK (jsonb_typeof(response)='object'),
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT simkl_recommendation_feedback_requests_owner_check CHECK (simkl_user_id > 0),
    CONSTRAINT simkl_recommendation_feedback_requests_pkey PRIMARY KEY (simkl_user_id, request_id),
    CONSTRAINT simkl_recommendation_feedback_requests_card_fkey FOREIGN KEY (simkl_user_id,candidate_impression_id)
        REFERENCES public.simkl_tonight_impression_cards(simkl_user_id,id) ON DELETE CASCADE
);
CREATE INDEX simkl_recommendation_feedback_requests_expiry_idx
    ON public.simkl_recommendation_feedback_requests(simkl_user_id,expires_at);

-- +goose Down
DROP TABLE public.simkl_recommendation_feedback_requests;
ALTER TABLE public.simkl_recommendation_feedback DROP COLUMN updated_at;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 21 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 21);
