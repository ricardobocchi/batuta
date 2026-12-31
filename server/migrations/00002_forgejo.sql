-- +goose Up
ALTER TABLE projects
  ADD COLUMN forge ENUM('none','forgejo','github') NOT NULL DEFAULT 'none',
  ADD COLUMN repo VARCHAR(200) NOT NULL DEFAULT '',
  ADD COLUMN base_branch VARCHAR(120) NOT NULL DEFAULT '',
  ADD COLUMN import_issues BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE items
  ADD COLUMN issue_number BIGINT NULL,
  ADD COLUMN issue_url VARCHAR(500) NOT NULL DEFAULT '',
  ADD COLUMN branch VARCHAR(120) NOT NULL DEFAULT '',
  ADD COLUMN pr_number BIGINT NULL,
  ADD COLUMN pr_url VARCHAR(500) NOT NULL DEFAULT '',
  ADD COLUMN pr_state ENUM('none','open','closed','merged') NOT NULL DEFAULT 'none',
  ADD COLUMN pr_comments INT NOT NULL DEFAULT 0,
  ADD UNIQUE KEY items_issue (project_id, issue_number);

-- Avisos que não vêm de uma execução, como comentários no PR.
ALTER TABLE requests
  MODIFY run_id CHAR(36) NULL,
  MODIFY kind ENUM('question','permission','failure','finished','comment') NOT NULL;

-- +goose Down
DELETE FROM requests WHERE run_id IS NULL;
ALTER TABLE requests
  MODIFY run_id CHAR(36) NOT NULL,
  MODIFY kind ENUM('question','permission','failure','finished') NOT NULL;
ALTER TABLE items DROP KEY items_issue, DROP COLUMN issue_number, DROP COLUMN issue_url, DROP COLUMN branch,
  DROP COLUMN pr_number, DROP COLUMN pr_url, DROP COLUMN pr_state, DROP COLUMN pr_comments;
ALTER TABLE projects DROP COLUMN forge, DROP COLUMN repo, DROP COLUMN base_branch, DROP COLUMN import_issues;
