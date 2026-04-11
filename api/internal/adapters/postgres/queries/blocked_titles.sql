-- name: GetBlockedTitle :one
SELECT * FROM blocked_titles
WHERE user_id = $1 AND unified_title_id = $2;

-- name: ListBlockedTitles :many
SELECT * FROM blocked_titles
WHERE user_id = $1
ORDER BY created_at DESC;

-- name: UpsertBlockedTitle :one
INSERT INTO blocked_titles (
    user_id,
    unified_title_id,
    reason
) VALUES (
    $1, $2, $3
)
ON CONFLICT (user_id, unified_title_id) DO UPDATE SET
    reason = COALESCE(EXCLUDED.reason, blocked_titles.reason)
RETURNING *;
