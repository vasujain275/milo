-- name: GetCachedMetadata :one
SELECT * FROM title_metadata_cache
WHERE provider = $1 AND provider_id = $2 AND title_type = $3;

-- name: UpsertCachedMetadata :one
INSERT INTO title_metadata_cache (
    provider, provider_id, title_type, payload, status, next_airing_at, fetched_at
) VALUES (
    $1, $2, $3, $4, $5, $6, NOW()
)
ON CONFLICT (provider, provider_id, title_type) DO UPDATE SET
    payload = EXCLUDED.payload,
    status = EXCLUDED.status,
    next_airing_at = EXCLUDED.next_airing_at,
    fetched_at = NOW(),
    updated_at = NOW()
RETURNING *;

-- name: GetStaleAiringMetadata :many
SELECT * FROM title_metadata_cache
WHERE status IN ('airing', 'upcoming')
  AND (
    (next_airing_at IS NOT NULL AND next_airing_at < NOW())
    OR (status = 'airing' AND next_airing_at IS NULL AND fetched_at < NOW() - INTERVAL '24 hours')
    OR (status = 'upcoming' AND next_airing_at IS NULL AND fetched_at < NOW() - INTERVAL '7 days')
  )
LIMIT $1;

-- name: DeleteCachedMetadata :exec
DELETE FROM title_metadata_cache
WHERE provider = $1 AND provider_id = $2 AND title_type = $3;
