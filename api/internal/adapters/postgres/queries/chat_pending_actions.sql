-- name: CreateChatPendingAction :one
INSERT INTO chat_pending_actions (
    user_id,
    conversation_id,
    kind,
    title_id,
    payload,
    status
) VALUES (
    $1, $2, $3, $4, $5, $6
) RETURNING *;

-- name: GetChatPendingActionByIDAndUser :one
SELECT *
FROM chat_pending_actions
WHERE id = $1 AND user_id = $2
LIMIT 1;

-- name: UpdateChatPendingActionStatus :one
UPDATE chat_pending_actions
SET status = $3,
    resolved_at = CASE
        WHEN $3 = 'pending' THEN NULL
        ELSE COALESCE(resolved_at, NOW())
    END,
    updated_at = NOW()
WHERE id = $1
  AND user_id = $2
  AND status = 'pending'
RETURNING *;
