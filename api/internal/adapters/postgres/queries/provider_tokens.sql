-- name: UpsertProviderToken :one
INSERT INTO provider_tokens (
    user_id, provider, provider_user_id, provider_username,
    access_token_encrypted, refresh_token_encrypted, token_nonce,
    expires_at, scopes
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (user_id, provider) DO UPDATE SET
    provider_user_id = EXCLUDED.provider_user_id,
    provider_username = EXCLUDED.provider_username,
    access_token_encrypted = EXCLUDED.access_token_encrypted,
    refresh_token_encrypted = EXCLUDED.refresh_token_encrypted,
    token_nonce = EXCLUDED.token_nonce,
    expires_at = EXCLUDED.expires_at,
    scopes = EXCLUDED.scopes,
    updated_at = NOW()
RETURNING *;

-- name: GetProviderToken :one
SELECT * FROM provider_tokens 
WHERE user_id = $1 AND provider = $2;

-- name: GetUserProviders :many
SELECT * FROM provider_tokens WHERE user_id = $1;

-- name: DeleteProviderToken :exec
DELETE FROM provider_tokens 
WHERE user_id = $1 AND provider = $2;

-- name: UpdateProviderTokens :exec
UPDATE provider_tokens SET
    access_token_encrypted = $3,
    refresh_token_encrypted = $4,
    token_nonce = $5,
    expires_at = $6,
    updated_at = NOW()
WHERE user_id = $1 AND provider = $2;
