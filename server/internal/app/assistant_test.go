package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// panel chama uma ferramenta do assistente como o runner faria.
func (r *fakeRunner) panel(run map[string]any, name string, args map[string]any, want int) map[string]any {
	r.e.t.Helper()
	return r.e.do("POST", "/api/runner/assistant/"+name, map[string]any{"runId": run["runId"], "args": args}, want, "Authorization", "Bearer "+r.token)
}

func (e *env) ask(r *fakeRunner, text string) map[string]any {
	e.t.Helper()
	e.do("POST", "/api/assistant/messages", map[string]any{"text": text, "profile": "claude-account", "runnerId": 1}, 202)
	return r.expect("assistant")
}

func (e *env) actions() []any {
	e.t.Helper()
	return e.do("GET", "/api/assistant", nil, 200)["actions"].([]any)
}

func (e *env) settled(i int, want string) map[string]any {
	e.t.Helper()
	var ac map[string]any
	for range 100 {
		if ac = e.actions()[i].(map[string]any); ac["state"] == want {
			return ac
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatalf("ação %d em %v (%v), esperado %s", i, ac["state"], ac["result"], want)
	return nil
}

func TestAssistantProposesAndServerExecutesInOrder(t *testing.T) {
	t.Parallel()
	e, f, r, _ := forgeEnv(t)
	repo := map[string]any{"full_name": "acme/nova", "default_branch": "main", "ssh_url": "git@f:acme/nova.git", "clone_url": "https://f/acme/nova.git"}
	f.set("POST /api/v1/orgs/acme/repos", repo)
	f.set("GET /api/v1/repos/acme/nova", repo)
	r.connect(nil, nil)

	run := e.ask(r, "crie o projeto Nova")
	r.panel(run, "create_repository", map[string]any{"forge": "forgejo", "repo": "../x"}, 400)
	r.panel(run, "create_repository", map[string]any{"forge": "github", "repo": "acme/nova"}, 400) // não configurado
	r.panel(run, "create_repository", map[string]any{"forge": "forgejo", "repo": "acme/nova"}, 200)
	r.panel(run, "clone_repository", map[string]any{"forge": "forgejo", "repo": "acme/nova", "path": "/repos/nova"}, 200)
	r.panel(run, "save_project", map[string]any{"name": "Nova", "forge": "forgejo", "repo": "acme/nova"}, 400) // sem branch base
	r.panel(run, "save_project", map[string]any{"name": "Nova", "forge": "forgejo", "repo": "acme/nova", "baseBranch": "main", "repoPath": "/repos/nova"}, 200)
	r.emit(id(1), map[string]any{"t": "session", "runId": run["runId"], "sessionId": "s1"})
	r.emit(id(2), map[string]any{"t": "result", "runId": run["runId"], "state": "done"})

	if n := len(e.list("/api/projects")); n != 1 || f.posted != nil {
		t.Fatal("algo foi feito antes da confirmação")
	}
	answer := func(n int, approve bool, want int) {
		t.Helper()
		e.do("POST", fmt.Sprintf("/api/assistant/actions/%d", n), map[string]any{"approve": approve}, want)
	}
	answer(2, true, 409) // fora de ordem
	answer(1, true, 202)
	e.settled(0, "done")
	if f.posted["private"] != true {
		t.Fatalf("o repositório deveria ser privado: %v", f.posted)
	}
	answer(1, true, 409)
	answer(2, true, 202)
	clone := r.expect("git")
	if clone["op"] != "clone" || clone["repoPath"] != "/repos/nova" || clone["args"].(map[string]any)["url"] != "git@f:acme/nova.git" {
		t.Fatalf("clone inesperado: %v", clone)
	}
	r.send(map[string]any{"t": "git_result", "id": clone["id"], "data": nil})
	e.settled(1, "done")
	answer(3, true, 202)
	e.settled(2, "done")

	next := r.expect("assistant") // continua sozinho, na mesma sessão, com os resultados
	if next["resume"] != "s1" || next["prompt"] == "" {
		t.Fatalf("continuação inesperada: %v", next)
	}
	ps := e.list("/api/projects")
	if len(ps) != 2 || ps[1]["name"] != "Nova" || ps[1]["runnerId"] != float64(1) || ps[1]["importIssues"] != false {
		t.Fatalf("projetos: %v", ps)
	}
}

func TestAssistantDenialCancelsWhatDependsOnIt(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	r.connect(nil, nil)
	run := e.ask(r, "x")
	for _, n := range []string{"A", "B"} {
		r.panel(run, "save_project", map[string]any{"name": n}, 200)
	}
	r.emit(id(1), map[string]any{"t": "result", "runId": run["runId"], "state": "done"})
	r.panel(run, "save_project", map[string]any{"name": "C"}, 403) // turno encerrado
	e.do("POST", "/api/assistant/actions/1", map[string]any{"approve": false}, 202)
	e.settled(0, "denied")
	e.settled(1, "cancelled")
	if n := len(e.list("/api/projects")); n != 1 {
		t.Fatalf("%d projetos", n)
	}
	e.ask(r, "outra coisa") // sem motivo, não respondeu sozinho
}

func TestAssistantChangesOnlyRequestedProjectFields(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	r.connect(nil, nil)
	run := e.ask(r, "x")
	r.panel(run, "save_project", map[string]any{"projectId": 1, "testCommand": "make test"}, 200)
	e.do("POST", "/api/assistant/actions/1", map[string]any{"approve": true}, 202)
	e.settled(0, "done")
	p := e.list("/api/projects")[0]
	if p["testCommand"] != "make test" || p["repo"] != "acme/loja" || p["setupCommand"] != "npm ci" {
		t.Fatalf("projeto: %v", p)
	}
	r.emit(id(1), map[string]any{"t": "result", "runId": run["runId"], "state": "done"})
	r.expect("assistant") // confirmado durante o turno: o resultado segue quando ele termina
}

func TestAssistantConversationIsPrivate(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	r.connect(nil, nil)
	run := e.ask(r, "segredo")
	r.panel(run, "save_project", map[string]any{"name": "A"}, 200)
	task := r.panel(run, "create_task", map[string]any{"projectId": 1, "title": "Nova"}, 200)
	if ev := e.do("GET", fmt.Sprintf("/api/items/%v", task["id"]), nil, 200)["events"].([]any)[0].(map[string]any); ev["actor"] != "assistente (root)" {
		t.Fatalf("autor: %v", ev["actor"])
	}
	e.do("POST", "/api/users", map[string]any{"username": "ana", "password": testPassword, "role": "admin"}, 201)
	e.login("ana", testPassword, 200)
	if out := e.do("GET", "/api/assistant", nil, 200); len(out["messages"].([]any)) != 0 || len(out["actions"].([]any)) != 0 {
		t.Fatalf("conversa alheia: %v", out)
	}
	e.do("POST", "/api/assistant/actions/1", map[string]any{"approve": true}, 404)
}

func TestUserCanAlwaysTalkToTheAssistant(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	r.connect(nil, nil)
	say := func(text string) {
		t.Helper()
		e.do("POST", "/api/assistant/messages", map[string]any{"text": text, "profile": "claude-account", "runnerId": 1}, 202)
	}
	run := e.ask(r, "crie o projeto Nova")
	r.panel(run, "save_project", map[string]any{"name": "Nova"}, 200)

	say("e use o branch main") // enquanto ele responde
	if m := r.expect("say"); m["runId"] != run["runId"] || m["text"] != "e use o branch main" {
		t.Fatal(m)
	}
	r.emit(id(1), map[string]any{"t": "result", "runId": run["runId"], "state": "done"})

	// Com uma confirmação aberta, a conversa segue e a proposta continua valendo.
	say("opção 1")
	next := r.expect("assistant")
	if p := next["prompt"].(string); !strings.Contains(p, "sem conclusão") || !strings.HasSuffix(p, "opção 1") {
		t.Fatal(p)
	}
	e.do("POST", "/api/assistant/actions/1", map[string]any{"approve": true}, 202)
	e.settled(0, "done")
	r.emit(id(2), map[string]any{"t": "result", "runId": next["runId"], "state": "done"})
	if p := r.expect("assistant"); !strings.Contains(p["prompt"].(string), "feita") {
		t.Fatalf("o resultado não chegou ao assistente: %v", p)
	} else {
		run = p
	}

	// Chegou depois do fim: abre outro turno, sem repetir a mensagem na conversa.
	say("mais uma coisa")
	r.expect("say")
	r.emit(id(3), map[string]any{"t": "result", "runId": run["runId"], "state": "done"})
	r.emit(id(4), map[string]any{"t": "unread", "runId": run["runId"], "body": "mais uma coisa"})
	if p := r.expect("assistant"); p["prompt"] != "mais uma coisa" {
		t.Fatal(p)
	}
	if n := len(e.do("GET", "/api/assistant", nil, 200)["messages"].([]any)); n != 4 {
		t.Fatalf("%d mensagens na conversa", n)
	}
}

func TestLiveTextOfTheAssistantIsPrivate(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	r.connect(nil, nil)
	run := e.ask(r, "oi")
	ch := e.app.bus.subscribe()
	r.send(map[string]any{"t": "live", "runId": run["runId"], "kind": "text", "body": "pensando alto"})
	for c := range ch {
		if c.Topic != "live" {
			continue
		}
		if c.onlyTo != 1 || c.ItemID != 0 || c.Live.Text != "pensando alto" {
			t.Fatalf("%+v", c)
		}
		return
	}
}
