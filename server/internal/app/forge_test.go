package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"batuta/internal/db"
	"batuta/internal/forge"
)

// fakeForge responde às rotas do Forgejo a partir de um mapa "MÉTODO caminho" -> corpo.
type fakeForge struct {
	mu     sync.Mutex
	routes map[string]any
	posted map[string]any
}

func (f *fakeForge) set(route string, body any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[route] = body
}

func (f *fakeForge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "token segredo" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	route := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v1/repos/acme/loja")
	body, ok := f.routes[route]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Method == http.MethodPost {
		f.posted = map[string]any{}
		json.NewDecoder(r.Body).Decode(&f.posted)
	}
	if p := r.URL.Query().Get("page"); p != "" && p != "1" {
		body = []any{}
	}
	json.NewEncoder(w).Encode(body)
}

func issue(n int, title, label string) map[string]any {
	return map[string]any{"number": n, "title": title, "body": "corpo", "state": "open", "html_url": fmt.Sprintf("http://f/issues/%d", n), "labels": []any{map[string]string{"name": label}}}
}

func forgeEnv(t *testing.T) (e *env, f *fakeForge, r *fakeRunner, sync func(want int)) {
	f = &fakeForge{routes: map[string]any{"GET /issues": []any{issue(7, "Login quebrado", "Kind/Bug")}}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c, err := forge.NewForgejo(srv.URL, "segredo")
	must(t, err)
	e = newForgeEnv(t, Forges{db.ProjectsForgeForgejo: c})
	rn := e.do("POST", "/api/runners", map[string]string{"name": "local"}, 201)
	r = &fakeRunner{e: e, token: rn["token"].(string)}
	e.do("POST", "/api/projects", map[string]any{"name": "Loja", "repoPath": "/repo", "runnerId": rn["id"], "forge": "forgejo", "repo": "acme/loja", "baseBranch": "main", "importIssues": true, "setupCommand": "npm ci"}, 200)
	return e, f, r, func(want int) { t.Helper(); e.do("POST", "/api/projects/1/sync", nil, want) }
}

func TestIssuesBecomeTasksOnceAndCloseWithTheIssue(t *testing.T) {
	t.Parallel()
	e, f, _, sync := forgeEnv(t)
	sync(204)
	sync(204)
	items := e.list("/api/items")
	if len(items) != 1 || items[0]["type"] != "bug" || items[0]["issueNumber"] != 7.0 || items[0]["status"] != "backlog" {
		t.Fatalf("importação inesperada: %v", items)
	}
	f.set("GET /issues", []any{})
	sync(204) // sumiu da lista, mas não foi encontrada: não conclui
	if s := e.list("/api/items")[0]["status"]; s != "backlog" {
		t.Fatalf("status %v", s)
	}
	closed := issue(7, "Login quebrado", "")
	closed["state"] = "closed"
	f.set("GET /issues/7", closed)
	sync(204)
	if s := e.list("/api/items")[0]["status"]; s != "done" {
		t.Fatalf("status %v", s)
	}
}

func TestSyncFailureIsShownOnTheProject(t *testing.T) {
	t.Parallel()
	e, f, _, sync := forgeEnv(t)
	f.mu.Lock()
	delete(f.routes, "GET /issues")
	f.mu.Unlock()
	sync(502)
	if st := e.list("/api/projects")[0]["sync"].(map[string]any); !strings.Contains(st["error"].(string), "não encontrado no Forgejo") {
		t.Fatalf("estado: %v", st)
	}
}

func TestDeliverOpensPullRequestAndMergeFinishesTheTask(t *testing.T) {
	t.Parallel()
	e, f, r, sync := forgeEnv(t)
	sync(204)
	r.connect(nil, nil)
	run := e.start(r, 1)
	if run["branch"] != "batuta/1-login-quebrado" || run["base"] != "main" {
		t.Fatalf("branch inesperado: %v", run)
	}
	e.do("POST", "/api/items/1/deliver", map[string]string{"tree": "abc"}, 409) // agente trabalhando
	r.emit(id(1), map[string]any{"t": "result", "runId": run["runId"], "state": "done"})

	pull := map[string]any{"number": 9, "state": "open", "html_url": "http://f/pulls/9", "comments": 0}
	f.set("POST /pulls", pull)
	done := make(chan struct{})
	go func() {
		defer close(done)
		cmd := r.expect("git")
		if args := cmd["args"].(map[string]any); cmd["op"] != "push" || args["tree"] != "abc" || args["message"] != "Login quebrado\n\nRefs #7" {
			t.Errorf("comando inesperado: %v", cmd)
		}
		r.send(map[string]any{"t": "git_result", "id": cmd["id"], "data": nil})
	}()
	e.do("POST", "/api/items/1/deliver", map[string]string{"tree": "abc"}, 200)
	<-done
	if f.posted["head"] != "batuta/1-login-quebrado" || f.posted["base"] != "main" || f.posted["body"] != "Closes #7" {
		t.Fatalf("PR inesperado: %v", f.posted)
	}

	pull["comments"] = 2
	f.set("GET /pulls/9", pull)
	sync(204)
	sync(204)
	var notices int
	for _, q := range e.list("/api/requests") {
		if q["kind"] == "comment" {
			notices++
			e.do("POST", "/api/requests/"+q["id"].(string)+"/answer", map[string]any{}, 204)
		}
	}
	if notices != 1 {
		t.Fatalf("%d avisos de comentário, esperado 1", notices)
	}

	merged := map[string]any{"number": 9, "state": "closed", "merged": true, "html_url": "http://f/pulls/9", "comments": 2}
	f.set("GET /pulls/9", merged)
	sync(204)
	if it := e.list("/api/items")[0]; it["status"] != "done" || it["prState"] != "merged" {
		t.Fatalf("tarefa: %v", it)
	}
	if cmd := r.expect("git"); cmd["op"] != "cleanup" {
		t.Fatalf("esperava limpeza: %v", cmd)
	}
	// Continuar depois do merge usa outro branch.
	if next := e.start(r, 1); next["branch"] != "batuta/1-login-quebrado-apos-pr-9" {
		t.Fatalf("branch: %v", next["branch"])
	}
}

func TestTasksWithBranchesRunInParallel(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	a, b := e.item(1, "A"), e.item(1, "B")
	r.connect(nil, nil)
	e.start(r, a)
	e.start(r, b)
	e.do("POST", fmt.Sprintf("/api/items/%d/messages", a), chat("oi"), 202) // a mesma tarefa recebe a mensagem, sem um segundo agente
	r.expect("say")
}

func TestProjectValidation(t *testing.T) {
	t.Parallel()
	e, _, _, sync := forgeEnv(t)
	sync(204)
	p := map[string]any{"name": "X", "forge": "forgejo", "repo": "acme/loja", "baseBranch": "main"}
	with := func(k string, v any) map[string]any {
		out := map[string]any{}
		for a, b := range p {
			out[a] = b
		}
		out[k] = v
		return out
	}
	e.do("POST", "/api/projects", with("repo", "../../admin"), 400)
	e.do("POST", "/api/projects", with("baseBranch", "--upload-pack=x"), 400)
	e.do("POST", "/api/projects", with("baseBranch", ""), 400)
	e.do("PUT", "/api/projects/1", with("repo", "acme/outro"), 409) // já há issue ligada
}
