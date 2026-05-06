-- name: GetPrimaryConversationByUser :one
SELECT *
FROM conversations
WHERE user_id = $1 AND deleted_at IS NULL
ORDER BY created_at ASC, id ASC
LIMIT 1;

-- name: CreateConversation :one
INSERT INTO conversations (
    id,
    user_id
) VALUES (
    $1, $2
) RETURNING *;

-- name: CreateMessage :one
WITH inserted AS (
    INSERT INTO messages (
        conversation_id,
        role,
        content
    ) VALUES (
        $1, $2, $3
    ) RETURNING *
), touched AS (
    UPDATE conversations
    SET updated_at = NOW()
    WHERE id = $1
)
SELECT *
FROM inserted;

-- name: ListMessages :many
SELECT m.*
FROM messages m
JOIN conversations c ON c.id = m.conversation_id
WHERE c.user_id = $1
  AND c.deleted_at IS NULL
  AND m.conversation_id = $2
  AND m.deleted_at IS NULL
ORDER BY m.created_at ASC, m.id ASC
LIMIT $3 OFFSET $4;
