-- name: CreateTitleProviderID :one
INSERT INTO title_provider_ids (
    unified_title_id, provider, provider_id, provider_url, 
    provider_title, confidence, source
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
) RETURNING *;

-- name: GetTitleProviderIDs :many
SELECT * FROM title_provider_ids 
WHERE unified_title_id = $1;

-- name: GetUnifiedTitleByProviderID :one
SELECT ut.* FROM unified_titles ut
INNER JOIN title_provider_ids tpi ON tpi.unified_title_id = ut.id
WHERE tpi.provider = $1 AND tpi.provider_id = $2;

-- name: DeleteTitleProviderID :exec
DELETE FROM title_provider_ids 
WHERE unified_title_id = $1 AND provider = $2;

-- name: UpsertTitleProviderID :one
INSERT INTO title_provider_ids (
    unified_title_id, provider, provider_id, provider_url,
    provider_title, confidence, source
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (provider, provider_id) DO UPDATE SET
    unified_title_id = EXCLUDED.unified_title_id,
    provider_url = EXCLUDED.provider_url,
    provider_title = EXCLUDED.provider_title,
    confidence = EXCLUDED.confidence,
    source = EXCLUDED.source
RETURNING *;
