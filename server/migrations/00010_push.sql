-- +goose Up
-- Por onde avisar cada sessão: push_address é o aplicativo no servidor de notificações; web_push, a inscrição do
-- navegador em JSON. Somem com a sessão.
ALTER TABLE user_sessions ADD COLUMN push_address CHAR(64) NULL, ADD COLUMN web_push TEXT NULL;
ALTER TABLE requests ADD COLUMN pushed BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE assistant_actions ADD COLUMN pushed BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE assistant_actions DROP COLUMN pushed;
ALTER TABLE requests DROP COLUMN pushed;
ALTER TABLE user_sessions DROP COLUMN push_address, DROP COLUMN web_push;
