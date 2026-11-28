-- name: GetSchemaMarker :one
SELECT schema_name, schema_version
FROM public.milo_schema
WHERE singleton = TRUE;
