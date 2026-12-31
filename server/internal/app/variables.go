package app

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"batuta/internal/db"
)

// LoadKey lê a chave que cifra as variáveis. Na primeira vez, cria o arquivo só para o dono.
func LoadKey(path string) ([]byte, error) {
	key, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		key = make([]byte, 32)
		rand.Read(key)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(key); err != nil {
			f.Close()
			return nil, err
		}
		return key, f.Close()
	}
	if err == nil && len(key) != 32 {
		err = fmt.Errorf("chave inválida em %s", path)
	}
	return key, err
}

func newVault(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (a *App) unseal(v db.Variable) (string, error) {
	b, err := a.vault.Open(nil, nil, v.Value, nil)
	if err != nil {
		return "", conflict(fmt.Sprintf("não foi possível decifrar a variável %s: a chave do servidor mudou. Restaure o arquivo da chave ou grave o valor de novo em Variáveis", v.Name))
	}
	return string(b), nil
}

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,99}$`)

// reservedName cobre o que trocaria a credencial da IA ou mudaria os programas que o runner executa fora do container.
var reservedName = regexp.MustCompile(`^(PATH|HOME|SHELL|USER|ENV|BASH_ENV|NODE_OPTIONS|IFS|TMPDIR|CLAUDECODE|AWS_BEARER_TOKEN_BEDROCK|(BATUTA|ANTHROPIC|CLAUDE|DOCKER|GIT|LD)_.*)$`)

const (
	maxVariable = 32 << 10
	minSecret   = 6 // menor que isso, esconder o valor estragaria textos comuns
)

type variableInput struct {
	ProjectID   int64   `json:"projectId"`
	Name        string  `json:"name"`
	Value       *string `json:"value"` // ausente na alteração: mantém o atual
	Secret      bool    `json:"secret"`
	Description string  `json:"description"`
}

func (a *App) listVariables(c fiber.Ctx) error {
	vs, err := a.q.ListVariables(c.Context())
	if err != nil {
		return err
	}
	type out struct {
		ID          int64     `json:"id"`
		ProjectID   int64     `json:"projectId"`
		Name        string    `json:"name"`
		Value       *string   `json:"value"` // nulo nos segredos: eles nunca voltam para a tela
		Secret      bool      `json:"secret"`
		Description string    `json:"description"`
		UpdatedBy   string    `json:"updatedBy"`
		UpdatedAt   time.Time `json:"updatedAt"`
	}
	res := make([]out, len(vs))
	for i, v := range vs {
		res[i] = out{ID: v.ID, ProjectID: v.ProjectID, Name: v.Name, Secret: v.Secret, Description: v.Description, UpdatedBy: v.UpdatedBy, UpdatedAt: v.UpdatedAt}
		if !v.Secret {
			if value, err := a.unseal(v); err == nil { // sem a chave, a lista ainda abre para gravar de novo
				res[i].Value = &value
			}
		}
	}
	return c.JSON(res)
}

func (a *App) saveVariable(c fiber.Ctx) error {
	in, err := body[variableInput](c)
	if err != nil {
		return err
	}
	ctx, id := c.Context(), fiber.Params[int64](c, "id")
	in.Name, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	switch {
	case !variableName.MatchString(in.Name):
		return bad("o nome aceita letras sem acento, números e _, e não começa com número")
	case reservedName.MatchString(strings.ToUpper(in.Name)):
		return bad("este nome é reservado pelo sistema")
	}
	if in.ProjectID != 0 {
		if _, err := a.q.GetProject(ctx, in.ProjectID); err != nil {
			return bad("projeto inexistente")
		}
	}
	var old db.Variable
	if id != 0 {
		if old, err = a.q.GetVariable(ctx, id); err != nil {
			return err
		}
	}
	value := old.Value
	if in.Value == nil {
		if id == 0 {
			return bad("informe o valor")
		}
		if in.Secret != old.Secret { // deixar de ser segredo mostraria o valor a quem não o conhece
			return bad("para mudar se é segredo, informe o valor de novo")
		}
	} else {
		v := *in.Value
		switch {
		case v == "":
			return bad("informe o valor")
		case len(v) > maxVariable:
			return bad("o valor passa de 32 KB")
		case strings.ContainsRune(v, 0):
			return bad("o valor tem um caractere inválido")
		case in.Secret && len(v) < minSecret:
			return bad(fmt.Sprintf("um segredo precisa de pelo menos %d caracteres", minSecret))
		}
		value = a.vault.Seal(nil, nil, []byte(v), nil)
	}
	who := user(c).Username
	if id == 0 {
		id, err = a.q.CreateVariable(ctx, db.CreateVariableParams{ProjectID: in.ProjectID, Name: in.Name, Value: value, Secret: in.Secret, Description: in.Description, UpdatedBy: who})
	} else {
		err = a.q.UpdateVariable(ctx, db.UpdateVariableParams{ID: id, ProjectID: in.ProjectID, Name: in.Name, Value: value, Secret: in.Secret, Description: in.Description, UpdatedBy: who})
	}
	if err != nil {
		return err
	}
	a.bus.publish(change{Topic: "variables"})
	return c.JSON(fiber.Map{"id": id})
}

func (a *App) deleteVariable(c fiber.Ctx) error {
	if err := a.q.DeleteVariable(c.Context(), fiber.Params[int64](c, "id")); err != nil {
		return err
	}
	a.bus.publish(change{Topic: "variables"})
	return c.SendStatus(fiber.StatusNoContent)
}

type runVariable struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Secret      bool   `json:"secret"`
	Description string `json:"description"`
}

// variablesFor junta as variáveis gerais com as do projeto, que têm prioridade.
func (a *App) variablesFor(ctx context.Context, q *db.Queries, project int64) ([]runVariable, error) {
	vs, err := q.ListProjectVariables(ctx, project)
	if err != nil {
		return nil, err
	}
	out, at := []runVariable{}, map[string]int{}
	for _, v := range vs {
		value, err := a.unseal(v)
		if err != nil {
			return nil, err
		}
		r := runVariable{v.Name, value, v.Secret, v.Description}
		if i, ok := at[v.Name]; ok {
			out[i] = r
			continue
		}
		at[v.Name] = len(out)
		out = append(out, r)
	}
	return out, nil
}
