-- name: CreateSession :one
INSERT INTO sessions (user_id, device_name, device_type, ip_address, user_agent, last_used_at)
VALUES ($1, $2, $3, $4, $5, NOW())
RETURNING *;

-- name: GetSession :one
SELECT * FROM sessions WHERE id = $1;

-- name: GetActiveSession :one
SELECT * FROM sessions WHERE id = $1 AND revoked_at IS NULL;

-- name: UpdateSessionLastUsed :exec
UPDATE sessions SET last_used_at = NOW(), ip_address = $2 WHERE id = $1;

-- name: RevokeSession :exec
UPDATE sessions SET revoked_at = NOW() WHERE id = $1;

-- name: RevokeAllUserSessions :exec
UPDATE sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL;

-- name: GetActiveSessions :many
SELECT * FROM sessions 
WHERE user_id = $1 AND revoked_at IS NULL 
ORDER BY last_used_at DESC
LIMIT 10;

-- name: CountActiveSessions :one
SELECT COUNT(*) FROM sessions 
WHERE user_id = $1 AND revoked_at IS NULL;

-- name: GetOldestActiveSession :one
SELECT * FROM sessions 
WHERE user_id = $1 AND revoked_at IS NULL 
ORDER BY created_at ASC 
LIMIT 1;
