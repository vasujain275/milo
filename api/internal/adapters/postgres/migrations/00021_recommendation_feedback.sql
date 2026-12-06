-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 21 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 21);

CREATE TABLE public.simkl_recommendation_feedback (
    simkl_user_id BIGINT NOT NULL,
    request_id UUID NOT NULL,
    candidate_impression_id UUID NOT NULL,
    media_type TEXT NOT NULL CONSTRAINT simkl_recommendation_feedback_media_type_check CHECK (media_type IN ('movie', 'show', 'anime')),
    simkl_item_id BIGINT NOT NULL CONSTRAINT simkl_recommendation_feedback_item_id_check CHECK (simkl_item_id > 0),
    action TEXT NOT NULL CONSTRAINT simkl_recommendation_feedback_action_check CHECK (action IN ('loved', 'not_for_me', 'not_tonight')),
    reason TEXT CONSTRAINT simkl_recommendation_feedback_reason_check CHECK (
        (action = 'not_for_me' AND (reason IS NULL OR reason IN ('too_slow', 'too_dark', 'too_long', 'wrong_mood', 'not_my_genre'))) OR
        (action <> 'not_for_me' AND reason IS NULL)
    ),
    scope TEXT NOT NULL CONSTRAINT simkl_recommendation_feedback_scope_check CHECK (scope IN ('solo', 'group_session')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT simkl_recommendation_feedback_owner_check CHECK (simkl_user_id > 0),
    CONSTRAINT simkl_recommendation_feedback_pkey PRIMARY KEY (simkl_user_id, request_id),
    CONSTRAINT simkl_recommendation_feedback_owner_candidate_key UNIQUE (simkl_user_id, candidate_impression_id),
    CONSTRAINT simkl_recommendation_feedback_owner_candidate_fkey FOREIGN KEY (simkl_user_id, candidate_impression_id)
        REFERENCES public.simkl_tonight_impression_cards(simkl_user_id, id) ON DELETE CASCADE
);

CREATE INDEX simkl_recommendation_feedback_expiry_idx
    ON public.simkl_recommendation_feedback (simkl_user_id, expires_at);

-- +goose Down
DROP TABLE public.simkl_recommendation_feedback;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 20 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 20);
