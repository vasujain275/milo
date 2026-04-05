-- name: GetCachedMetadata :one
SELECT * FROM title_metadata_cache
WHERE provider = $1 AND provider_id = $2;

-- name: UpsertCachedMetadata :one
INSERT INTO title_metadata_cache (
    provider, provider_id, title_type, payload, status, next_airing_at, fetched_at
) VALUES (
    $1, $2, $3, $4, $5, $6, NOW()
)
ON CONFLICT (provider, provider_id) DO UPDATE SET
    payload = EXCLUDED.payload,
    title_type = EXCLUDED.title_type,
    status = EXCLUDED.status,
    next_airing_at = EXCLUDED.next_airing_at,
    fetched_at = NOW(),
    updated_at = NOW()
RETURNING *;

-- name: GetStaleAiringMetadata :many
SELECT * FROM title_metadata_cache
WHERE status IN ('airing', 'upcoming')
  AND (next_airing_at IS NULL OR next_airing_at < NOW())
LIMIT $1;

-- name: DeleteCachedMetadata :exec
DELETE FROM title_metadata_cache
WHERE provider = $1 AND provider_id = $2;

-- name: GetCachedMetadataBatch :many
SELECT * FROM title_metadata_cache
WHERE (provider, provider_id) IN (
    SELECT unnest($1::text[]), unnest($2::text[])
);
