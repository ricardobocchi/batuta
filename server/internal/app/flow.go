package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"batuta/internal/db"
)

// maxRounds limita as idas e voltas entre desenvolvimento e verificação sem o usuário.
const maxRounds = 3

// stageOrder é a sequência do fluxo; o usuário escolhe quais etapas valem.
var stageOrder = []db.FlowsStage{db.FlowsStagePlan, db.FlowsStageDevelop, db.FlowsStageTest, db.FlowsStageReview}

var stageNames = map[db.FlowsStage]string{
	db.FlowsStagePlan: "Planejamento", db.FlowsStageDevelop: "Desenvolvimento", db.FlowsStageTest: "Teste", db.FlowsStageReview: "Revisão",
}

// flowStages liga cada etapa do fluxo ao perfil de IA que a executa.
type flowStages map[db.FlowsStage]string

func stagesOf(f db.Flow) (flowStages, error) {
	var s flowStages
	err := json.Unmarshal(f.Stages, &s)
	return s, err
}

// after devolve a etapa seguinte, ou "" quando o fluxo terminou.
func (s flowStages) after(stage db.FlowsStage) db.FlowsStage {
	passed := false
	for _, st := range stageOrder {
		if _, enabled := s[st]; passed && enabled {
			return st
		}
		passed = passed || st == stage
	}
	return ""
}

type stageResult struct {
	state   db.RunsState
	verdict db.RunsVerdict
	report  string
	err     string
}

type flowNotice struct {
	kind    db.RequestsKind
	payload fiber.Map
}

func pause(f db.Flow, reason string) (db.Flow, *flowNotice) {
	f.State = db.FlowsStatePaused
	return f, &flowNotice{db.RequestsKindFailure, fiber.Map{"error": reason}}
}

// nextStep decide para onde o fluxo vai depois que uma etapa termina.
func nextStep(f db.Flow, stages flowStages, r stageResult) (db.Flow, *flowNotice) {
	switch {
	case r.state == db.RunsStateStopped:
		f.State = db.FlowsStatePaused // foi o usuário: não precisa de aviso
		return f, nil
	case r.state != db.RunsStateDone:
		return pause(f, r.err)
	case f.Stage != db.FlowsStageDevelop && r.verdict == db.RunsVerdictNone:
		return pause(f, "a etapa de "+strings.ToLower(stageNames[f.Stage])+" terminou sem apresentar um resultado")
	}
	if f.Stage == db.FlowsStagePlan {
		f.State, f.Plan, f.Feedback = db.FlowsStateWaiting, r.report, ""
		return f, &flowNotice{db.RequestsKindPlan, fiber.Map{"plan": r.report}}
	}
	if r.verdict == db.RunsVerdictChanges {
		f.Feedback = "Resultado da etapa de " + strings.ToLower(stageNames[f.Stage]) + ":\n\n" + r.report
		f.Stage = db.FlowsStageDevelop
		if f.Round >= maxRounds {
			return pause(f, fmt.Sprintf("as mudanças pedidas não foram resolvidas em %d rodadas. Oriente o agente e retome.\n\n%s", maxRounds, r.report))
		}
		f.Round++
		return f, nil
	}
	next := stages.after(f.Stage)
	if next == "" {
		f.State, f.Feedback = db.FlowsStateReady, ""
		return f, &flowNotice{db.RequestsKindFinished, fiber.Map{"ready": true}}
	}
	if f.Stage == db.FlowsStageDevelop {
		f.Feedback = "" // já foi tratado; a verificação recomeça sem ele
	}
	f.Stage = next
	return f, nil
}

func stagePrompt(f db.Flow) string {
	var b strings.Builder
	section := func(title, text string) {
		if text != "" {
			fmt.Fprintf(&b, "\n\n## %s\n\n%s", title, text)
		}
	}
	switch f.Stage {
	case db.FlowsStagePlan:
		b.WriteString("Elabore o plano de implementação desta tarefa.")
	case db.FlowsStageDevelop:
		b.WriteString("Implemente esta tarefa.")
		if f.Feedback != "" {
			b.Reset()
			b.WriteString("Trate as observações abaixo na implementação desta tarefa.")
		}
	case db.FlowsStageTest:
		b.WriteString("Teste a implementação desta tarefa.")
	case db.FlowsStageReview:
		b.WriteString("Revise a implementação desta tarefa.")
	}
	section("Orientação do usuário", f.Guidance)
	section("Plano aprovado", f.Plan)
	section("Observações", f.Feedback)
	return b.String()
}

func saveFlow(ctx context.Context, q *db.Queries, f db.Flow) error {
	return q.UpdateFlow(ctx, db.UpdateFlowParams{State: f.State, Stage: f.Stage, Round: f.Round, Plan: f.Plan, Feedback: f.Feedback, Guidance: f.Guidance, ID: f.ID})
}

// advanceFlow aplica, na mesma transação que encerra a execução, a transição do fluxo.
func advanceFlow(ctx context.Context, q *db.Queries, run db.Run, state db.RunsState, errText string) (*flowNotice, error) {
	f, err := q.LockFlow(ctx, *run.FlowID)
	if err != nil {
		return nil, err
	}
	if f.State != db.FlowsStateRunning {
		return nil, nil
	}
	stages, err := stagesOf(f)
	if err != nil {
		return nil, err
	}
	// O veredito chega durante a execução; a cópia recebida pode ser anterior a ele.
	fresh, err := q.GetRun(ctx, run.ID)
	if err != nil {
		return nil, err
	}
	res := stageResult{state: state, verdict: fresh.Verdict, err: errText}
	if fresh.Report != nil {
		res.report = *fresh.Report
	}
	next, notice := nextStep(f, stages, res)
	if it, err := q.GetItem(ctx, run.ItemID); err != nil {
		return nil, err
	} else if it.Status == db.ItemsStatusDone { // concluída pelo usuário ou pelo merge no meio do caminho
		next, notice = f, nil
		next.State = db.FlowsStateCancelled
	}
	if err := saveFlow(ctx, q, next); err != nil {
		return nil, err
	}
	if next.State == db.FlowsStateReady {
		review := db.ItemsStatusReview
		if err := logEvent(ctx, q, system, run.ProjectID, &run.ItemID, "flow_ready", fiber.Map{"rounds": next.Round}); err != nil {
			return nil, err
		}
		return notice, patchItemTx(ctx, q, system, run.ItemID, itemPatch{Status: &review})
	}
	return notice, nil
}

// dispatchFlow inicia a etapa atual, se o fluxo estiver em andamento e sem agente ativo.
// Pode ser chamada quantas vezes for preciso: também retoma fluxos depois de uma queda.
func (a *App) dispatchFlow(id int64) {
	err := func() error {
		a.hub.dispatch.Lock()
		defer a.hub.dispatch.Unlock()
		f, err := a.q.GetFlow(bg, id)
		if err != nil || f.State != db.FlowsStateRunning {
			return err
		}
		if _, err := a.q.ActiveRunOnItem(bg, f.ItemID); err == nil {
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		stages, err := stagesOf(f)
		if err != nil {
			return err
		}
		title := stageNames[f.Stage]
		if f.Round > 1 {
			title += fmt.Sprintf(", rodada %d", f.Round)
		}
		_, err = a.launch(bg, launch{
			itemID: f.ItemID, role: db.RunsRole(f.Stage), profile: stages[f.Stage], prompt: stagePrompt(f), flow: &f,
			who: system, message: title, messageRole: db.MessagesRoleSystem,
		})
		if errors.Is(err, errRunnerOffline) {
			return nil // segue quando o runner reconectar
		}
		var fe *fiber.Error
		if errors.As(err, &fe) {
			return a.pauseFlow(f, fe.Message)
		}
		return err
	}()
	if err != nil {
		log.Printf("fluxo %d: %v", id, err)
	}
}

// pauseFlow registra que uma etapa nem pôde começar.
func (a *App) pauseFlow(f db.Flow, reason string) error {
	paused := false
	err := a.tx(bg, func(q *db.Queries) error {
		cur, err := q.LockFlow(bg, f.ID)
		if err != nil || cur.State != db.FlowsStateRunning {
			return err // o encerramento da execução já pausou
		}
		paused = true
		next, notice := pause(cur, reason)
		if err := saveFlow(bg, q, next); err != nil {
			return err
		}
		return createNotice(bg, q, f.ItemID, nil, notice)
	})
	if err == nil && paused {
		a.announce(f.ItemID, string(db.RequestsKindFailure))
	}
	return err
}

func createNotice(ctx context.Context, q *db.Queries, item int64, run *string, n *flowNotice) error {
	p, err := json.Marshal(n.payload)
	if err != nil {
		return err
	}
	_, err = q.CreateRequest(ctx, db.CreateRequestParams{ID: uuid.NewString(), ItemID: item, RunID: run, Kind: n.kind, Payload: p})
	return err
}

// resumeFlows continua os fluxos que perderam a vez enquanto o servidor ou o runner estava fora.
func (a *App) resumeFlows(runnerID int64) {
	ids, err := a.q.ListStalledFlows(bg, &runnerID)
	if err != nil {
		log.Printf("retomada de fluxos: %v", err)
		return
	}
	for _, id := range ids {
		a.dispatchFlow(id)
	}
}

// flowBusy diz se o fluxo da tarefa ainda está com a palavra.
func flowBusy(ctx context.Context, q *db.Queries, item int64) error {
	f, err := q.LastFlow(ctx, item)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	case f.State == db.FlowsStateRunning:
		return conflict("o fluxo desta tarefa está em andamento")
	case f.State == db.FlowsStateWaiting:
		return conflict("responda ao plano antes de continuar")
	}
	return nil
}

func (a *App) startFlow(c fiber.Ctx) error {
	in, err := body[struct {
		Stages      flowStages
		AcceptEdits bool
		Guidance    string
	}](c)
	if err != nil {
		return err
	}
	id, err := a.beginFlow(c.Context(), userActor(c), fiber.Params[int64](c, "id"), in.Stages, in.AcceptEdits, in.Guidance)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

func (a *App) beginFlow(ctx context.Context, who actor, itemID int64, chosen flowStages, acceptEdits bool, guidance string) (int64, error) {
	stages := flowStages{}
	for _, st := range stageOrder {
		if p := chosen[st]; p != "" {
			stages[st] = p
		}
	}
	if stages[db.FlowsStageDevelop] == "" {
		return 0, bad("escolha a IA que vai desenvolver")
	}
	first := db.FlowsStageDevelop
	if stages[db.FlowsStagePlan] != "" {
		first = db.FlowsStagePlan
	}
	raw, err := json.Marshal(stages)
	if err != nil {
		return 0, err
	}
	var id int64
	err = a.tx(ctx, func(q *db.Queries) error {
		it, err := q.LockItem(ctx, itemID)
		if err != nil {
			return err
		}
		p, err := q.GetProject(ctx, it.ProjectID)
		if err != nil {
			return err
		}
		if p.BaseBranch == "" {
			return conflict("defina o branch base do projeto: o fluxo precisa de um diretório só da tarefa")
		}
		if err := flowBusy(ctx, q, it.ID); err != nil {
			return err
		}
		if _, err := q.ActiveRunOnItem(ctx, it.ID); err == nil {
			return conflict("o agente ainda está trabalhando nesta tarefa")
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if id, err = q.CreateFlow(ctx, db.CreateFlowParams{ItemID: it.ID, Stage: first, Stages: raw, AcceptEdits: acceptEdits, Guidance: strings.TrimSpace(guidance)}); err != nil {
			return err
		}
		return logEvent(ctx, q, who, it.ProjectID, &it.ID, "flow_started", fiber.Map{"stages": stages, "acceptEdits": acceptEdits})
	})
	if err != nil {
		return 0, err
	}
	a.bus.publish(change{Topic: "items", ItemID: itemID})
	a.dispatchFlow(id)
	return id, nil
}

// resumeFlow continua um fluxo pausado, com uma orientação opcional.
func (a *App) resumeFlow(c fiber.Ctx) error {
	in, err := body[struct{ Message string }](c)
	if err != nil {
		return err
	}
	return a.changeFlow(c, "flow_resumed", func(ctx context.Context, q *db.Queries, f *db.Flow) error {
		if f.State != db.FlowsStatePaused {
			return conflict("o fluxo não está pausado")
		}
		f.State, f.Round = db.FlowsStateRunning, 1
		if m := strings.TrimSpace(in.Message); m != "" {
			f.Feedback = strings.TrimSpace(f.Feedback + "\n\nOrientação do usuário:\n\n" + m)
		}
		return q.DismissItemNotices(ctx, f.ItemID)
	})
}

func (a *App) cancelFlow(c fiber.Ctx) error {
	return a.changeFlow(c, "flow_cancelled", func(ctx context.Context, q *db.Queries, f *db.Flow) error {
		if f.State == db.FlowsStateReady || f.State == db.FlowsStateCancelled {
			return conflict("o fluxo já terminou")
		}
		if _, err := q.ActiveRunOnItem(ctx, f.ItemID); err == nil {
			return conflict("interrompa o agente antes de encerrar o fluxo")
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		f.State = db.FlowsStateCancelled
		if err := q.CancelPlanRequests(ctx, f.ItemID); err != nil {
			return err
		}
		return q.DismissItemNotices(ctx, f.ItemID)
	})
}

func (a *App) changeFlow(c fiber.Ctx, event string, fn func(context.Context, *db.Queries, *db.Flow) error) error {
	ctx, itemID := c.Context(), fiber.Params[int64](c, "id")
	var f db.Flow
	apply := func() error {
		// Impede que uma etapa comece enquanto o fluxo muda de estado.
		a.hub.dispatch.Lock()
		defer a.hub.dispatch.Unlock()
		return a.tx(ctx, func(q *db.Queries) error {
			it, err := q.GetItem(ctx, itemID)
			if err != nil {
				return err
			}
			if f, err = q.LastFlow(ctx, itemID); err != nil {
				return err
			}
			if f, err = q.LockFlow(ctx, f.ID); err != nil {
				return err
			}
			if err := fn(ctx, q, &f); err != nil {
				return err
			}
			if err := saveFlow(ctx, q, f); err != nil {
				return err
			}
			return logEvent(ctx, q, userActor(c), it.ProjectID, &itemID, event, fiber.Map{})
		})
	}
	if err := apply(); err != nil {
		return err
	}
	a.bus.publish(change{Topic: "requests", ItemID: itemID})
	a.bus.publish(change{Topic: "items", ItemID: itemID})
	a.dispatchFlow(f.ID)
	return c.SendStatus(fiber.StatusNoContent)
}

// answerPlan registra a decisão do usuário sobre o plano.
func answerPlan(ctx context.Context, q *db.Queries, flowID int64, in answer) error {
	f, err := q.LockFlow(ctx, flowID)
	if err != nil {
		return err
	}
	if f.State != db.FlowsStateWaiting {
		return conflict("este plano não está mais em aberto")
	}
	f.State = db.FlowsStateRunning
	if in.Behavior == "allow" {
		f.Stage = db.FlowsStageDevelop
		if in.Message != "" {
			f.Plan += "\n\n### Observações do usuário ao aprovar\n\n" + in.Message
		}
	} else {
		f.Feedback = "O usuário pediu mudanças no plano:\n\n" + in.Message
	}
	return saveFlow(ctx, q, f)
}

// submitResult guarda o que a etapa concluiu; a transição só acontece quando a execução termina.
func (a *App) submitResult(c fiber.Ctx, run db.Run, verdict, report string) error {
	if run.FlowID == nil || run.Role == db.RunsRoleDevelop {
		return bad("esta execução não apresenta resultado")
	}
	if strings.TrimSpace(report) == "" {
		return bad("informe o relatório")
	}
	v := db.RunsVerdict(verdict)
	if run.Role == db.RunsRolePlan {
		v = db.RunsVerdictApproved // quem aprova o plano é o usuário
	}
	if v != db.RunsVerdictApproved && v != db.RunsVerdictChanges {
		return bad("o resultado deve ser approved ou changes")
	}
	ctx := c.Context()
	heading := map[db.RunsVerdict]string{db.RunsVerdictApproved: "Aprovado", db.RunsVerdictChanges: "Pediu mudanças"}[v]
	if run.Role == db.RunsRolePlan {
		heading = "Plano"
	}
	err := a.tx(ctx, func(q *db.Queries) error {
		if err := q.SetRunVerdict(ctx, db.SetRunVerdictParams{Verdict: v, Report: &report, ID: run.ID}); err != nil {
			return err
		}
		_, err := q.CreateMessage(ctx, db.CreateMessageParams{ExtID: uuid.NewString(), ItemID: run.ItemID, RunID: &run.ID, Role: db.MessagesRoleAssistant, Body: "**" + heading + "**\n\n" + report, Actor: agentName(run)})
		return err
	})
	if err != nil {
		return err
	}
	a.bus.publish(change{Topic: "messages", ItemID: run.ItemID})
	return c.JSON(fiber.Map{"ok": true})
}
