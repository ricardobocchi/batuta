-- +goose Up
ALTER TABLE projects
  ADD COLUMN sandbox BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN sandbox_image VARCHAR(255) NOT NULL DEFAULT '',
  ADD COLUMN sandbox_auto_approve BOOLEAN NOT NULL DEFAULT FALSE;
-- Os perfis do LiteLLM levam o nome do modelo.
ALTER TABLE runs MODIFY profile VARCHAR(80) NOT NULL;
ALTER TABLE assistant_turns MODIFY profile VARCHAR(80) NOT NULL;

-- +goose Down
ALTER TABLE projects DROP COLUMN sandbox, DROP COLUMN sandbox_image, DROP COLUMN sandbox_auto_approve;
