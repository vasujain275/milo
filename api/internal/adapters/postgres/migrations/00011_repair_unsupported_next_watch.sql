-- +goose Up
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 11 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 11);

-- The previous date parser could leave otherwise valid provider candidates
-- cached as unsupported. Re-fetch only accounts with a marked watching row;
-- keep the cached projection available until the next explicit refresh.
UPDATE public.simkl_library_sync AS sync
SET activity_cursor = NULL
WHERE EXISTS (
    SELECT 1
    FROM public.simkl_library_items AS item
    WHERE item.simkl_user_id = sync.simkl_user_id
      AND item.media_type IN ('show', 'anime')
      AND item.status = 'watching'
      AND item.next_watch_marker IS NOT NULL
      AND item.next_watch_state = 'unsupported'
);

-- +goose Down
ALTER TABLE public.milo_schema DROP CONSTRAINT milo_schema_schema_version_check;
UPDATE public.milo_schema SET schema_version = 10 WHERE singleton;
ALTER TABLE public.milo_schema ADD CONSTRAINT milo_schema_schema_version_check CHECK (schema_version = 10);
