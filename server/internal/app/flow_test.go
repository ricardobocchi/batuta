package app

import (
	"fmt"
	"strings"
	"testing"

	"batuta/internal/db"
)

func TestNextStep(t *testing.T) {
	t.Parallel()
	const p = "claude-account"
	full := flowStages{db.FlowsStagePlan: p, db.FlowsStageDevelop: p, db.FlowsStageTest: p, db.FlowsStageReview: p}
	done := func(v db.RunsVerdict) stageResult {
		return stageResult{state: db.RunsStateDone, verdict: v, report: "r"}
	}
	const run, paused = db.FlowsStateRunning, db.FlowsStatePaused
	for name, c := range map[string]struct {
		stages    flowStages
		stage     db.FlowsStage
		round     int32
		result    stageResult
		wantState db.FlowsState
		wantStage db.FlowsStage
		wantRound int32
		notice    db.RequestsKind
	}{
		"plano espera o usuário":    {full, "plan", 1, done("approved"), "waiting", "plan", 1, "plan"},
		"desenvolveu, testa":        {full, "develop", 1, done("none"), run, "test", 1, ""},
		"teste reprovado volta":     {full, "test", 1, done("changes"), run, "develop", 2, ""},
		"revisão reprovada volta":   {full, "review", 2, done("changes"), run, "develop", 3, ""},
		"limite de rodadas":         {full, "test", 3, done("changes"), paused, "develop", 3, "failure"},
		"revisão aprovada termina":  {full, "review", 1, done("approved"), "ready", "review", 1, "finished"},
		"sem resultado não avança":  {full, "test", 1, done("none"), paused, "test", 1, "failure"},
		"falha pausa":               {full, "develop", 1, stageResult{state: db.RunsStateFailed, err: "x"}, paused, "develop", 1, "failure"},
		"interrupção pausa":         {full, "develop", 1, stageResult{state: db.RunsStateStopped}, paused, "develop", 1, ""},
		"etapas puladas":            {flowStages{db.FlowsStageDevelop: p, db.FlowsStageReview: p}, "develop", 1, done("none"), run, "review", 1, ""},
		"só desenvolver já termina": {flowStages{db.FlowsStageDevelop: p}, "develop", 1, done("none"), "ready", "develop", 1, "finished"},
	} {
		t.Run(name, func(t *testing.T) {
			got, n := nextStep(db.Flow{State: run, Stage: c.stage, Round: c.round}, c.stages, c.result)
			var kind db.RequestsKind
			if n != nil {
				kind = n.kind
			}
			if got.State != c.wantState || got.Stage != c.wantStage || got.Round != c.wantRound || kind != c.notice {
				t.Fatalf("%s/%s rodada %d aviso %q", got.State, got.Stage, got.Round, kind)
			}
		})
	}
}

// flowDriver faz o papel do runner em cada etapa.
type flowDriver struct {
	*fakeRunner
	n int
}

func (d *flowDriver) finish(run map[string]any, state, verdict string) {
	d.e.t.Helper()
	if verdict != "" {
		d.e.do("POST", "/api/runner/tools/submit_result", map[string]any{"runId": run["runId"], "verdict": verdict, "body": "relatório " + verdict}, 200, "Authorization", "Bearer "+d.token)
	}
	d.n++
	d.emit(id(100+d.n), map[string]any{"t": "session", "runId": run["runId"], "sessionId": "s-" + run["role"].(string)})
	d.n++
	d.emit(id(100+d.n), map[string]any{"t": "result", "runId": run["runId"], "state": state})
}

func (d *flowDriver) stage(role string) map[string]any {
	d.e.t.Helper()
	run := d.expect("run")
	if run["role"] != role {
		d.e.t.Fatalf("etapa %v, esperado %s", run["role"], role)
	}
	return run
}

func allStages(edits bool) map[string]any {
	const p = "claude-account"
	return map[string]any{"stages": map[string]string{"plan": p, "develop": p, "test": p, "review": p}, "acceptEdits": edits}
}

func TestFlowGoesFromPlanToReadyWithOneCorrection(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	item := e.item(1, "Fluxo")
	path := fmt.Sprintf("/api/items/%d", item)
	r.connect(nil, nil)
	d := &flowDriver{fakeRunner: r}

	e.do("POST", path+"/flow", map[string]any{"stages": map[string]string{"plan": "claude-account"}}, 400)
	e.do("POST", path+"/flow", allStages(true), 201)
	run := d.stage("plan")
	if run["setupCommand"] != "npm ci" {
		t.Fatalf("faltou o comando de preparação: %v", run)
	}
	if run["acceptEdits"] != false {
		t.Fatal("só o desenvolvedor pode editar sem perguntar")
	}
	e.do("POST", path+"/flow", allStages(true), 409)
	d.finish(run, "done", "approved")

	plan := e.list("/api/requests")
	if len(plan) != 1 || plan[0]["kind"] != "plan" {
		t.Fatalf("pendências: %v", plan)
	}
	e.do("POST", path+"/messages", chat("oi"), 409)
	answer := func(in map[string]any, want int) {
		t.Helper()
		e.do("POST", "/api/requests/"+e.list("/api/requests")[0]["id"].(string)+"/answer", in, want)
	}
	answer(map[string]any{"behavior": "deny"}, 400)
	answer(map[string]any{"behavior": "deny", "message": "mais simples"}, 204)
	run = d.stage("plan")
	if run["resume"] != "s-plan" {
		t.Fatalf("o planejador perdeu a sessão: %v", run)
	}
	d.finish(run, "done", "approved")
	answer(map[string]any{"behavior": "allow"}, 204)

	run = d.stage("develop")
	if run["acceptEdits"] != true || run["resume"] != "" {
		t.Fatalf("desenvolvedor inesperado: %v", run)
	}
	d.finish(run, "done", "")
	d.finish(d.stage("test"), "done", "changes")
	run = d.stage("develop")
	if run["resume"] != "s-develop" {
		t.Fatalf("o desenvolvedor perdeu a sessão: %v", run)
	}
	d.finish(run, "done", "")
	run = d.stage("test")
	if run["resume"] != "" {
		t.Fatal("o testador deve começar do zero")
	}
	d.finish(run, "done", "approved")
	d.finish(d.stage("review"), "done", "approved")

	card := e.do("GET", path, nil, 200)
	if card["flow"].(map[string]any)["state"] != "ready" || card["item"].(map[string]any)["status"] != "review" {
		t.Fatalf("fluxo não terminou: %v", card["flow"])
	}
	if open := e.list("/api/requests"); len(open) != 1 || open[0]["kind"] != "finished" {
		t.Fatalf("pendências: %v", open)
	}
}

func TestFlowPausesAndResumes(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	item := e.item(1, "Fluxo")
	path := fmt.Sprintf("/api/items/%d", item)
	d := &flowDriver{fakeRunner: r}

	// Com o runner fora, a etapa começa quando ele conectar.
	e.do("POST", path+"/flow", allStages(false), 201)
	r.connect(nil, nil)
	run := d.stage("plan")
	d.finish(run, "stopped", "")
	e.do("POST", path+"/flow/resume", map[string]any{"message": "vá"}, 204)
	run = d.stage("plan")
	e.do("POST", path+"/flow/cancel", nil, 409) // agente ativo
	d.finish(run, "failed", "")
	e.do("POST", path+"/flow/cancel", nil, 204)
	e.do("POST", path+"/flow/resume", map[string]any{}, 409)
	e.start(r, item) // a conversa volta a funcionar
}

func TestFlowNeedsItsOwnDirectory(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, _, item := e.seed()
	e.do("POST", fmt.Sprintf("/api/items/%d/flow", item), allStages(false), 409)
}

func TestWhatTheUserSaysReachesLaterStages(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	item := e.item(1, "Fluxo")
	r.connect(nil, nil)
	d := &flowDriver{fakeRunner: r}
	e.do("POST", fmt.Sprintf("/api/items/%d/flow", item), map[string]any{"stages": map[string]string{"develop": "claude-account", "review": "claude-account"}}, 201)
	run := d.stage("develop")
	e.do("POST", fmt.Sprintf("/api/items/%d/messages", item), chat("sem dependências novas"), 202)
	r.expect("say")
	d.finish(run, "done", "")
	if p := d.stage("review")["prompt"].(string); !strings.Contains(p, "sem dependências novas") {
		t.Fatalf("o revisor não soube do combinado: %s", p)
	}
}

func TestSandboxSettingsReachTheRunner(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	project := func(over map[string]any) map[string]any {
		p := map[string]any{"name": "Loja", "repoPath": "/repo", "runnerId": 1, "forge": "forgejo", "repo": "acme/loja", "baseBranch": "main"}
		for k, v := range over {
			p[k] = v
		}
		return p
	}
	e.do("POST", "/api/projects", map[string]any{"name": "Sem branch", "sandbox": true}, 400)
	e.do("PUT", "/api/projects/1", project(map[string]any{"sandbox": true, "sandboxImage": "--privileged"}), 400)

	r.connect(nil, nil)
	e.do("PUT", "/api/projects/1", project(map[string]any{"sandboxAutoApprove": true}), 200)
	if p := e.list("/api/projects")[0]; p["sandboxAutoApprove"] != false {
		t.Fatal("aprovar tudo só pode valer dentro do container")
	}
	e.do("POST", fmt.Sprintf("/api/items/%d/messages", e.item(1, "Fora")), chat("oi"), 202)
	if run := r.expect("run"); run["sandbox"] != nil {
		t.Fatalf("sem isolamento, nada a enviar: %v", run["sandbox"])
	}

	e.do("PUT", "/api/projects/1", project(map[string]any{"sandbox": true, "sandboxImage": "acme/java:21", "sandboxAutoApprove": true}), 200)
	e.do("POST", fmt.Sprintf("/api/items/%d/messages", e.item(1, "Dentro")), chat("oi"), 202)
	box, _ := r.expect("run")["sandbox"].(map[string]any)
	if box["image"] != "acme/java:21" || box["autoApprove"] != true {
		t.Fatalf("configuração do container não chegou: %v", box)
	}
}
