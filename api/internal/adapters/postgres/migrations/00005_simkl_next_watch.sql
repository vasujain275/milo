-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 5 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 5);

ALTER TABLE public.simkl_library_items
    ADD COLUMN last_watched_at TIMESTAMPTZ,
    ADD COLUMN next_watch_marker TEXT,
    ADD COLUMN next_watch_state TEXT NOT NULL DEFAULT 'unsupported' CHECK (next_watch_state IN ('ready', 'no_eligible_episode', 'unsupported')),
    ADD COLUMN next_watch_title TEXT,
    ADD COLUMN next_watch_season INTEGER,
    ADD COLUMN next_watch_number INTEGER,
    ADD COLUMN next_watch_numbering TEXT CHECK (next_watch_numbering IN ('season', 'absolute')),
    ADD COLUMN next_watch_air_date DATE,
    ADD CONSTRAINT simkl_library_items_next_watch_ready_check CHECK (
        next_watch_state <> 'ready' OR (
            next_watch_marker IS NOT NULL AND next_watch_number IS NOT NULL AND next_watch_number > 0 AND
            next_watch_numbering IS NOT NULL AND
            (next_watch_numbering = 'absolute' OR (next_watch_numbering = 'season' AND next_watch_season IS NOT NULL AND next_watch_season > 0))
        )
    );

-- Existing cursors would otherwise skip the provider fields introduced here.
UPDATE public.simkl_library_sync SET activity_cursor = NULL;

-- +goose Down
ALTER TABLE public.simkl_library_sync SET activity_cursor = NULL;
ALTER TABLE public.simkl_library_items
    DROP CONSTRAINT simkl_library_items_next_watch_ready_check,
    DROP COLUMN next_watch_air_date,
    DROP COLUMN next_watch_numbering,
    DROP COLUMN next_watch_number,
    DROP COLUMN next_watch_season,
    DROP COLUMN next_watch_title,
    DROP COLUMN next_watch_state,
    DROP COLUMN next_watch_marker,
    DROP COLUMN last_watched_at;
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 4 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 4);
