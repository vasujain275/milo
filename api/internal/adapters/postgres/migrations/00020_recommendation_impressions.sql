-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 20 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 20);

ALTER TABLE public.simkl_tonight_impressions
    ADD COLUMN source TEXT NOT NULL DEFAULT 'tonight'
        CONSTRAINT simkl_tonight_impressions_source_check CHECK (source IN ('tonight', 'discover', 'chat')),
    DROP CONSTRAINT simkl_tonight_impressions_request_id_key,
    ADD CONSTRAINT simkl_tonight_impressions_owner_source_request_key UNIQUE (simkl_user_id, source, request_id),
    ADD CONSTRAINT simkl_tonight_impressions_non_tonight_data_check CHECK (
        source = 'tonight' OR (
            controls = '{}'::jsonb AND
            refine_from_impression_id IS NULL AND refine_from_candidate_id IS NULL
        )
    ),
    ADD CONSTRAINT simkl_tonight_impressions_taste_source_check CHECK (
        (taste_profile_used AND taste_fingerprint IS NOT NULL AND source IN ('tonight', 'discover')) OR
        (NOT taste_profile_used AND taste_fingerprint IS NULL)
    );

ALTER TABLE public.simkl_tonight_impression_cards
    DROP CONSTRAINT simkl_tonight_impression_cards_position_check,
    ADD CONSTRAINT simkl_tonight_impression_cards_position_check CHECK (position BETWEEN 0 AND 11);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.simkl_tonight_impressions WHERE source <> 'tonight') OR
       EXISTS (SELECT 1 FROM public.simkl_tonight_impression_cards WHERE position > 2) THEN
        RAISE EXCEPTION 'cannot roll back recommendation impressions while Discover or chat impressions remain';
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE public.simkl_tonight_impression_cards
    DROP CONSTRAINT simkl_tonight_impression_cards_position_check,
    ADD CONSTRAINT simkl_tonight_impression_cards_position_check CHECK (position BETWEEN 0 AND 2);
ALTER TABLE public.simkl_tonight_impressions
    DROP CONSTRAINT simkl_tonight_impressions_non_tonight_data_check,
    DROP CONSTRAINT simkl_tonight_impressions_taste_source_check,
    DROP CONSTRAINT simkl_tonight_impressions_owner_source_request_key,
    ADD CONSTRAINT simkl_tonight_impressions_request_id_key UNIQUE (simkl_user_id, request_id),
    DROP CONSTRAINT simkl_tonight_impressions_source_check,
    DROP COLUMN source;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 19 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 19);
