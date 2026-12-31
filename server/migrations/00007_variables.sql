-- +goose Up
CREATE TABLE variables (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  project_id BIGINT NOT NULL DEFAULT 0, -- 0: todos os projetos. Sem chave estrangeira, porque NULL não valeria no UNIQUE.
  name VARCHAR(100) NOT NULL,
  value MEDIUMBLOB NOT NULL, -- cifrado
  secret BOOLEAN NOT NULL,
  description VARCHAR(300) NOT NULL DEFAULT '',
  updated_by VARCHAR(80) NOT NULL,
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY variables_scope (project_id, name)
);

-- +goose Down
DROP TABLE variables;
