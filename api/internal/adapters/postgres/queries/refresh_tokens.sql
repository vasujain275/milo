-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (session_id, family_id, generation, token_hash, expires_at, revoked)
VALUES ($1, $2, $3, $4, $5, false)
RETURNING *;

-- name: GetRefreshTokenByHash :one
SELECT * FROM refresh_tokens WHERE token_hash = $1;

-- name: GetActiveRefreshTokensBySession :many
SELECT * FROM refresh_tokens 
WHERE session_id = $1 AND revoked = false AND expires_at > NOW();

-- name: GetLatestTokenInFamily :one
SELECT * FROM refresh_tokens 
WHERE family_id = $1 
ORDER BY generation DESC 
LIMIT 1;

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens SET revoked = true WHERE id = $1;

-- name: RevokeTokenFamily :exec
UPDATE refresh_tokens SET revoked = true WHERE family_id = $1;

-- name: RevokeSessionTokens :exec
UPDATE refresh_tokens SET revoked = true WHERE session_id = $1;

-- name: CleanupExpiredTokens :exec
DELETE FROM refresh_tokens WHERE expires_at < NOW() - INTERVAL '7 days';

-- name: GetAllActiveRefreshTokens :many
-- Used for token refresh - finds matching token by bcrypt hash verification
-- Returns all non-revoked, non-expired tokens (limited for safety)
SELECT * FROM refresh_tokens 
WHERE revoked = false AND expires_at > NOW()
ORDER BY created_at DESC
LIMIT 10000;
