-- name: GetFreshProviderAPICache :one
SELECT * FROM provider_api_cache
WHERE provider = $1
  AND operation = $2
  AND request_hash = $3
  AND expires_at > NOW()
LIMIT 1;

-- name: GetStaleProviderAPICache :one
SELECT * FROM provider_api_cache
WHERE provider = $1
  AND operation = $2
  AND request_hash = $3
  AND stale_until > NOW()
LIMIT 1;

-- name: UpsertProviderAPICache :one
INSERT INTO provider_api_cache (
    provider,
    operation,
    request_hash,
    request,
    response,
    status_code,
    expires_at,
    stale_until,
    fetched_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, NOW()
)
ON CONFLICT (provider, operation, request_hash) DO UPDATE SET
    request = EXCLUDED.request,
    response = EXCLUDED.response,
    status_code = EXCLUDED.status_code,
    expires_at = EXCLUDED.expires_at,
    stale_until = EXCLUDED.stale_until,
    fetched_at = NOW(),
    updated_at = NOW()
RETURNING *;

-- name: DeleteExpiredProviderAPICache :exec
DELETE FROM provider_api_cache
WHERE expires_at < NOW()
  AND (stale_until IS NULL OR stale_until < NOW());
