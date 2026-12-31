package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"batuta/internal/db"
	"batuta/internal/forge"
)

const maxProposals = 10

var actionOutcome = map[db.AssistantActionsState]string{
	db.AssistantActionsStateDone: "feita", db.AssistantActionsStateFailed: "falhou", db.AssistantActionsStateDenied: "recusada pelo usuário",
	db.AssistantActionsStateCancelled: "cancelada, porque uma anterior não foi feita",
}

// action é algo que o assistente pode propor. check valida e normaliza os argumentos: o que o
// usuário vê na confirmação é exatamente o que run recebe.
type action struct {
	check func(a *App, ctx context.Context, turn db.AssistantTurn, raw json.RawMessage) (any, error)
	run   func(a *App, ctx context.Context, turn db.AssistantTurn, who actor, raw json.RawMessage) (string, error)
}

func define[T any](check func(*App, context.Context, db.AssistantTurn, *T) error, run func(*App, context.Context, db.AssistantTurn, actor, T) (string, error)) *action {
	return &action{
		check: func(a *App, ctx context.Context, turn db.AssistantTurn, raw json.RawMessage) (any, error) {
			in, err := decode[T](raw)
			if err != nil {
				return nil, err
			}
			return in, check(a, ctx, turn, &in)
		},
		run: func(a *App, ctx context.Context, turn db.AssistantTurn, who actor, raw json.RawMessage) (string, error) {
			in, err := decode[T](raw)
			if err != nil {
				return "", err
			}
			return run(a, ctx, turn, who, in)
		},
	}
}

var actions map[db.AssistantActionsKind]*action

func init() { // aqui, e não na declaração, porque as ações usam o próprio App
	actions = map[db.AssistantActionsKind]*action{
		db.AssistantActionsKindCreateRepository: define(checkCreateRepo, runCreateRepo),
		db.AssistantActionsKindCloneRepository:  define(checkClone, runClone),
		db.AssistantActionsKindSaveProject:      define(checkProject, runProject),
		db.AssistantActionsKindStartFlow:        define(checkFlow, runFlow),
	}
}

func (a *App) propose(c fiber.Ctx, turn db.AssistantTurn, kind db.AssistantActionsKind, raw json.RawMessage) error {
	ctx := c.Context()
	in, err := actions[kind].check(a, ctx, turn, raw)
	if err != nil {
		return err
	}
	n, err := a.q.CountPendingActions(ctx, turn.UserID)
	if err != nil {
		return err
	}
	if n >= maxProposals {
		return conflict("há propostas demais esperando o usuário")
	}
	args, err := json.Marshal(in)
	if err != nil {
		return err
	}
	if _, err := a.q.CreateAction(ctx, db.CreateActionParams{TurnID: turn.ID, Kind: kind, Args: args}); err != nil {
		return err
	}
	a.assistantChanged()
	return c.JSON(fiber.Map{"state": "aguardando confirmação do usuário; nada foi feito ainda", "args": in})
}

// answerAction aprova ou recusa uma proposta. As de um mesmo turno seguem a ordem, porque uma depende da outra.
func (a *App) answerAction(c fiber.Ctx) error {
	in, err := body[struct {
		Approve bool
		Message string
	}](c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	var ac db.AssistantAction
	err = a.tx(ctx, func(q *db.Queries) error {
		var err error
		if ac, err = q.LockAction(ctx, db.LockActionParams{ID: fiber.Params[int64](c, "id"), UserID: user(c).ID}); err != nil {
			return err
		}
		if ac.State != db.AssistantActionsStateOpen {
			return conflict("esta proposta já foi respondida")
		}
		if n, err := q.EarlierPendingActions(ctx, db.EarlierPendingActionsParams{TurnID: ac.TurnID, ID: ac.ID}); err != nil {
			return err
		} else if n > 0 {
			return conflict("responda às propostas anteriores primeiro")
		}
		if in.Approve {
			return q.SetActionState(ctx, db.SetActionStateParams{State: db.AssistantActionsStateRunning, ID: ac.ID})
		}
		return finishAction(ctx, q, ac, db.AssistantActionsStateDenied, strings.TrimSpace(in.Message))
	})
	if err != nil {
		return err
	}
	a.assistantChanged()
	turn, err := a.q.GetTurn(ctx, ac.TurnID)
	if err != nil {
		return err
	}
	who := userActor(c)
	go func() { // um clone pode demorar minutos; o navegador acompanha pelo SSE
		if in.Approve {
			a.execute(turn, ac, who)
		}
		a.continueAssistant(turn)
	}()
	return c.SendStatus(fiber.StatusAccepted)
}

func (a *App) execute(turn db.AssistantTurn, ac db.AssistantAction, who actor) {
	ctx, cancel := context.WithTimeout(bg, 12*time.Minute)
	defer cancel()
	state := db.AssistantActionsStateDone
	result, err := actions[ac.Kind].run(a, ctx, turn, who, ac.Args)
	if err != nil {
		state = db.AssistantActionsStateFailed
		var fe *fiber.Error
		if errors.As(err, &fe) {
			result = fe.Message
		} else {
			log.Printf("ação %d (%s): %v", ac.ID, ac.Kind, err)
			result = "erro interno"
		}
	}
	if err := a.tx(bg, func(q *db.Queries) error { return finishAction(bg, q, ac, state, result) }); err != nil {
		log.Printf("ação %d: %v", ac.ID, err)
	}
	a.assistantChanged()
}

func finishAction(ctx context.Context, q *db.Queries, ac db.AssistantAction, state db.AssistantActionsState, result string) error {
	if err := q.SetActionState(ctx, db.SetActionStateParams{State: state, Result: result, ID: ac.ID}); err != nil {
		return err
	}
	if state == db.AssistantActionsStateDone {
		return nil
	}
	return q.CancelLaterActions(ctx, db.CancelLaterActionsParams{TurnID: ac.TurnID, ID: ac.ID})
}

// --- Criar repositório

type createRepoArgs struct {
	Forge       db.ProjectsForge `json:"forge"`
	Repo        string           `json:"repo"`
	Private     *bool            `json:"private"`
	Description string           `json:"description"`
}

func (a *App) checkRepo(name db.ProjectsForge, repo string) error {
	if _, err := a.forgeOf(db.Project{Forge: name}); err != nil {
		return bad("serviço de git não configurado")
	}
	if !forge.ValidRepo(repo) {
		return bad("informe o repositório como dono/nome")
	}
	return nil
}

func checkCreateRepo(a *App, _ context.Context, _ db.AssistantTurn, in *createRepoArgs) error {
	if in.Private == nil { // público só se for pedido, e a confirmação mostra
		private := true
		in.Private = &private
	}
	return a.checkRepo(in.Forge, in.Repo)
}

func runCreateRepo(a *App, ctx context.Context, _ db.AssistantTurn, _ actor, in createRepoArgs) (string, error) {
	r, err := a.forges[in.Forge].CreateRepo(ctx, in.Repo, *in.Private, in.Description)
	if err != nil {
		return "", forgeError(err)
	}
	return fmt.Sprintf("Repositório %s criado com o branch %s: %s", r.FullName, r.DefaultBranch, r.HTMLURL), nil
}

// --- Clonar

type cloneArgs struct {
	Forge    db.ProjectsForge `json:"forge"`
	Repo     string           `json:"repo"`
	Path     string           `json:"path"`
	Protocol string           `json:"protocol"`
}

func checkClone(a *App, _ context.Context, _ db.AssistantTurn, in *cloneArgs) error {
	if in.Protocol == "" {
		in.Protocol = "ssh"
	}
	if in.Protocol != "ssh" && in.Protocol != "https" {
		return bad("o protocolo deve ser ssh ou https")
	}
	if !filepath.IsAbs(in.Path) {
		return bad("o caminho deve ser absoluto")
	}
	in.Path = filepath.Clean(in.Path)
	return a.checkRepo(in.Forge, in.Repo)
}

func runClone(a *App, ctx context.Context, turn db.AssistantTurn, _ actor, in cloneArgs) (string, error) {
	// O endereço vem do serviço configurado, nunca do assistente.
	r, err := a.forges[in.Forge].Repository(ctx, in.Repo)
	if err != nil {
		return "", forgeError(err)
	}
	url := r.SSHURL
	if in.Protocol == "https" {
		url = r.CloneURL
	}
	if _, err := a.git(ctx, db.Project{RunnerID: &turn.RunnerID, RepoPath: in.Path}, "", "clone", fiber.Map{"url": url}, 11*time.Minute); err != nil {
		return "", err
	}
	return "Clonado em " + in.Path, nil
}

// --- Criar ou alterar projeto

type projectArgs struct {
	ProjectID          int64             `json:"projectId,omitempty"`
	Name               *string           `json:"name,omitempty"`
	Description        *string           `json:"description,omitempty"`
	RunnerID           *int64            `json:"runnerId,omitempty"`
	RepoPath           *string           `json:"repoPath,omitempty"`
	Forge              *db.ProjectsForge `json:"forge,omitempty"`
	Repo               *string           `json:"repo,omitempty"`
	BaseBranch         *string           `json:"baseBranch,omitempty"`
	ImportIssues       *bool             `json:"importIssues,omitempty"`
	SetupCommand       *string           `json:"setupCommand,omitempty"`
	TestCommand        *string           `json:"testCommand,omitempty"`
	Archived           *bool             `json:"archived,omitempty"`
	Sandbox            *bool             `json:"sandbox,omitempty"`
	SandboxImage       *string           `json:"sandboxImage,omitempty"`
	SandboxAutoApprove *bool             `json:"sandboxAutoApprove,omitempty"`
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

// merge aplica só o que foi pedido sobre o projeto atual.
func (in projectArgs) merge(ctx context.Context, q *db.Queries) (db.UpdateProjectParams, error) {
	var p db.UpdateProjectParams
	if in.ProjectID != 0 {
		old, err := q.GetProject(ctx, in.ProjectID)
		if err != nil {
			return p, bad("projeto inexistente")
		}
		p = db.UpdateProjectParams{ID: old.ID, Name: old.Name, Description: old.Description, RepoPath: old.RepoPath, RunnerID: old.RunnerID, Archived: old.Archived, Forge: old.Forge, Repo: old.Repo, BaseBranch: old.BaseBranch, ImportIssues: old.ImportIssues, TestCommand: old.TestCommand, SetupCommand: old.SetupCommand, Sandbox: old.Sandbox, SandboxImage: old.SandboxImage, SandboxAutoApprove: old.SandboxAutoApprove}
	}
	set(&p.Name, in.Name)
	set(&p.Description, in.Description)
	set(&p.RepoPath, in.RepoPath)
	set(&p.Forge, in.Forge)
	set(&p.Repo, in.Repo)
	set(&p.BaseBranch, in.BaseBranch)
	set(&p.ImportIssues, in.ImportIssues)
	set(&p.TestCommand, in.TestCommand)
	set(&p.SetupCommand, in.SetupCommand)
	set(&p.Archived, in.Archived)
	set(&p.Sandbox, in.Sandbox)
	set(&p.SandboxImage, in.SandboxImage)
	set(&p.SandboxAutoApprove, in.SandboxAutoApprove)
	if in.RunnerID != nil {
		p.RunnerID = in.RunnerID
	}
	return p, nil
}

func checkProject(a *App, ctx context.Context, turn db.AssistantTurn, in *projectArgs) error {
	if in.ProjectID == 0 {
		if in.RunnerID == nil {
			in.RunnerID = &turn.RunnerID
		}
		if in.ImportIssues == nil {
			no := false
			in.ImportIssues = &no
		}
	}
	p, err := in.merge(ctx, a.q)
	if err != nil {
		return err
	}
	return checkProjectFields(&p)
}

func runProject(a *App, ctx context.Context, _ db.AssistantTurn, who actor, in projectArgs) (string, error) {
	p, err := in.merge(ctx, a.q)
	if err != nil {
		return "", err
	}
	id, err := a.storeProject(ctx, who, p)
	if err != nil {
		return "", publicError(err)
	}
	return fmt.Sprintf("Projeto %q gravado com id %d", p.Name, id), nil
}

// --- Iniciar fluxo

type flowArgs struct {
	TaskID      int64           `json:"taskId"`
	Title       string          `json:"title"` // só para a confirmação
	Skip        []db.FlowsStage `json:"skip"`
	Guidance    string          `json:"guidance"`
	AcceptEdits bool            `json:"acceptEdits"`
}

func checkFlow(a *App, ctx context.Context, _ db.AssistantTurn, in *flowArgs) error {
	it, err := a.q.GetItem(ctx, in.TaskID)
	if err != nil {
		return err
	}
	in.Title = it.Title
	if in.Skip == nil {
		in.Skip = []db.FlowsStage{}
	}
	for _, s := range in.Skip {
		if s == db.FlowsStageDevelop || !slices.Contains(stageOrder, s) {
			return bad("só plan, test e review podem ser pulados")
		}
	}
	return nil
}

func runFlow(a *App, ctx context.Context, turn db.AssistantTurn, who actor, in flowArgs) (string, error) {
	stages := flowStages{}
	for _, s := range stageOrder {
		if !slices.Contains(in.Skip, s) {
			stages[s] = turn.Profile
		}
	}
	if _, err := a.beginFlow(ctx, who, in.TaskID, stages, in.AcceptEdits, in.Guidance); err != nil {
		return "", publicError(err)
	}
	return fmt.Sprintf("Fluxo iniciado na tarefa #%d", in.TaskID), nil
}
