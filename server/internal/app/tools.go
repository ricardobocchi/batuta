package app

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"batuta/internal/db"
)

// runnerTool atende as ferramentas do quadro usadas pelo agente, restritas ao projeto da execução.
func (a *App) runnerTool(c fiber.Ctx) error {
	in, err := body[struct {
		itemPatch
		RunID   string `json:"runId"`
		TaskID  int64  `json:"taskId"`
		Body    string `json:"body"`
		Number  int64  `json:"number"`
		Verdict string `json:"verdict"`
	}](c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	run, err := a.q.GetRun(ctx, in.RunID)
	if err != nil {
		return err
	}
	if run.RunnerID != runner(c).ID || run.State != db.RunsStateRunning {
		return fiber.NewError(fiber.StatusForbidden, "execução inválida")
	}
	if in.TaskID == 0 {
		in.TaskID = run.ItemID
	}
	it, err := a.q.GetItem(ctx, in.TaskID)
	if err != nil {
		return err
	}
	if it.ProjectID != run.ProjectID {
		return fiber.NewError(fiber.StatusForbidden, "a tarefa é de outro projeto")
	}
	if in.Status != nil && *in.Status == db.ItemsStatusDone {
		return bad("concluir a tarefa é decisão do usuário; use review")
	}
	in.Position = nil
	who := actor{db.EventsActorTypeAgent, agentName(run)}
	switch c.Params("name") {
	case "list_tasks":
		items, err := a.queryItems(ctx, "i.project_id = ? AND i.status <> 'done' ORDER BY i.position, i.id LIMIT 200", run.ProjectID)
		if err != nil {
			return err
		}
		return c.JSON(items)
	case "get_task":
		ds, err := a.q.ListDecisions(ctx, it.ID)
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"task": it, "decisions": ds})
	case "get_issue", "get_pull_request":
		return a.forgeTool(c, it, in.Number)
	case "submit_result":
		return a.submitResult(c, run, in.Verdict, in.Body)
	case "create_task":
		id, err := a.newItem(ctx, who, run.ProjectID, in.itemPatch)
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"id": id})
	case "update_task":
		if err := a.updateItem(ctx, who, it.ID, in.itemPatch); err != nil {
			return err
		}
		return c.JSON(fiber.Map{"ok": true})
	case "record_decision":
		if in.Title == nil || strings.TrimSpace(*in.Title) == "" {
			return bad("informe o título")
		}
		err := a.tx(ctx, func(q *db.Queries) error {
			if err := q.CreateDecision(ctx, db.CreateDecisionParams{ItemID: it.ID, Title: *in.Title, Body: in.Body, Actor: who.name}); err != nil {
				return err
			}
			return logEvent(ctx, q, who, run.ProjectID, &it.ID, "decision", fiber.Map{"title": *in.Title})
		})
		if err != nil {
			return err
		}
		a.bus.publish(change{Topic: "items", ItemID: it.ID})
		return c.JSON(fiber.Map{"ok": true})
	}
	return fiber.ErrNotFound
}

// forgeTool dá ao agente leitura das issues e PRs do repositório do projeto. O token fica no servidor.
func (a *App) forgeTool(c fiber.Ctx, it db.Item, number int64) error {
	ctx := c.Context()
	p, err := a.q.GetProject(ctx, it.ProjectID)
	if err != nil {
		return err
	}
	f, err := a.forgeOf(p)
	if err != nil {
		return err
	}
	isPull := c.Params("name") == "get_pull_request"
	if number == 0 {
		linked := it.IssueNumber
		if isPull {
			linked = it.PrNumber
		}
		if linked == nil {
			return bad("a tarefa não tem esse vínculo; informe o número")
		}
		number = *linked
	}
	out := fiber.Map{}
	if isPull {
		if out["pullRequest"], err = f.Pull(ctx, p.Repo, number); err != nil {
			return forgeError(err)
		}
		if out["reviews"], err = f.Reviews(ctx, p.Repo, number); err != nil {
			return forgeError(err)
		}
	} else if out["issue"], err = f.Issue(ctx, p.Repo, number); err != nil {
		return forgeError(err)
	}
	if out["comments"], err = f.Comments(ctx, p.Repo, number); err != nil {
		return forgeError(err)
	}
	return c.JSON(out)
}
