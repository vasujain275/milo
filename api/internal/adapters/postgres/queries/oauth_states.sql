-- name: CreateOAuthState :one
INSERT INTO oauth_states (user_id, provider, state, code_verifier, redirect_uri, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetOAuthStateByState :one
SELECT * FROM oauth_states WHERE state = $1;

-- name: DeleteOAuthState :exec
DELETE FROM oauth_states WHERE id = $1;

-- name: GetAndDeleteOAuthState :one
DELETE FROM oauth_states 
WHERE user_id = $1 AND provider = $2 AND state = $3
RETURNING *;

-- name: CleanupExpiredOAuthStates :exec
DELETE FROM oauth_states WHERE expires_at < NOW();
