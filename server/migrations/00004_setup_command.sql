-- +goose Up
ALTER TABLE projects ADD COLUMN setup_command VARCHAR(500) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE projects DROP COLUMN setup_command;
