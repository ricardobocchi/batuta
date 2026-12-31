-- +goose Up
-- Conversa de cada usuário com o assistente que administra o painel.
CREATE TABLE assistant_turns (
  id CHAR(36) NOT NULL PRIMARY KEY,
  user_id BIGINT NOT NULL,
  runner_id BIGINT NOT NULL,
  profile VARCHAR(40) NOT NULL,
  state ENUM('running','done','failed','stopped') NOT NULL DEFAULT 'running',
  sdk_session_id VARCHAR(64) NULL,
  error TEXT NULL,
  cost_usd DOUBLE NULL,
  archived BOOLEAN NOT NULL DEFAULT FALSE, -- conversa anterior
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY assistant_turns_user (user_id, archived, created_at),
  KEY assistant_turns_active (state, runner_id),
  FOREIGN KEY (user_id) REFERENCES users(id),
  FOREIGN KEY (runner_id) REFERENCES runners(id)
);

CREATE TABLE assistant_messages (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  ext_id CHAR(36) NOT NULL UNIQUE,
  turn_id CHAR(36) NOT NULL,
  role ENUM('user','assistant','tool') NOT NULL,
  body MEDIUMTEXT NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  FOREIGN KEY (turn_id) REFERENCES assistant_turns(id)
);

-- O que o assistente propôs e só acontece se o usuário confirmar.
CREATE TABLE assistant_actions (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  turn_id CHAR(36) NOT NULL,
  kind ENUM('create_repository','clone_repository','save_project','start_flow') NOT NULL,
  args JSON NOT NULL,
  state ENUM('open','running','done','failed','denied','cancelled') NOT NULL DEFAULT 'open',
  result TEXT NOT NULL,
  reported BOOLEAN NOT NULL DEFAULT FALSE, -- o assistente já soube do resultado
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY assistant_actions_state (state),
  FOREIGN KEY (turn_id) REFERENCES assistant_turns(id)
);

-- +goose Down
DROP TABLE assistant_actions, assistant_messages, assistant_turns;
