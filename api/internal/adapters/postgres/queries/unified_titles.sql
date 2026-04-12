-- name: CreateUnifiedTitle :one
INSERT INTO unified_titles (
    canonical_name, title_type, year, poster_url, synopsis, genres, themes
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
) RETURNING *;

-- name: GetUnifiedTitleByID :one
SELECT * FROM unified_titles WHERE id = $1;

-- name: SearchUnifiedTitles :many
SELECT * FROM unified_titles
WHERE canonical_name ILIKE '%' || $1 || '%'
ORDER BY created_at DESC
LIMIT $2;

-- name: SearchUnifiedTitlesByType :many
SELECT * FROM unified_titles
WHERE canonical_name ILIKE '%' || $1 || '%'
  AND title_type = $2
ORDER BY created_at DESC
LIMIT $3;

-- name: UpdateUnifiedTitle :one
UPDATE unified_titles SET
    canonical_name = COALESCE($2, canonical_name),
    title_type = COALESCE($3, title_type),
    year = COALESCE($4, year),
    poster_url = COALESCE($5, poster_url),
    synopsis = COALESCE($6, synopsis),
    genres = COALESCE($7, genres),
    themes = COALESCE($8, themes),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteUnifiedTitle :exec
DELETE FROM unified_titles
WHERE id = $1;

-- name: ListRecentTitles :many
SELECT * FROM unified_titles
ORDER BY created_at DESC
LIMIT $1
OFFSET $2;

-- name: ListRelatedTitles :many
SELECT * FROM unified_titles
WHERE id <> $1
  AND title_type = $2
  AND (
    genres && $3::text[]
    OR themes && $4::text[]
  )
ORDER BY created_at DESC
LIMIT $5;
