-- 00005_drop_user_preferences.sql
-- Safe forward cleanup for legacy taste memory.
-- +goose Up
-- +goose StatementBegin
DROP TABLE IF EXISTS user_preferences;
-- +goose StatementEnd
