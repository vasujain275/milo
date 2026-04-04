-- name: CreateWatchEntry :one
INSERT INTO watch_history (
    user_id, unified_title_id, source, provider_entry_id,
    status, progress, total_episodes, rating,
    started_at, completed_at, last_watched_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
) RETURNING *;

-- name: GetWatchEntry :one
SELECT * FROM watch_history 
WHERE user_id = $1 AND unified_title_id = $2;

-- name: GetWatchEntryByID :one
SELECT * FROM watch_history WHERE id = $1;

-- name: ListWatchHistory :many
SELECT * FROM watch_history 
WHERE user_id = $1
ORDER BY last_watched_at DESC NULLS LAST, created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListWatchHistoryByStatus :many
SELECT * FROM watch_history 
WHERE user_id = $1 AND status = $2
ORDER BY last_watched_at DESC NULLS LAST, created_at DESC
LIMIT $3 OFFSET $4;

-- name: UpdateWatchProgress :one
UPDATE watch_history 
SET 
    progress = $3,
    status = $4,
    last_watched_at = $5,
    updated_at = NOW()
WHERE user_id = $1 AND unified_title_id = $2
RETURNING *;

-- name: UpdateWatchRating :one
UPDATE watch_history 
SET 
    rating = $3,
    updated_at = NOW()
WHERE user_id = $1 AND unified_title_id = $2
RETURNING *;

-- name: DeleteWatchEntry :exec
DELETE FROM watch_history 
WHERE user_id = $1 AND unified_title_id = $2;

-- name: UpsertWatchEntry :one
INSERT INTO watch_history (
    user_id, unified_title_id, source, provider_entry_id,
    status, progress, total_episodes, rating,
    started_at, completed_at, last_watched_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
ON CONFLICT (user_id, unified_title_id) DO UPDATE SET
    status = COALESCE(EXCLUDED.status, watch_history.status),
    progress = GREATEST(watch_history.progress, EXCLUDED.progress),
    total_episodes = COALESCE(EXCLUDED.total_episodes, watch_history.total_episodes),
    rating = COALESCE(EXCLUDED.rating, watch_history.rating),
    started_at = COALESCE(watch_history.started_at, EXCLUDED.started_at),
    completed_at = COALESCE(EXCLUDED.completed_at, watch_history.completed_at),
    last_watched_at = COALESCE(EXCLUDED.last_watched_at, watch_history.last_watched_at),
    provider_entry_id = COALESCE(watch_history.provider_entry_id, EXCLUDED.provider_entry_id),
    updated_at = NOW()
RETURNING *;

-- name: CountWatchHistory :one
SELECT COUNT(*) FROM watch_history WHERE user_id = $1;

-- name: CountWatchHistoryByStatus :one
SELECT COUNT(*) FROM watch_history WHERE user_id = $1 AND status = $2;
