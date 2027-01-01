package app

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"batuta/internal/db"
)

var roleNames = map[db.RunsRole]string{
	db.RunsRoleChat: "agente", db.RunsRolePlan: "planejador", db.RunsRoleDevelop: "desenvolvedor", db.RunsRoleTest: "testador", db.RunsRoleReview: "revisor",
}

func agentName(run db.Run) string { return roleNames[run.Role] + " (" + run.Profile + ")" }

func (a *App) announce(itemID int64, kind string) {
	it, err := a.q.GetItem(bg, itemID)
	if err != nil {
		return
	}
	a.bus.publish(change{Topic: "requests", ItemID: itemID, Alert: &alert{Kind: kind, Title: it.Title}})
	a.bus.publish(change{Topic: "items", ItemID: itemID})
}

// endRun encerra a execução uma única vez, avança o fluxo dela e deixa um aviso quando o usuário precisa agir.
func (a *App) endRun(ctx context.Context, run db.Run, state db.RunsState, cost *float64, errText string) error {
	var ended bool
	var notice *flowNotice
	err := a.tx(ctx, func(q *db.Queries) error {
		var e *string
		if errText != "" {
			e = &errText
		}
		n, err := q.EndRun(ctx, db.EndRunParams{State: state, CostUsd: cost, Error: e, ID: run.ID})
		if err != nil || n == 0 {
			return err
		}
		ended = true
		if err := q.CancelRunRequests(ctx, &run.ID); err != nil {
			return err
		}
		if err := logEvent(ctx, q, actor{db.EventsActorTypeAgent, agentName(run)}, run.ProjectID, &run.ItemID, "run_"+string(state), fiber.Map{"error": errText}); err != nil {
			return err
		}
		if run.FlowID != nil {
			if notice, err = advanceFlow(ctx, q, run, state, errText); err != nil {
				return err
			}
		} else if state == db.RunsStateFailed {
			notice = &flowNotice{db.RequestsKindFailure, fiber.Map{"error": errText}}
		} else if state == db.RunsStateDone {
			notice = &flowNotice{db.RequestsKindFinished, fiber.Map{}}
		}
		if notice == nil {
			return nil
		}
		return createNotice(ctx, q, run.ItemID, &run.ID, notice)
	})
	if err != nil || !ended {
		return err
	}
	if notice != nil {
		a.announce(run.ItemID, string(notice.kind))
		return nil
	}
	a.bus.publish(change{Topic: "requests", ItemID: run.ItemID})
	a.bus.publish(change{Topic: "items", ItemID: run.ItemID})
	return nil
}

func (a *App) listMessages(c fiber.Ctx) error {
	ms, err := a.q.ListMessages(c.Context(), db.ListMessagesParams{ItemID: fiber.Params[int64](c, "id"), ID: fiber.Query[int64](c, "after")})
	if err != nil {
		return err
	}
	return c.JSON(ms)
}

func (a *App) sendMessage(c fiber.Ctx) error {
	in, err := body[struct{ Text, Profile string }](c)
	if err != nil {
		return err
	}
	if in.Text = strings.TrimSpace(in.Text); in.Text == "" {
		return bad("escreva uma mensagem")
	}
	a.hub.dispatch.Lock()
	defer a.hub.dispatch.Unlock()
	if run, err := a.q.ActiveRunOnItem(c.Context(), fiber.Params[int64](c, "id")); err == nil {
		if err := a.say(c.Context(), run, user(c).Username, in.Text); err != nil {
			return err
		}
		return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"runId": run.ID})
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	run, err := a.launch(c.Context(), launch{
		itemID: fiber.Params[int64](c, "id"), role: db.RunsRoleChat, profile: in.Profile, prompt: in.Text,
		who: userActor(c), message: in.Text, messageRole: db.MessagesRoleUser,
	})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"runId": run.ID})
}

// say entrega uma mensagem ao agente que já está trabalhando, sem interromper.
func (a *App) say(ctx context.Context, run db.Run, username, text string) error {
	rc := a.hub.get(run.RunnerID)
	if rc == nil {
		return errRunnerOffline
	}
	err := a.tx(ctx, func(q *db.Queries) error {
		if _, err := q.CreateMessage(ctx, db.CreateMessageParams{ExtID: uuid.NewString(), ItemID: run.ItemID, RunID: &run.ID, Role: db.MessagesRoleUser, Body: text, Actor: username}); err != nil {
			return err
		}
		if run.FlowID == nil {
			return nil
		}
		// As próximas etapas começam do zero e precisam conhecer o que foi combinado aqui.
		f, err := q.LockFlow(ctx, *run.FlowID)
		if err != nil {
			return err
		}
		f.Guidance = strings.TrimSpace(f.Guidance + "\n\nDurante a etapa de " + strings.ToLower(stageNames[f.Stage]) + ", o usuário disse:\n" + text)
		return saveFlow(ctx, q, f)
	})
	if err != nil {
		return err
	}
	a.bus.publish(change{Topic: "messages", ItemID: run.ItemID})
	if rc.send(fiber.Map{"t": "say", "runId": run.ID, "text": text}) != nil {
		return conflict("a mensagem ficou registrada, mas o runner desconectou antes de recebê-la")
	}
	return nil
}

// redeliver trata a mensagem que chegou quando o agente já tinha terminado: abre um novo turno com ela.
// Em um fluxo, ela já está na orientação das próximas etapas.
func (a *App) redeliver(run db.Run, text string) {
	if run.FlowID != nil {
		return
	}
	a.hub.dispatch.Lock()
	defer a.hub.dispatch.Unlock()
	if _, err := a.launch(bg, launch{itemID: run.ItemID, role: db.RunsRoleChat, profile: run.Profile, prompt: text, who: system, message: "Continuando com a sua última mensagem", messageRole: db.MessagesRoleSystem}); err != nil {
		log.Printf("mensagem tardia na tarefa %d: %v", run.ItemID, err)
	}
}

// errRunnerOffline é separado dos outros conflitos porque um fluxo pode esperar o runner voltar.
var errRunnerOffline = conflict("o runner do projeto está desconectado")

// launch descreve uma execução: uma mensagem do usuário ou uma etapa de fluxo.
type launch struct {
	itemID      int64
	role        db.RunsRole
	profile     string
	prompt      string
	flow        *db.Flow // nil na conversa
	who         actor
	message     string // o que aparece na conversa
	messageRole db.MessagesRole
}

// sessionRoles diz de quais papéis a execução continua a sessão. Testador e revisor sempre
// começam do zero, para não herdar as suposições de quem desenvolveu.
func (l launch) sessionRoles() []db.RunsRole {
	switch {
	case l.role == db.RunsRoleChat || l.role == db.RunsRoleDevelop:
		return []db.RunsRole{db.RunsRoleChat, db.RunsRoleDevelop}
	case l.role == db.RunsRolePlan && l.flow.Feedback != "":
		return []db.RunsRole{db.RunsRolePlan}
	}
	return nil
}

// launch grava a execução e a envia ao runner. Quem chama precisa segurar hub.dispatch.
func (a *App) launch(ctx context.Context, l launch) (db.Run, error) {
	run := db.Run{ID: uuid.NewString(), ItemID: l.itemID, Profile: l.profile, Role: l.role}
	if l.flow != nil {
		run.FlowID = &l.flow.ID
	}
	var it db.Item
	var pr db.Project
	var rc *runnerConn
	var branch string
	var vars []runVariable
	err := a.tx(ctx, func(q *db.Queries) error {
		var err error
		if it, err = q.GetItem(ctx, l.itemID); err != nil {
			return err
		}
		if pr, err = q.LockProject(ctx, it.ProjectID); err != nil {
			return err
		}
		if rc, err = a.runnerFor(pr, l.profile); err != nil {
			return err
		}
		if l.flow == nil {
			if err := flowBusy(ctx, q, it.ID); err != nil {
				return err
			}
		}
		if err := a.checkFree(ctx, q, pr, it); err != nil {
			return err
		}
		if vars, err = a.variablesFor(ctx, q, pr.ID); err != nil {
			return err
		}
		if pr.BaseBranch != "" {
			if branch, err = itemBranch(ctx, q, it); err != nil {
				return err
			}
		}
		run.ProjectID, run.RunnerID = pr.ID, *pr.RunnerID
		if roles := l.sessionRoles(); roles != nil {
			last, err := q.LastSessionRun(ctx, db.LastSessionRunParams{ItemID: it.ID, RunnerID: run.RunnerID, Roles: roles})
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			run.SdkSessionID = last.SdkSessionID
		}
		return recordLaunch(ctx, q, l, run, it)
	})
	if err != nil {
		return run, err
	}
	for _, t := range []string{"messages", "items", "requests"} {
		a.bus.publish(change{Topic: t, ItemID: it.ID})
	}
	resume := ""
	if run.SdkSessionID != nil {
		resume = *run.SdkSessionID
	}
	var sandbox any
	if pr.Sandbox {
		sandbox = fiber.Map{"image": pr.SandboxImage, "autoApprove": pr.SandboxAutoApprove}
	}
	err = rc.send(fiber.Map{
		"t": "run", "runId": run.ID, "role": run.Role, "prompt": l.prompt, "profile": run.Profile, "resume": resume,
		"cwd": pr.RepoPath, "branch": branch, "base": pr.BaseBranch, "testCommand": pr.TestCommand, "setupCommand": pr.SetupCommand,
		"sandbox":     sandbox,
		"vars":        vars,
		"acceptEdits": l.flow != nil && l.flow.AcceptEdits && run.Role == db.RunsRoleDevelop,
		"item":        fiber.Map{"id": it.ID, "title": it.Title, "description": it.Description, "type": it.Type}, "project": pr.Name,
	})
	if err != nil {
		if err := a.endRun(bg, run, db.RunsStateFailed, nil, "não foi possível falar com o runner"); err != nil {
			return run, err
		}
		return run, conflict("não foi possível falar com o runner")
	}
	return run, nil
}

func (a *App) runnerFor(p db.Project, profile string) (*runnerConn, error) {
	switch {
	case p.Archived:
		return nil, conflict("o projeto está arquivado")
	case p.RunnerID == nil || p.RepoPath == "":
		return nil, conflict("configure o runner e o caminho do repositório do projeto")
	}
	rc := a.hub.get(*p.RunnerID)
	if rc == nil {
		return nil, errRunnerOffline
	}
	if !slices.Contains(rc.profiles, profile) {
		return nil, conflict("o runner não oferece esse perfil de IA")
	}
	return rc, nil
}

// checkFree garante que dois agentes nunca mexam no mesmo diretório.
func (a *App) checkFree(ctx context.Context, q *db.Queries, p db.Project, it db.Item) error {
	if _, busy := a.delivering.Load(it.ID); busy {
		return conflict("espere o envio terminar")
	}
	if _, err := q.ActiveRunOnItem(ctx, it.ID); err == nil {
		return conflict("o agente ainda está trabalhando nesta tarefa")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if p.BaseBranch != "" {
		return nil // cada tarefa tem o próprio diretório
	}
	if _, err := q.ActiveRunInProject(ctx, p.ID); err == nil {
		return conflict("já há um agente trabalhando neste projeto; defina o branch base para trabalhar em paralelo")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}

func recordLaunch(ctx context.Context, q *db.Queries, l launch, run db.Run, it db.Item) error {
	if err := q.CreateRun(ctx, db.CreateRunParams{ID: run.ID, ItemID: it.ID, ProjectID: run.ProjectID, RunnerID: run.RunnerID, Profile: run.Profile, SdkSessionID: run.SdkSessionID, FlowID: run.FlowID, Role: run.Role}); err != nil {
		return err
	}
	if _, err := q.CreateMessage(ctx, db.CreateMessageParams{ExtID: uuid.NewString(), ItemID: it.ID, RunID: &run.ID, Role: l.messageRole, Body: l.message, Actor: l.who.name}); err != nil {
		return err
	}
	if err := q.DismissItemNotices(ctx, it.ID); err != nil {
		return err
	}
	if err := logEvent(ctx, q, l.who, run.ProjectID, &it.ID, "run_started", fiber.Map{"profile": run.Profile, "role": run.Role}); err != nil {
		return err
	}
	if it.Status == db.ItemsStatusBacklog || it.Status == db.ItemsStatusTodo {
		st := db.ItemsStatusInProgress
		return patchItemTx(ctx, q, system, it.ID, itemPatch{Status: &st})
	}
	return nil
}

func (a *App) stopRun(c fiber.Ctx) error {
	run, err := a.q.LastRun(c.Context(), fiber.Params[int64](c, "id"))
	if err != nil {
		return err
	}
	if run.State != db.RunsStateRunning {
		return conflict("não há agente trabalhando nesta tarefa")
	}
	if rc := a.hub.get(run.RunnerID); rc != nil && rc.send(fiber.Map{"t": "stop", "runId": run.ID}) == nil {
		return c.SendStatus(fiber.StatusAccepted) // termina quando o runner confirmar
	}
	// Runner fora: encerra aqui, e ele recebe o stop ao reconectar.
	if err := a.endRun(c.Context(), run, db.RunsStateStopped, nil, ""); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusAccepted)
}
