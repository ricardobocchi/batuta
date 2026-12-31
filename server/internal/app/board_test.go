package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
)

func TestSearchAndFilters(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, p1, _ := e.seed()
	p2 := int64(e.do("POST", "/api/projects", map[string]any{"name": "Blog"}, 200)["id"].(float64))
	e.item(p2, "Autenticação com 100% de cobertura")
	e.item(p2, "UI do editor")

	for _, tc := range []struct {
		query string
		want  int
	}{
		{"", 3},
		{fmt.Sprintf("project=%d", p1), 1},
		{"q=autentica", 1},                  // prefixo
		{"q=autenticacao", 1},               // sem acento
		{"q=UI", 1},                         // curto demais para o índice
		{"q=" + url.QueryEscape("%"), 1},    // curinga é literal
		{"q=" + url.QueryEscape(`+-"(`), 0}, // operadores não quebram a consulta
		{"q=login&type=bug", 0},
	} {
		if got := len(e.list("/api/items?" + tc.query)); got != tc.want {
			t.Errorf("%q: %d itens, esperado %d", tc.query, got, tc.want)
		}
	}
}

func TestHistoryRecordsChangesButNotReordering(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, _, item := e.seed()
	path := fmt.Sprintf("/api/items/%d", item)
	e.do("PATCH", path, map[string]any{"position": 5}, 204)
	e.do("PATCH", path, map[string]any{"status": "review"}, 204)
	e.do("PATCH", path, map[string]any{"status": "inventado"}, 400)

	events := e.do("GET", path, nil, 200)["events"].([]any)
	if len(events) != 2 {
		t.Fatalf("%d eventos, esperado 2", len(events))
	}
	last := events[0].(map[string]any)
	data, _ := json.Marshal(last["data"])
	if string(data) != `{"status":["backlog","review"]}` || last["actor"] != "root" {
		t.Fatalf("evento inesperado: %v", last)
	}
}
