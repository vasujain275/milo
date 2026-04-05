-- name: UpsertTasteQuizResponse :exec
INSERT INTO taste_quiz_responses (user_id, question_id, answer_value)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, question_id) DO UPDATE SET
    answer_value = EXCLUDED.answer_value,
    created_at = NOW();

-- name: GetTasteQuizResponses :many
SELECT * FROM taste_quiz_responses
WHERE user_id = $1
ORDER BY created_at ASC;

-- name: GetTasteQuizResponse :one
SELECT * FROM taste_quiz_responses
WHERE user_id = $1 AND question_id = $2;

-- name: DeleteTasteQuizResponses :exec
DELETE FROM taste_quiz_responses WHERE user_id = $1;
