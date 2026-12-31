-- +goose Up
ALTER TABLE projects ADD COLUMN test_command VARCHAR(500) NOT NULL DEFAULT '';

CREATE TABLE flows (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  item_id BIGINT NOT NULL,
  -- running: há etapa a executar; waiting: plano à espera do usuário; paused: precisa do usuário para seguir.
  state ENUM('running','waiting','paused','ready','cancelled') NOT NULL DEFAULT 'running',
  stage ENUM('plan','develop','test','review') NOT NULL,
  stages JSON NOT NULL, -- etapa -> perfil de IA; etapa ausente é pulada
  round INT NOT NULL DEFAULT 1,
  accept_edits BOOLEAN NOT NULL DEFAULT FALSE,
  guidance TEXT NOT NULL,
  plan MEDIUMTEXT NOT NULL,
  feedback MEDIUMTEXT NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY flows_item (item_id, id),
  KEY flows_state (state),
  FOREIGN KEY (item_id) REFERENCES items(id)
);

ALTER TABLE runs
  ADD COLUMN flow_id BIGINT NULL,
  ADD COLUMN role ENUM('chat','plan','develop','test','review') NOT NULL DEFAULT 'chat',
  ADD COLUMN verdict ENUM('none','approved','changes') NOT NULL DEFAULT 'none',
  ADD COLUMN report MEDIUMTEXT NULL,
  ADD CONSTRAINT runs_flow FOREIGN KEY (flow_id) REFERENCES flows(id);

ALTER TABLE requests
  MODIFY kind ENUM('question','permission','failure','finished','comment','plan') NOT NULL;

-- +goose Down
DELETE FROM requests WHERE kind = 'plan';
ALTER TABLE requests MODIFY kind ENUM('question','permission','failure','finished','comment') NOT NULL;
ALTER TABLE runs DROP FOREIGN KEY runs_flow, DROP COLUMN flow_id, DROP COLUMN role, DROP COLUMN verdict, DROP COLUMN report;
DROP TABLE flows;
ALTER TABLE projects DROP COLUMN test_command;
