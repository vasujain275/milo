-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1 AND deleted_at IS NULL;

-- name: GetUserByGoogleID :one
SELECT * FROM users 
WHERE google_id = $1 AND deleted_at IS NULL;

-- name: GetUserByEmail :one
SELECT * FROM users 
WHERE email = $1 AND deleted_at IS NULL;

-- name: CreateUser :one
INSERT INTO users (
    google_id, email, name, picture_url
) VALUES (
    $1, $2, $3, $4
) RETURNING *;

-- name: UpdateUser :one
UPDATE users SET
    name = COALESCE($2, name),
    picture_url = COALESCE($3, picture_url),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: UpsertUserFromGoogle :one
INSERT INTO users (google_id, email, name, picture_url)
VALUES ($1, $2, $3, $4)
ON CONFLICT (google_id) DO UPDATE SET
    email = EXCLUDED.email,
    name = EXCLUDED.name,
    picture_url = EXCLUDED.picture_url,
    updated_at = NOW()
RETURNING *;

-- name: UpdateUserNickname :exec
UPDATE users SET
    nickname = $2,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: CompleteOnboarding :exec
UPDATE users SET
    onboarding_completed_at = $2,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetOnboardingStatus :one
SELECT id, nickname, onboarding_completed_at
FROM users 
WHERE id = $1 AND deleted_at IS NULL;

-- name: UpdateUserAnimeEnabled :one
UPDATE users SET 
    anime_enabled = $2,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: UpdateUserProviderConnectionsShown :one
UPDATE users SET 
    provider_connections_shown = $2,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: GetUserAnimeEnabled :one
SELECT anime_enabled FROM users
WHERE id = $1 AND deleted_at IS NULL;
