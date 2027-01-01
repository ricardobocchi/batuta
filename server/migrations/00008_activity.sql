-- +goose Up
-- thinking: resumo do raciocínio. output: resultado de uma ferramenta, ligado à chamada pelo id no corpo.
ALTER TABLE messages MODIFY role ENUM('user','assistant','tool','system','thinking','output') NOT NULL;

-- +goose Down
DELETE FROM messages WHERE role IN ('thinking','output');
ALTER TABLE messages MODIFY role ENUM('user','assistant','tool','system') NOT NULL;
