-- 00003_onboarding.sql
-- +goose Up
-- +goose StatementBegin

-- Add onboarding-related columns to users table
ALTER TABLE users ADD COLUMN nickname TEXT;
ALTER TABLE users ADD COLUMN onboarding_completed_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN content_intent TEXT;
ALTER TABLE users ADD CONSTRAINT chk_users_content_intent CHECK (
    content_intent IS NULL OR content_intent IN ('western_only', 'anime_only', 'mixed')
);

-- Create taste quiz responses table
CREATE TABLE taste_quiz_responses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    question_id TEXT NOT NULL,
    answer_value TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_taste_quiz_user_question UNIQUE (user_id, question_id)
);

CREATE INDEX idx_taste_quiz_responses_user_id ON taste_quiz_responses (user_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS taste_quiz_responses;
ALTER TABLE users DROP COLUMN IF EXISTS onboarding_completed_at;
ALTER TABLE users DROP COLUMN IF EXISTS nickname;
ALTER TABLE users DROP CONSTRAINT IF EXISTS chk_users_content_intent;
ALTER TABLE users DROP COLUMN IF EXISTS content_intent;

-- +goose StatementEnd
