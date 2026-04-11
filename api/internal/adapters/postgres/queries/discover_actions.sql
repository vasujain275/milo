-- name: CreateDiscoverAction :one
INSERT INTO discover_actions (
    user_id,
    unified_title_id,
    action_type,
    feed_id,
    section_id,
    expires_at
) VALUES (
    $1, $2, $3, $4, $5, $6
) RETURNING *;

-- name: ListRecentDiscoverActions :many
SELECT * FROM discover_actions
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListRecentDiscoverActionsByTitle :many
SELECT * FROM discover_actions
WHERE user_id = $1 AND unified_title_id = $2
ORDER BY created_at DESC
LIMIT $3 OFFSET $4;

-- name: ListActiveHiddenDiscoverActions :many
SELECT * FROM discover_actions
WHERE user_id = $1
  AND action_type = 'hide'
  AND (expires_at IS NULL OR expires_at > NOW())
ORDER BY created_at DESC;
