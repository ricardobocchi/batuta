package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/gofiber/fiber/v3"

	"batuta/internal/db"
	"batuta/internal/forge"
)

type actor struct {
	kind db.EventsActorType
	name string
}

func userActor(c fiber.Ctx) actor { return actor{db.EventsActorTypeUser, user(c).Username} }

var system = actor{db.EventsActorTypeSystem, "sistema"}

func logEvent(ctx context.Context, q *db.Queries, who actor, project int64, item *int64, kind string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return q.CreateEvent(ctx, db.CreateEventParams{ProjectID: project, ItemID: item, ActorType: who.kind, Actor: who.name, Kind: kind, Data: b})
}

func (a *App) listProjects(c fiber.Ctx) error {
	ps, err := a.q.ListProjects(c.Context())
	if err != nil {
		return err
	}
	type out struct {
		db.Project
		Sync *syncStatus `json:"sync"`
	}
	res := make([]out, len(ps))
	for i, p := range ps {
		res[i] = out{p, a.sync.get(p.ID)}
	}
	return c.JSON(res)
}

// branchPattern impede que o nome vire uma opção ou expressão do git.
var branchPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/-]*$`)

func (a *App) saveProject(c fiber.Ctx) error {
	in, err := body[db.UpdateProjectParams](c)
	if err != nil {
		return err
	}
	in.ID = fiber.Params[int64](c, "id")
	id, err := a.storeProject(c.Context(), userActor(c), in)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"id": id})
}

// imagePattern não deixa a imagem começar com "-", que o Docker leria como opção.
var imagePattern = regexp.MustCompile(`^[a-z0-9][a-zA-Z0-9._:/@-]{0,254}$`)

// checkProjectFields valida e normaliza o que não depende do banco.
func checkProjectFields(in *db.UpdateProjectParams) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return bad("informe o nome do projeto")
	}
	if in.RepoPath != "" && !filepath.IsAbs(in.RepoPath) {
		return bad("o caminho do repositório deve ser absoluto")
	}
	switch in.Forge {
	case "", db.ProjectsForgeNone:
		in.Forge, in.Repo = db.ProjectsForgeNone, ""
	case db.ProjectsForgeForgejo, db.ProjectsForgeGithub:
	default:
		return bad("serviço de git inválido")
	}
	linked := in.Forge != db.ProjectsForgeNone
	if linked && !forge.ValidRepo(in.Repo) {
		return bad("informe o repositório como dono/nome")
	}
	if in.BaseBranch != "" && !branchPattern.MatchString(in.BaseBranch) {
		return bad("branch base inválido")
	}
	if linked && in.BaseBranch == "" {
		return bad("informe o branch base, que recebe os PRs")
	}
	if in.Sandbox && in.BaseBranch == "" {
		return bad("o isolamento em container exige um branch base")
	}
	if in.SandboxImage != "" && !imagePattern.MatchString(in.SandboxImage) {
		return bad("nome de imagem inválido")
	}
	if !in.Sandbox { // sem container, aprovar tudo sozinho atingiria a máquina
		in.SandboxAutoApprove = false
	}
	return nil
}

func (a *App) storeProject(ctx context.Context, who actor, in db.UpdateProjectParams) (int64, error) {
	if err := checkProjectFields(&in); err != nil {
		return 0, err
	}
	err := a.tx(ctx, func(q *db.Queries) error {
		if in.ID == 0 {
			id, err := q.CreateProject(ctx, db.CreateProjectParams{Name: in.Name, Description: in.Description, RepoPath: in.RepoPath, RunnerID: in.RunnerID, Forge: in.Forge, Repo: in.Repo, BaseBranch: in.BaseBranch, ImportIssues: in.ImportIssues, TestCommand: in.TestCommand, SetupCommand: in.SetupCommand, Sandbox: in.Sandbox, SandboxImage: in.SandboxImage, SandboxAutoApprove: in.SandboxAutoApprove})
			if err != nil {
				return err
			}
			in.ID = id
			return logEvent(ctx, q, who, id, nil, "project_created", fiber.Map{"name": in.Name})
		}
		old, err := q.LockProject(ctx, in.ID)
		if err != nil {
			return err
		}
		if in.Repo != old.Repo || in.Forge != old.Forge {
			n, err := q.CountLinkedItems(ctx, in.ID)
			if err != nil {
				return err
			}
			if n > 0 { // os números de issue e PR passariam a apontar para outro repositório
				return conflict("há tarefas ligadas ao repositório atual; crie outro projeto")
			}
		}
		if err := q.UpdateProject(ctx, in); err != nil {
			return err
		}
		return logEvent(ctx, q, who, in.ID, nil, "project_updated", fiber.Map{"before": old})
	})
	if err == nil {
		a.bus.publish(change{Topic: "projects"})
	}
	return in.ID, err
}

type boardItem struct {
	db.Item
	ProjectName string `json:"projectName"`
	Running     bool   `json:"running"`
	Role        string `json:"role"`      // papel do agente em execução
	FlowState   string `json:"flowState"` // estado do último fluxo
	Waiting     bool   `json:"waiting"`   // pergunta, permissão ou plano em aberto
	Alert       string `json:"alert"`     // failure | finished | comment | ""
}

const boardSelect = `SELECT i.id, i.project_id, i.type, i.title, i.description, i.status, i.priority, i.position, i.created_at, i.updated_at,
 i.issue_number, i.issue_url, i.branch, i.pr_number, i.pr_url, i.pr_state, i.pr_comments,
 p.name,
 COALESCE((SELECT r.role FROM runs r WHERE r.item_id = i.id AND r.state = 'running' LIMIT 1), ''),
 COALESCE((SELECT f.state FROM flows f WHERE f.item_id = i.id ORDER BY f.id DESC LIMIT 1), ''),
 EXISTS(SELECT 1 FROM requests q WHERE q.item_id = i.id AND q.state = 'open' AND q.kind IN ('question','permission','plan')),
 COALESCE((SELECT q.kind FROM requests q WHERE q.item_id = i.id AND q.state = 'open' AND q.kind IN ('failure','finished','comment') ORDER BY q.created_at DESC LIMIT 1), '')
FROM items i JOIN projects p ON p.id = i.project_id WHERE `

func (a *App) queryItems(ctx context.Context, where string, args ...any) ([]boardItem, error) {
	rows, err := a.sql.QueryContext(ctx, boardSelect+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []boardItem{}
	for rows.Next() {
		var b boardItem
		if err := rows.Scan(&b.ID, &b.ProjectID, &b.Type, &b.Title, &b.Description, &b.Status, &b.Priority, &b.Position, &b.CreatedAt, &b.UpdatedAt,
			&b.IssueNumber, &b.IssueUrl, &b.Branch, &b.PrNumber, &b.PrUrl, &b.PrState, &b.PrComments,
			&b.ProjectName, &b.Role, &b.FlowState, &b.Waiting, &b.Alert); err != nil {
			return nil, err
		}
		b.Running = b.Role != ""
		out = append(out, b)
	}
	return out, rows.Err()
}

// searchTerms vira uma busca por prefixo em modo booleano, sem os operadores do MySQL.
func searchTerms(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	for i, w := range words {
		words[i] = "+" + w + "*"
	}
	return strings.Join(words, " ")
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

type itemFilter struct {
	Project  int64  `json:"projectId"`
	Type     string `json:"-"`
	Priority string `json:"-"`
	Status   string `json:"-"`
	Query    string `json:"query"`
}

func (a *App) listItems(c fiber.Ctx) error {
	items, err := a.searchItems(c.Context(), itemFilter{fiber.Query[int64](c, "project"), c.Query("type"), c.Query("priority"), c.Query("status"), c.Query("q")})
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) searchItems(ctx context.Context, f itemFilter) ([]boardItem, error) {
	where, args := []string{"NOT p.archived"}, []any{}
	if f.Project != 0 {
		where[0] = "i.project_id = ?"
		args = append(args, f.Project)
	}
	for _, x := range [][2]string{{"type", f.Type}, {"priority", f.Priority}, {"status", f.Status}} {
		if x[1] != "" {
			where = append(where, "i."+x[0]+" = ?")
			args = append(args, x[1])
		}
	}
	if s := strings.TrimSpace(f.Query); s != "" {
		// O LIKE cobre termos que o índice ignora (curtos ou stopwords).
		like := "%" + likeEscaper.Replace(s) + "%"
		cond := "i.title LIKE ? OR i.description LIKE ?"
		args = append(args, like, like)
		if t := searchTerms(s); t != "" {
			cond += " OR MATCH(i.title, i.description) AGAINST (? IN BOOLEAN MODE)"
			args = append(args, t)
		}
		where = append(where, "("+cond+")")
	}
	return a.queryItems(ctx, strings.Join(where, " AND ")+" ORDER BY i.position, i.id", args...)
}

type itemPatch struct {
	Type        *db.ItemsType     `json:"type"`
	Title       *string           `json:"title"`
	Description *string           `json:"description"`
	Status      *db.ItemsStatus   `json:"status"`
	Priority    *db.ItemsPriority `json:"priority"`
	Position    *float64          `json:"position"`
}

func (p itemPatch) apply(it *db.Item) error {
	if p.Type != nil {
		it.Type = *p.Type
	}
	if p.Title != nil {
		it.Title = strings.TrimSpace(*p.Title)
	}
	if p.Description != nil {
		it.Description = *p.Description
	}
	if p.Status != nil {
		it.Status = *p.Status
	}
	if p.Priority != nil {
		it.Priority = *p.Priority
	}
	if p.Position != nil {
		it.Position = *p.Position
	}
	if it.Title == "" || len([]rune(it.Title)) > 200 {
		return bad("o título deve ter de 1 a 200 caracteres")
	}
	switch it.Type {
	case "task", "bug", "feature":
	default:
		return bad("tipo inválido")
	}
	switch it.Status {
	case "backlog", "todo", "in_progress", "review", "done":
	default:
		return bad("status inválido")
	}
	switch it.Priority {
	case "low", "medium", "high":
	default:
		return bad("prioridade inválida")
	}
	return nil
}

func (a *App) newItem(ctx context.Context, who actor, project int64, p itemPatch, after ...func(*db.Queries, int64) error) (int64, error) {
	it := db.Item{ProjectID: project, Type: "task", Status: "backlog", Priority: "medium"}
	if err := p.apply(&it); err != nil {
		return 0, err
	}
	var id int64
	err := a.tx(ctx, func(q *db.Queries) error {
		pr, err := q.GetProject(ctx, project)
		if err != nil {
			return bad("projeto inexistente")
		}
		if pr.Archived {
			return conflict("o projeto está arquivado")
		}
		top, err := q.MaxPosition(ctx)
		if err != nil {
			return err
		}
		id, err = q.CreateItem(ctx, db.CreateItemParams{ProjectID: project, Type: it.Type, Title: it.Title, Description: it.Description, Status: it.Status, Priority: it.Priority, Position: top + 1024})
		if err != nil {
			return err
		}
		for _, fn := range after {
			if err := fn(q, id); err != nil {
				return err
			}
		}
		return logEvent(ctx, q, who, project, &id, "created", fiber.Map{"title": it.Title, "type": it.Type, "status": it.Status})
	})
	if err == nil {
		a.bus.publish(change{Topic: "items", ItemID: id})
	}
	return id, err
}

func (a *App) updateItem(ctx context.Context, who actor, id int64, p itemPatch) error {
	err := a.tx(ctx, func(q *db.Queries) error { return patchItemTx(ctx, q, who, id, p) })
	if err == nil {
		a.bus.publish(change{Topic: "items", ItemID: id})
	}
	return err
}

func patchItemTx(ctx context.Context, q *db.Queries, who actor, id int64, p itemPatch) error {
	old, err := q.LockItem(ctx, id)
	if err != nil {
		return err
	}
	it := old
	if err := p.apply(&it); err != nil {
		return err
	}
	if err := q.UpdateItem(ctx, db.UpdateItemParams{Type: it.Type, Title: it.Title, Description: it.Description, Status: it.Status, Priority: it.Priority, Position: it.Position, ID: id}); err != nil {
		return err
	}
	diff := fiber.Map{}
	add := func(name string, a, b any) {
		if a != b {
			diff[name] = []any{a, b}
		}
	}
	add("type", old.Type, it.Type)
	add("title", old.Title, it.Title)
	add("description", old.Description, it.Description)
	add("status", old.Status, it.Status)
	add("priority", old.Priority, it.Priority)
	if len(diff) == 0 { // só reordenação
		return nil
	}
	return logEvent(ctx, q, who, it.ProjectID, &id, "updated", diff)
}

func (a *App) createItem(c fiber.Ctx) error {
	in, err := body[struct {
		itemPatch
		ProjectID int64 `json:"projectId"`
	}](c)
	if err != nil {
		return err
	}
	id, err := a.newItem(c.Context(), userActor(c), in.ProjectID, in.itemPatch)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

func (a *App) patchItem(c fiber.Ctx) error {
	in, err := body[itemPatch](c)
	if err != nil {
		return err
	}
	if err := a.updateItem(c.Context(), userActor(c), fiber.Params[int64](c, "id"), in); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (a *App) getItem(c fiber.Ctx) error {
	ctx, id := c.Context(), fiber.Params[int64](c, "id")
	items, err := a.queryItems(ctx, "i.id = ?", id)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return fiber.NewError(fiber.StatusNotFound, "tarefa não encontrada")
	}
	evs, err := a.q.ListItemEvents(ctx, &id)
	if err != nil {
		return err
	}
	ds, err := a.q.ListDecisions(ctx, id)
	if err != nil {
		return err
	}
	out := fiber.Map{"item": items[0], "events": evs, "decisions": ds, "lastRun": nil, "flow": nil}
	if run, err := a.q.LastRun(ctx, id); err == nil {
		out["lastRun"] = run
	}
	if f, err := a.q.LastFlow(ctx, id); err == nil {
		out["flow"] = f
	}
	return c.JSON(out)
}

func (a *App) listEvents(c fiber.Ctx) error {
	evs, err := a.q.ListEvents(c.Context(), db.ListEventsParams{ProjectID: fiber.Query[int64](c, "project"), BeforeID: fiber.Query[int64](c, "before")})
	if err != nil {
		return err
	}
	return c.JSON(evs)
}
