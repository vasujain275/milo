-- name: UpsertPreference :exec
INSERT INTO user_preferences (user_id, preference_type, value, confidence, source)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id, preference_type, value) DO UPDATE SET
    confidence = GREATEST(user_preferences.confidence, EXCLUDED.confidence),
    last_reinforced_at = NOW(),
    observation_count = user_preferences.observation_count + 1,
    updated_at = NOW();

-- name: GetPreferencesForUser :many
SELECT * FROM user_preferences 
WHERE user_id = $1 AND preference_type != 'dislike'
ORDER BY confidence DESC, observation_count DESC;

-- name: GetPreferencesByType :many
SELECT * FROM user_preferences 
WHERE user_id = $1 AND preference_type = $2
ORDER BY confidence DESC;
