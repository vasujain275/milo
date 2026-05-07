-- name: GetWatchlistEntry :one
SELECT * FROM watchlist
WHERE user_id = $1 AND unified_title_id = $2;

-- name: ListWatchlist :many
SELECT * FROM watchlist
WHERE user_id = $1
ORDER BY priority DESC, added_at ASC;

-- name: DeleteWatchlistEntry :exec
DELETE FROM watchlist
WHERE user_id = $1 AND unified_title_id = $2;

-- name: UpsertWatchlistEntry :one
INSERT INTO watchlist (
    user_id,
    unified_title_id,
    priority,
    notes,
    source,
    source_message_id,
    added_at
) VALUES (
    $1, $2, $3, $4, $5, $6, NOW()
)
ON CONFLICT (user_id, unified_title_id) DO UPDATE SET
    priority = watchlist.priority,
    notes = COALESCE(watchlist.notes, EXCLUDED.notes),
    source = EXCLUDED.source,
    updated_at = NOW()
RETURNING *;
