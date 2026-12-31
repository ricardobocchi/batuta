package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVariablesReachTheAgentAndSecretsStayHidden(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	e.do("POST", "/api/projects", map[string]any{"name": "Outro"}, 200)
	save := func(name, value string, secret bool, project int) int {
		t.Helper()
		out := e.do("POST", "/api/variables", map[string]any{"name": name, "value": value, "secret": secret, "projectId": project, "description": "d"}, 200)
		return int(out["id"].(float64))
	}
	save("API_URL", "https://geral", false, 0)
	save("API_URL", "https://loja", false, 1)
	token := save("API_TOKEN", "segredo-da-api", true, 0)
	save("SO_DO_OUTRO", "x", false, 2)

	if raw := e.raw("GET", "/api/variables", nil, 200); strings.Contains(string(raw), "segredo-da-api") {
		t.Fatal("o segredo voltou para a tela")
	}
	var stored []byte
	must(t, e.app.sql.QueryRow("SELECT value FROM variables WHERE id = ?", token).Scan(&stored))
	if bytes.Contains(stored, []byte("segredo")) {
		t.Fatal("o segredo está legível no banco")
	}

	// Sem valor, mantém o atual; mas não pode deixar de ser segredo, porque isso o mostraria.
	path := fmt.Sprintf("/api/variables/%d", token)
	e.do("PUT", path, map[string]any{"name": "API_TOKEN", "secret": true, "description": "só leitura"}, 200)
	e.do("PUT", path, map[string]any{"name": "API_TOKEN", "secret": false}, 400)

	r.connect(nil, nil)
	e.do("POST", fmt.Sprintf("/api/items/%d/messages", e.item(1, "A")), chat("oi"), 202)
	got := map[string]string{}
	for _, v := range r.expect("run")["vars"].([]any) {
		m := v.(map[string]any)
		got[m["name"].(string)] = m["value"].(string)
	}
	if len(got) != 2 || got["API_URL"] != "https://loja" || got["API_TOKEN"] != "segredo-da-api" {
		t.Fatalf("variáveis erradas: %v", got)
	}

	e.do("DELETE", path, nil, 204)
	if n := len(e.list("/api/variables")); n != 3 {
		t.Fatalf("sobraram %d", n)
	}
}

func TestVariableValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, name := range []string{"", "1A", "A-B", "PATH", "anthropic_api_key", "DOCKER_HOST", "LD_PRELOAD", "GIT_SSH_COMMAND", "NODE_OPTIONS", "BATUTA_X"} {
		e.do("POST", "/api/variables", map[string]any{"name": name, "value": "valor-longo"}, 400)
	}
	e.do("POST", "/api/variables", map[string]any{"name": "A", "value": "123", "secret": true}, 400)
	e.do("POST", "/api/variables", map[string]any{"name": "A", "value": "v", "projectId": 99}, 400)
	e.do("POST", "/api/variables", map[string]any{"name": "A", "value": "v"}, 200)
	e.do("POST", "/api/variables", map[string]any{"name": "A", "value": "v"}, 409)
	e.cookie = ""
	e.do("GET", "/api/variables", nil, 401)
}

func TestLostKeyStopsTheAgentWithAClearError(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	e.do("POST", "/api/variables", map[string]any{"name": "A", "value": "v"}, 200)
	other, err := newVault(bytes.Repeat([]byte{1}, 32))
	must(t, err)
	e.app.vault = other
	r.connect(nil, nil)
	out := e.do("POST", fmt.Sprintf("/api/items/%d/messages", e.item(1, "A")), chat("oi"), 409)
	if !strings.Contains(out["error"].(string), "chave do servidor mudou") {
		t.Fatal(out)
	}
	if v := e.list("/api/variables")[0]; v["value"] != nil {
		t.Fatal(v)
	}
}

func TestKeyIsCreatedOnceAndPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "secret.key")
	first, err := LoadKey(path)
	must(t, err)
	again, err := LoadKey(path)
	must(t, err)
	info, err := os.Stat(path)
	must(t, err)
	if !bytes.Equal(first, again) || info.Mode().Perm() != 0o600 {
		t.Fatal("a chave mudou ou está aberta a outros usuários")
	}
	must(t, os.WriteFile(path, []byte("curta"), 0o600))
	if _, err := LoadKey(path); err == nil {
		t.Fatal("aceitou uma chave inválida")
	}
}
