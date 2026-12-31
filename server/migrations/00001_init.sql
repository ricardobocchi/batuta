-- +goose Up
CREATE TABLE users (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  username VARCHAR(64) NOT NULL UNIQUE,
  password_hash VARCHAR(100) NOT NULL,
  role ENUM('root','admin') NOT NULL,
  disabled BOOLEAN NOT NULL DEFAULT FALSE,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
);

CREATE TABLE user_sessions (
  token_hash CHAR(64) NOT NULL PRIMARY KEY,
  user_id BIGINT NOT NULL,
  expires_at DATETIME(3) NOT NULL,
  FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE runners (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  name VARCHAR(80) NOT NULL UNIQUE,
  token_hash CHAR(64) NOT NULL UNIQUE,
  revoked BOOLEAN NOT NULL DEFAULT FALSE,
  last_seen_at DATETIME(3) NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
);

CREATE TABLE projects (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  name VARCHAR(120) NOT NULL UNIQUE,
  description TEXT NOT NULL,
  repo_path VARCHAR(500) NOT NULL,
  runner_id BIGINT NULL,
  archived BOOLEAN NOT NULL DEFAULT FALSE,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  FOREIGN KEY (runner_id) REFERENCES runners(id)
);

CREATE TABLE items (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  project_id BIGINT NOT NULL,
  type ENUM('task','bug','feature') NOT NULL,
  title VARCHAR(200) NOT NULL,
  description TEXT NOT NULL,
  status ENUM('backlog','todo','in_progress','review','done') NOT NULL DEFAULT 'backlog',
  priority ENUM('low','medium','high') NOT NULL DEFAULT 'medium',
  position DOUBLE NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  KEY items_board (project_id, status, position),
  FULLTEXT KEY items_search (title, description),
  FOREIGN KEY (project_id) REFERENCES projects(id)
);

CREATE TABLE decisions (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  item_id BIGINT NOT NULL,
  title VARCHAR(200) NOT NULL,
  body TEXT NOT NULL,
  actor VARCHAR(80) NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  FOREIGN KEY (item_id) REFERENCES items(id)
);

-- Histórico: só recebe INSERT.
CREATE TABLE events (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  project_id BIGINT NOT NULL,
  item_id BIGINT NULL,
  actor_type ENUM('user','agent','system') NOT NULL,
  actor VARCHAR(80) NOT NULL,
  kind VARCHAR(40) NOT NULL,
  data JSON NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY events_item (item_id, id),
  KEY events_project (project_id, id),
  FOREIGN KEY (project_id) REFERENCES projects(id),
  FOREIGN KEY (item_id) REFERENCES items(id)
);

CREATE TABLE runs (
  id CHAR(36) NOT NULL PRIMARY KEY,
  item_id BIGINT NOT NULL,
  project_id BIGINT NOT NULL,
  runner_id BIGINT NOT NULL,
  profile VARCHAR(40) NOT NULL,
  state ENUM('running','done','failed','stopped') NOT NULL DEFAULT 'running',
  sdk_session_id VARCHAR(64) NULL,
  cost_usd DOUBLE NULL,
  error TEXT NULL,
  started_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  ended_at DATETIME(3) NULL,
  KEY runs_item (item_id, started_at),
  KEY runs_active (state, runner_id),
  FOREIGN KEY (item_id) REFERENCES items(id),
  FOREIGN KEY (project_id) REFERENCES projects(id),
  FOREIGN KEY (runner_id) REFERENCES runners(id)
);

-- ext_id torna o reenvio pelo runner idempotente.
CREATE TABLE messages (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  ext_id CHAR(36) NOT NULL UNIQUE,
  item_id BIGINT NOT NULL,
  run_id CHAR(36) NULL,
  role ENUM('user','assistant','tool','system') NOT NULL,
  body MEDIUMTEXT NOT NULL,
  actor VARCHAR(80) NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY messages_item (item_id, id),
  FOREIGN KEY (item_id) REFERENCES items(id),
  FOREIGN KEY (run_id) REFERENCES runs(id)
);

-- Caixa de pendências.
CREATE TABLE requests (
  id CHAR(36) NOT NULL PRIMARY KEY,
  item_id BIGINT NOT NULL,
  run_id CHAR(36) NOT NULL,
  kind ENUM('question','permission','failure','finished') NOT NULL,
  payload JSON NOT NULL,
  state ENUM('open','answered','cancelled') NOT NULL DEFAULT 'open',
  response JSON NULL,
  answered_by VARCHAR(80) NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  answered_at DATETIME(3) NULL,
  KEY requests_open (state, created_at),
  KEY requests_item (item_id, state),
  FOREIGN KEY (item_id) REFERENCES items(id),
  FOREIGN KEY (run_id) REFERENCES runs(id)
);

-- +goose Down
DROP TABLE requests, messages, runs, events, decisions, items, projects, runners, user_sessions, users;
