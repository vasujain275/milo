-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 19 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 19);

CREATE TABLE public.simkl_tonight_impressions (
    id UUID PRIMARY KEY,
    simkl_user_id BIGINT NOT NULL,
    admin_user_id BIGINT,
    member_user_id BIGINT,
    request_id UUID NOT NULL,
    request_fingerprint BYTEA NOT NULL CONSTRAINT simkl_tonight_impressions_request_fingerprint_check CHECK (octet_length(request_fingerprint) = 32),
    taste_fingerprint BYTEA CONSTRAINT simkl_tonight_impressions_taste_fingerprint_check CHECK (taste_fingerprint IS NULL OR octet_length(taste_fingerprint) = 32),
    controls JSONB NOT NULL CONSTRAINT simkl_tonight_impressions_controls_check CHECK (jsonb_typeof(controls) = 'object'),
    response JSONB NOT NULL CONSTRAINT simkl_tonight_impressions_response_check CHECK (jsonb_typeof(response) = 'object'),
    taste_profile_used BOOLEAN NOT NULL,
    refine_from_impression_id UUID,
    refine_from_candidate_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (now() + INTERVAL '30 days'),
    CONSTRAINT simkl_tonight_impressions_account_check CHECK (simkl_user_id > 0),
    CONSTRAINT simkl_tonight_impressions_owner_check CHECK (
        (admin_user_id IS NOT NULL AND member_user_id IS NULL AND admin_user_id = simkl_user_id) OR
        (admin_user_id IS NULL AND member_user_id IS NOT NULL AND member_user_id = simkl_user_id)
    ),
    CONSTRAINT simkl_tonight_impressions_refinement_check CHECK (
        (refine_from_impression_id IS NULL AND refine_from_candidate_id IS NULL) OR
        (refine_from_impression_id IS NOT NULL AND refine_from_candidate_id IS NOT NULL)
    ),
    CONSTRAINT simkl_tonight_impressions_admin_user_id_fkey FOREIGN KEY (admin_user_id)
        REFERENCES public.simkl_admin(simkl_user_id) ON DELETE CASCADE,
    CONSTRAINT simkl_tonight_impressions_member_user_id_fkey FOREIGN KEY (member_user_id)
        REFERENCES public.simkl_members(simkl_user_id) ON DELETE CASCADE,
    CONSTRAINT simkl_tonight_impressions_owner_id_key UNIQUE (simkl_user_id, id),
    CONSTRAINT simkl_tonight_impressions_request_id_key UNIQUE (simkl_user_id, request_id)
);

CREATE INDEX simkl_tonight_impressions_expiry_idx
    ON public.simkl_tonight_impressions (simkl_user_id, expires_at);

CREATE TABLE public.simkl_tonight_impression_cards (
    id UUID PRIMARY KEY,
    simkl_user_id BIGINT NOT NULL,
    impression_id UUID NOT NULL,
    media_type TEXT NOT NULL CONSTRAINT simkl_tonight_impression_cards_media_type_check CHECK (media_type IN ('movie', 'show', 'anime')),
    simkl_item_id BIGINT NOT NULL CONSTRAINT simkl_tonight_impression_cards_item_id_check CHECK (simkl_item_id > 0),
    position SMALLINT NOT NULL CONSTRAINT simkl_tonight_impression_cards_position_check CHECK (position BETWEEN 0 AND 2),
    card JSONB NOT NULL CONSTRAINT simkl_tonight_impression_cards_card_check CHECK (jsonb_typeof(card) = 'object'),
    CONSTRAINT simkl_tonight_impression_cards_account_check CHECK (simkl_user_id > 0),
    CONSTRAINT simkl_tonight_impression_cards_owner_impression_fkey FOREIGN KEY (simkl_user_id, impression_id)
        REFERENCES public.simkl_tonight_impressions(simkl_user_id, id) ON DELETE CASCADE,
    CONSTRAINT simkl_tonight_impression_cards_owner_id_key UNIQUE (simkl_user_id, id),
    CONSTRAINT simkl_tonight_impression_cards_owner_typed_item_key UNIQUE (simkl_user_id, impression_id, media_type, simkl_item_id),
    CONSTRAINT simkl_tonight_impression_cards_owner_position_key UNIQUE (simkl_user_id, impression_id, position)
);

-- +goose Down
DROP TABLE public.simkl_tonight_impression_cards;
DROP INDEX public.simkl_tonight_impressions_expiry_idx;
DROP TABLE public.simkl_tonight_impressions;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 18 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 18);
