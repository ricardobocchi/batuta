package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"batuta/internal/db"
)

// O assistente administra o painel pela conversa. Ele consulta e organiza tarefas direto;
// o resto vira uma proposta, que só o servidor executa e só depois da confirmação do usuário.

func (a *App) assistantChanged() { a.bus.publish(change{Topic: "assistant"}) }

func (a *App) getAssistant(c fiber.Ctx) error {
	ctx, me := c.Context(), user(c).ID
	messages, err := a.q.ListTurnMessages(ctx, me)
	if err != nil {
		return err
	}
	actions, err := a.q.ListActions(ctx, me)
	if err != nil {
		return err
	}
	out := fiber.Map{"messages": messages, "actions": actions, "turn": nil}
	if turn, err := a.q.LastTurn(ctx, me); err == nil {
		out["turn"] = turn
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return c.JSON(out)
}

func (a *App) askAssistant(c fiber.Ctx) error {
	in, err := body[struct {
		Text     string
		Profile  string
		RunnerID int64
	}](c)
	if err != nil {
		return err
	}
	if in.Text = strings.TrimSpace(in.Text); in.Text == "" {
		return bad("escreva uma mensagem")
	}
	ctx := c.Context()
	a.hub.dispatch.Lock()
	defer a.hub.dispatch.Unlock()
	last, err := a.q.LastTurn(ctx, user(c).ID)
	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return err
	case err == nil && last.State == db.AssistantTurnsStateRunning:
		err = a.sayToAssistant(ctx, last, in.Text)
	default:
		turn := db.AssistantTurn{UserID: user(c).ID, RunnerID: in.RunnerID, Profile: in.Profile}
		err = a.launchTurn(ctx, turn, user(c).Username, turnInput{text: in.Text})
	}
	if err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusAccepted)
}

// sayToAssistant entrega uma mensagem ao assistente que já está respondendo, sem interromper.
func (a *App) sayToAssistant(ctx context.Context, turn db.AssistantTurn, text string) error {
	rc := a.hub.get(turn.RunnerID)
	if rc == nil {
		return errRunnerOffline
	}
	if err := a.q.CreateTurnMessage(ctx, db.CreateTurnMessageParams{ExtID: uuid.NewString(), TurnID: turn.ID, Role: db.AssistantMessagesRoleUser, Body: text}); err != nil {
		return err
	}
	a.assistantChanged()
	if rc.send(fiber.Map{"t": "say", "runId": turn.ID, "text": text}) != nil {
		return conflict("a mensagem ficou registrada, mas o runner desconectou antes de recebê-la")
	}
	return nil
}

// redeliverToAssistant trata a mensagem que chegou quando a resposta já tinha terminado.
func (a *App) redeliverToAssistant(turn db.AssistantTurn, text string) {
	err := func() error {
		a.hub.dispatch.Lock()
		defer a.hub.dispatch.Unlock()
		last, err := a.q.LastTurn(bg, turn.UserID)
		if err != nil {
			return err // o usuário já começou outra conversa
		}
		if last.State == db.AssistantTurnsStateRunning { // o resultado de uma ação já abriu outro turno
			rc := a.hub.get(last.RunnerID)
			if rc == nil {
				return errRunnerOffline
			}
			return rc.send(fiber.Map{"t": "say", "runId": last.ID, "text": text})
		}
		u, err := a.q.GetUser(bg, turn.UserID)
		if err != nil || u.Disabled {
			return err
		}
		return a.launchTurn(bg, last, u.Username, turnInput{text: text, shown: true})
	}()
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("mensagem tardia ao assistente: %v", err)
	}
}

type turnInput struct {
	text  string // vazio: só os resultados das ações
	shown bool   // a mensagem já está na conversa
}

// launchTurn grava o turno e o envia ao runner. Quem chama precisa segurar hub.dispatch.
// Os resultados de ações que o assistente ainda não conhece vão junto.
func (a *App) launchTurn(ctx context.Context, turn db.AssistantTurn, username string, in turnInput) error {
	rc := a.hub.get(turn.RunnerID)
	if rc == nil {
		return errRunnerOffline
	}
	if !slices.Contains(rc.profiles, turn.Profile) {
		return conflict("o runner não oferece esse perfil de IA")
	}
	turn.ID = uuid.NewString()
	var prompt string
	err := a.tx(ctx, func(q *db.Queries) error {
		if last, err := q.LastTurn(ctx, turn.UserID); err == nil {
			if last.State == db.AssistantTurnsStateRunning {
				return conflict("o assistente ainda está respondendo")
			}
			if last.RunnerID == turn.RunnerID { // a sessão fica na máquina do runner
				turn.SdkSessionID = last.SdkSessionID
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		actions, err := q.ListActions(ctx, turn.UserID)
		if err != nil {
			return err
		}
		var parts, waiting []string
		for _, ac := range actions {
			if ac.State == db.AssistantActionsStateOpen || ac.State == db.AssistantActionsStateRunning {
				waiting = append(waiting, fmt.Sprintf("- %s %s", ac.Kind, ac.Args)) // o resultado vai quando houver
			} else if !ac.Reported {
				parts = append(parts, fmt.Sprintf("- %s %s: %s. %s", ac.Kind, ac.Args, actionOutcome[ac.State], ac.Result))
				if err := q.MarkActionReported(ctx, ac.ID); err != nil {
					return err
				}
			}
		}
		if len(parts) > 0 {
			parts = append([]string{"Resultado das ações que você propôs:"}, parts...)
		}
		if len(waiting) > 0 {
			parts = append(parts, "Propostas ainda sem conclusão no painel (não as repita):")
			parts = append(parts, waiting...)
		}
		if in.text != "" {
			parts = append(parts, in.text)
		}
		prompt = strings.Join(parts, "\n")
		if err := q.CreateTurn(ctx, db.CreateTurnParams{ID: turn.ID, UserID: turn.UserID, RunnerID: turn.RunnerID, Profile: turn.Profile, SdkSessionID: turn.SdkSessionID}); err != nil {
			return err
		}
		if in.text == "" || in.shown {
			return nil
		}
		return q.CreateTurnMessage(ctx, db.CreateTurnMessageParams{ExtID: uuid.NewString(), TurnID: turn.ID, Role: db.AssistantMessagesRoleUser, Body: in.text})
	})
	if err != nil {
		return err
	}
	resume := ""
	if turn.SdkSessionID != nil {
		resume = *turn.SdkSessionID
	}
	if rc.send(fiber.Map{"t": "assistant", "runId": turn.ID, "prompt": prompt, "profile": turn.Profile, "resume": resume, "user": username}) != nil {
		if err := a.endTurn(turn, db.AssistantTurnsStateFailed, nil, "não foi possível falar com o runner"); err != nil {
			return err
		}
	}
	a.assistantChanged()
	return nil
}

func (a *App) endTurn(turn db.AssistantTurn, state db.AssistantTurnsState, cost *float64, errText string) error {
	var e *string
	if errText != "" {
		e = &errText
	}
	_, err := a.q.EndTurn(bg, db.EndTurnParams{State: state, CostUsd: cost, Error: e, ID: turn.ID})
	a.assistantChanged()
	return err
}

// continueAssistant conta ao assistente o que aconteceu com as propostas, quando não falta decidir nenhuma.
func (a *App) continueAssistant(turn db.AssistantTurn) {
	err := func() error {
		a.hub.dispatch.Lock()
		defer a.hub.dispatch.Unlock()
		last, err := a.q.LastTurn(bg, turn.UserID)
		if err != nil || last.State != db.AssistantTurnsStateDone {
			return err // em andamento, ou parado pelo usuário: vai junto com a próxima mensagem
		}
		if n, err := a.q.CountPendingActions(bg, turn.UserID); err != nil || n > 0 {
			return err
		}
		actions, err := a.q.ListActions(bg, turn.UserID)
		if err != nil {
			return err
		}
		// Uma recusa sem explicação não pede resposta.
		if !slices.ContainsFunc(actions, func(ac db.AssistantAction) bool {
			return !ac.Reported && (ac.State == db.AssistantActionsStateDone || ac.State == db.AssistantActionsStateFailed || ac.Result != "")
		}) {
			return nil
		}
		u, err := a.q.GetUser(bg, turn.UserID)
		if err != nil || u.Disabled {
			return err
		}
		return a.launchTurn(bg, last, u.Username, turnInput{})
	}()
	var fe *fiber.Error
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.As(err, &fe) {
		log.Printf("assistente: %v", err)
	}
}

func (a *App) stopAssistant(c fiber.Ctx) error {
	turn, err := a.q.LastTurn(c.Context(), user(c).ID)
	if err != nil {
		return err
	}
	if turn.State != db.AssistantTurnsStateRunning {
		return conflict("o assistente não está trabalhando")
	}
	if rc := a.hub.get(turn.RunnerID); rc != nil && rc.send(fiber.Map{"t": "stop", "runId": turn.ID}) == nil {
		return c.SendStatus(fiber.StatusAccepted)
	}
	if err := a.endTurn(turn, db.AssistantTurnsStateStopped, nil, ""); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusAccepted)
}

// resetAssistant começa uma conversa nova e desiste do que estava proposto.
func (a *App) resetAssistant(c fiber.Ctx) error {
	ctx, me := c.Context(), user(c).ID
	a.hub.dispatch.Lock()
	defer a.hub.dispatch.Unlock()
	if turn, err := a.q.LastTurn(ctx, me); err == nil && turn.State == db.AssistantTurnsStateRunning {
		return conflict("interrompa o assistente antes de começar outra conversa")
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	err := a.tx(ctx, func(q *db.Queries) error {
		if err := q.CancelUserActions(ctx, me); err != nil {
			return err
		}
		return q.ArchiveTurns(ctx, me)
	})
	if err != nil {
		return err
	}
	a.assistantChanged()
	return c.SendStatus(fiber.StatusNoContent)
}

// handleTurn trata as mensagens do runner sobre um turno do assistente.
func (a *App) handleTurn(turn db.AssistantTurn, m inbound) error {
	switch m.T {
	case "message":
		if m.Role != "assistant" && m.Role != "tool" {
			return nil
		}
		err := a.q.CreateTurnMessage(bg, db.CreateTurnMessageParams{ExtID: m.ID, TurnID: turn.ID, Role: db.AssistantMessagesRole(m.Role), Body: m.Body})
		a.assistantChanged()
		return err
	case "unread":
		go a.redeliverToAssistant(turn, m.Body)
	case "session":
		return a.q.SetTurnSession(bg, db.SetTurnSessionParams{SdkSessionID: &m.SessionID, ID: turn.ID})
	case "result":
		state := db.AssistantTurnsState(m.State)
		if state != db.AssistantTurnsStateDone && state != db.AssistantTurnsStateStopped {
			state = db.AssistantTurnsStateFailed
		}
		if err := a.endTurn(turn, state, m.CostUsd, m.Error); err != nil {
			return err
		}
		go a.continueAssistant(turn) // a confirmação pode ter chegado antes do fim do turno
	}
	return nil
}

// assistantTool atende as ferramentas do assistente em nome do usuário da conversa.
func (a *App) assistantTool(c fiber.Ctx) error {
	in, err := body[struct {
		RunID string          `json:"runId"`
		Args  json.RawMessage `json:"args"`
	}](c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	turn, err := a.q.GetTurn(ctx, in.RunID)
	if err != nil {
		return err
	}
	if turn.RunnerID != runner(c).ID || turn.State != db.AssistantTurnsStateRunning {
		return fiber.NewError(fiber.StatusForbidden, "execução inválida")
	}
	u, err := a.q.GetUser(ctx, turn.UserID)
	if err != nil {
		return err
	}
	if u.Disabled {
		return fiber.NewError(fiber.StatusForbidden, "usuário desativado")
	}
	name := c.Params("name")
	if kind := db.AssistantActionsKind(name); actions[kind] != nil {
		return a.propose(c, turn, kind, in.Args)
	}
	out, err := a.assistantRead(ctx, turn, actor{db.EventsActorTypeAgent, "assistente (" + u.Username + ")"}, name, in.Args)
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, bad("argumentos inválidos")
	}
	return v, nil
}

// assistantRead são as ferramentas que não pedem confirmação: consultas e edição de tarefas.
func (a *App) assistantRead(ctx context.Context, turn db.AssistantTurn, who actor, name string, raw json.RawMessage) (any, error) {
	in, err := decode[struct {
		itemPatch
		itemFilter
		TaskID int64            `json:"taskId"`
		Forge  db.ProjectsForge `json:"forge"`
		Status *db.ItemsStatus  `json:"status"`
	}](raw)
	if err != nil {
		return nil, err
	}
	in.itemPatch.Status, in.Position = in.Status, nil
	switch name {
	case "get_overview":
		return a.overview(ctx, turn)
	case "list_tasks":
		if in.Status != nil {
			in.itemFilter.Status = string(*in.Status)
		}
		items, err := a.searchItems(ctx, in.itemFilter)
		if err != nil {
			return nil, err
		}
		return fiber.Map{"total": len(items), "tasks": items[:min(len(items), 100)]}, nil
	case "get_task":
		it, err := a.q.GetItem(ctx, in.TaskID)
		if err != nil {
			return nil, err
		}
		ds, err := a.q.ListDecisions(ctx, it.ID)
		return fiber.Map{"task": it, "decisions": ds}, err
	case "list_pending":
		return a.q.ListOpenRequests(ctx)
	case "list_repositories":
		return a.findRepos(ctx, in.Forge, in.Query)
	case "create_task":
		id, err := a.newItem(ctx, who, in.Project, in.itemPatch)
		return fiber.Map{"id": id}, err
	case "update_task":
		return fiber.Map{"ok": true}, a.updateItem(ctx, who, in.TaskID, in.itemPatch)
	}
	return nil, fiber.ErrNotFound
}

func (a *App) findRepos(ctx context.Context, name db.ProjectsForge, query string) (any, error) {
	f, err := a.forgeOf(db.Project{Forge: name})
	if err != nil {
		return nil, err
	}
	repos, err := f.Repos(ctx)
	if err != nil {
		return nil, forgeError(err)
	}
	query = strings.ToLower(query)
	found := []fiber.Map{}
	for _, r := range repos {
		if strings.Contains(strings.ToLower(r.FullName), query) {
			found = append(found, fiber.Map{"repo": r.FullName, "defaultBranch": r.DefaultBranch})
		}
	}
	return fiber.Map{"total": len(found), "repositories": found[:min(len(found), 100)]}, nil
}

// overview dá ao assistente o que ele precisa para propor nomes, caminhos e ligações corretas.
func (a *App) overview(ctx context.Context, turn db.AssistantTurn) (any, error) {
	projects, err := a.q.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	all, err := a.q.ListRunners(ctx)
	if err != nil {
		return nil, err
	}
	runners := []fiber.Map{}
	for _, r := range all {
		if r.Revoked {
			continue
		}
		m := fiber.Map{"id": r.ID, "name": r.Name, "online": false, "current": r.ID == turn.RunnerID}
		if rc := a.hub.get(r.ID); rc != nil {
			m["online"], m["roots"], m["profiles"] = true, rc.roots, rc.profiles
		}
		runners = append(runners, m)
	}
	forges := []db.ProjectsForge{}
	for name := range a.forges {
		forges = append(forges, name)
	}
	stored, err := a.q.ListVariables(ctx)
	if err != nil {
		return nil, err
	}
	variables := []fiber.Map{} // só os nomes: o assistente não precisa dos valores
	for _, v := range stored {
		variables = append(variables, fiber.Map{"name": v.Name, "projectId": v.ProjectID, "secret": v.Secret, "description": v.Description})
	}
	return fiber.Map{"projects": projects, "runners": runners, "forges": forges, "variables": variables}, nil
}
