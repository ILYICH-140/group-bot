-- +goose Up
ALTER TABLE students ADD COLUMN username TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE students DROP COLUMN username;