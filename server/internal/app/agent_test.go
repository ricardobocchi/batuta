package app

import (
	"fmt"
	"testing"
)

func questionPayload() map[string]any {
	return map[string]any{"questions": []any{map[string]any{"question": "Qual banco?"}}}
}

func TestQuestionReachesInboxAndAnswerReturnsToAgent(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r, _, item := e.seed()
	msgs := fmt.Sprintf("/api/items/%d/messages", item)
	e.do("POST", msgs, chat("oi"), 409) // runner desconectado
	r.connect(nil, nil)
	run := e.start(r, item)
	if run["cwd"] != "/repo" || run["resume"] != "" {
		t.Fatalf("comando inesperado: %v", run)
	}
	runID := run["runId"]
	r.emit(id(1), map[string]any{"t": "session", "runId": runID, "sessionId": "sess-1"})
	r.emit(id(2), map[string]any{"t": "message", "runId": runID, "role": "assistant", "body": "olá"})
	r.emit(id(2), map[string]any{"t": "message", "runId": runID, "role": "assistant", "body": "olá"}) // reenvio
	r.emit(id(3), map[string]any{"t": "request", "runId": runID, "kind": "question", "payload": questionPayload()})

	if got := len(e.list(msgs)); got != 2 {
		t.Fatalf("%d mensagens, esperado 2 (sem duplicar)", got)
	}
	card := e.list("/api/items")[0]
	if card["waiting"] != true || card["running"] != true || card["status"] != "in_progress" {
		t.Fatalf("card inesperado: %v", card)
	}
	answer := "/api/requests/" + id(3) + "/answer"
	e.do("POST", answer, map[string]any{"answers": map[string]string{}}, 400)
	e.do("POST", answer, map[string]any{"answers": map[string]string{"Qual banco?": "MySQL"}}, 204)
	e.do("POST", answer, map[string]any{"answers": map[string]string{"Qual banco?": "Outro"}}, 409)
	got := r.expect("answer")["response"].(map[string]any)["answers"].(map[string]any)["Qual banco?"]
	if got != "MySQL" {
		t.Fatalf("resposta %v", got)
	}

	history := e.list(msgs)
	if last := history[len(history)-1]; last["role"] != "user" || last["body"] != "Qual banco?\n→ MySQL" {
		t.Fatalf("a resposta não entrou na conversa: %v", last)
	}

	r.emit(id(4), map[string]any{"t": "result", "runId": runID, "state": "done", "costUsd": 0.1})
	open := e.list("/api/requests")
	if len(open) != 1 || open[0]["kind"] != "finished" {
		t.Fatalf("pendências: %v", open)
	}
	// A próxima mensagem retoma a sessão e dispensa o aviso.
	if next := e.start(r, item); next["resume"] != "sess-1" {
		t.Fatalf("não retomou a sessão: %v", next)
	}
	if open := e.list("/api/requests"); len(open) != 0 {
		t.Fatalf("o aviso continuou aberto: %v", open)
	}
}

func TestAnswerGivenWhileRunnerIsOfflineIsDelivered(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r, _, item := e.seed()
	r.connect(nil, nil)
	runID := e.start(r, item)["runId"].(string)
	r.emit(id(1), map[string]any{"t": "request", "runId": runID, "kind": "permission", "payload": map[string]any{"tool": "Bash"}})
	r.disconnect()
	e.do("POST", "/api/requests/"+id(1)+"/answer", map[string]any{"behavior": "allow"}, 204)
	r.connect([]string{runID}, []string{id(1)})
	if a := r.expect("answer"); a["requestId"] != id(1) {
		t.Fatalf("resposta inesperada: %v", a)
	}
}

func TestRunnerRestartRaisesFailure(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r, _, item := e.seed()
	r.connect(nil, nil)
	runID := e.start(r, item)["runId"]
	r.emit(id(1), map[string]any{"t": "request", "runId": runID, "kind": "question", "payload": questionPayload()})
	r.disconnect()
	r.connect(nil, nil) // voltou sem a execução
	open := e.list("/api/requests")
	if len(open) != 1 || open[0]["kind"] != "failure" {
		t.Fatalf("esperado só o aviso de falha: %v", open)
	}
}

func TestStopWhileRunnerIsOffline(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r, _, item := e.seed()
	r.connect(nil, nil)
	runID := e.start(r, item)["runId"].(string)
	r.disconnect()
	e.do("POST", fmt.Sprintf("/api/items/%d/stop", item), nil, 202)
	r.connect([]string{runID}, nil)
	if m := r.expect("stop"); m["runId"] != runID {
		t.Fatalf("stop inesperado: %v", m)
	}
}

func TestOneAgentPerProject(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r, project, item := e.seed()
	other := e.item(project, "Outra")
	r.connect(nil, nil)
	e.start(r, item)
	e.do("POST", fmt.Sprintf("/api/items/%d/messages", other), chat("oi"), 409)
}

func TestBoardToolsAreLimitedToTheRunProject(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r, _, item := e.seed()
	foreign := e.item(int64(e.do("POST", "/api/projects", map[string]any{"name": "Outro"}, 200)["id"].(float64)), "Alheia")
	r.connect(nil, nil)
	runID := e.start(r, item)["runId"]
	tool := func(name string, in map[string]any, want int) {
		t.Helper()
		in["runId"] = runID
		e.do("POST", "/api/runner/tools/"+name, in, want, "Authorization", "Bearer "+r.token)
	}
	tool("update_task", map[string]any{"status": "review"}, 200)
	tool("update_task", map[string]any{"status": "done"}, 400)
	tool("update_task", map[string]any{"taskId": foreign, "title": "x"}, 403)
	tool("record_decision", map[string]any{"title": "Usar MySQL", "body": "já existe"}, 200)
	tool("create_task", map[string]any{"title": "Bug achado", "type": "bug"}, 200)

	detail := e.do("GET", fmt.Sprintf("/api/items/%d", item), nil, 200)
	if n := len(detail["decisions"].([]any)); n != 1 {
		t.Fatalf("%d decisões", n)
	}
	r.emit(id(9), map[string]any{"t": "result", "runId": runID, "state": "done"})
	tool("update_task", map[string]any{"status": "todo"}, 403) // execução encerrada
}

func TestMessageReachesAWorkingAgent(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r, _, item := e.seed()
	r.connect(nil, nil)
	run := e.start(r, item)
	path := fmt.Sprintf("/api/items/%d/messages", item)
	e.do("POST", path, chat("use tabs"), 202)
	if m := r.expect("say"); m["runId"] != run["runId"] || m["text"] != "use tabs" {
		t.Fatalf("mensagem inesperada: %v", m)
	}
	if ms := e.list(path); len(ms) != 2 || ms[1]["body"] != "use tabs" || ms[1]["role"] != "user" {
		t.Fatalf("conversa: %v", ms)
	}
	// O agente terminou antes de ler: a mensagem abre outro turno.
	r.emit(id(1), map[string]any{"t": "result", "runId": run["runId"], "state": "done"})
	r.emit(id(2), map[string]any{"t": "unread", "runId": run["runId"], "body": "use tabs"})
	if next := r.expect("run"); next["prompt"] != "use tabs" {
		t.Fatalf("a mensagem se perdeu: %v", next)
	}
}

func TestActivityIsStoredAndLiveTextIsNot(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r, _, item := e.seed()
	r.connect(nil, nil)
	path := fmt.Sprintf("/api/items/%d/messages", item)
	e.do("POST", path, chat("oi"), 202)
	run := r.expect("run")["runId"]
	ch := e.app.bus.subscribe()
	r.send(map[string]any{"t": "live", "runId": run, "kind": "text", "body": "escrevendo"}) // sem ack
	r.emit(id(1), map[string]any{"t": "message", "runId": run, "role": "thinking", "body": "penso"})
	r.emit(id(2), map[string]any{"t": "message", "runId": run, "role": "output", "body": "{}"})
	if c := <-ch; c.Topic != "live" || c.ItemID != item || c.Live.Text != "escrevendo" {
		t.Fatal(c)
	}
	ms := e.list(path)
	if len(ms) != 3 {
		t.Fatalf("%d mensagens", len(ms))
	}
	if rest := e.list(fmt.Sprintf("%s?after=%v", path, ms[1]["id"])); len(rest) != 1 || rest[0]["role"] != "output" {
		t.Fatal(rest)
	}
}
