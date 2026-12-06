-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 23 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 23);

CREATE TABLE public.simkl_recommendation_outcomes (
    simkl_user_id BIGINT NOT NULL,
    candidate_impression_id UUID NOT NULL,
    media_type TEXT NOT NULL CONSTRAINT simkl_recommendation_outcomes_media_type_check CHECK (media_type IN ('movie','show','anime')),
    simkl_item_id BIGINT NOT NULL CONSTRAINT simkl_recommendation_outcomes_item_id_check CHECK (simkl_item_id > 0),
    outcome_kind TEXT NOT NULL CONSTRAINT simkl_recommendation_outcomes_kind_check CHECK (outcome_kind IN ('watched','rating')),
    rating_band TEXT CONSTRAINT simkl_recommendation_outcomes_rating_check CHECK (rating_band IS NULL OR rating_band IN ('positive','neutral','negative')),
    observed_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT simkl_recommendation_outcomes_owner_check CHECK (simkl_user_id > 0),
    CONSTRAINT simkl_recommendation_outcomes_kind_value_check CHECK ((outcome_kind='watched' AND rating_band IS NULL) OR (outcome_kind='rating' AND rating_band IS NOT NULL)),
    CONSTRAINT simkl_recommendation_outcomes_pkey PRIMARY KEY (simkl_user_id,candidate_impression_id,outcome_kind),
    CONSTRAINT simkl_recommendation_outcomes_owner_card_fkey FOREIGN KEY (simkl_user_id,candidate_impression_id)
        REFERENCES public.simkl_tonight_impression_cards(simkl_user_id,id) ON DELETE CASCADE
);
CREATE INDEX simkl_recommendation_outcomes_expiry_idx
    ON public.simkl_recommendation_outcomes(simkl_user_id,expires_at);
CREATE INDEX simkl_tonight_impression_cards_owner_title_idx
    ON public.simkl_tonight_impression_cards(simkl_user_id,media_type,simkl_item_id);

-- +goose Down
DROP TABLE public.simkl_recommendation_outcomes;
DROP INDEX public.simkl_tonight_impression_cards_owner_title_idx;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 22 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 22);
