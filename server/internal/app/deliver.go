package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"batuta/internal/db"
	"batuta/internal/forge"
)

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// branchName: um branch novo a cada PR encerrado, para não reaproveitar um já integrado.
func branchName(it db.Item) string {
	plain, _, err := transform.String(transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC), it.Title)
	if err != nil {
		plain = it.Title
	}
	slug := nonSlug.ReplaceAllString(strings.ToLower(plain), "-")
	if len(slug) > 40 {
		slug = slug[:40]
	}
	name := strings.Trim(fmt.Sprintf("batuta/%d-%s", it.ID, strings.Trim(slug, "-")), "-")
	if it.PrNumber != nil {
		name += fmt.Sprintf("-apos-pr-%d", *it.PrNumber)
	}
	return name
}

// itemBranch devolve o branch da tarefa, criando o nome quando ainda não há um em uso.
func itemBranch(ctx context.Context, q *db.Queries, it db.Item) (string, error) {
	finished := it.PrState == db.ItemsPrStateMerged || it.PrState == db.ItemsPrStateClosed
	if next := branchName(it); it.Branch == "" || (finished && it.Branch != next) {
		return next, q.SetItemBranch(ctx, db.SetItemBranchParams{Branch: next, ID: it.ID})
	}
	return it.Branch, nil
}

type gitResult struct {
	Data  json.RawMessage `json:"data"`
	Error string          `json:"error"`
}

// git executa uma operação de git no runner do projeto e espera o resultado.
func (a *App) git(ctx context.Context, p db.Project, branch, op string, args fiber.Map, timeout time.Duration) (json.RawMessage, error) {
	if p.RunnerID == nil {
		return nil, conflict("configure o runner do projeto")
	}
	rc := a.hub.get(*p.RunnerID)
	if rc == nil {
		return nil, conflict("o runner do projeto está desconectado")
	}
	id := uuid.NewString()
	ch := rc.expect(id)
	defer rc.forget(id)
	if err := rc.send(fiber.Map{"t": "git", "id": id, "op": op, "repoPath": p.RepoPath, "branch": branch, "base": p.BaseBranch, "args": args}); err != nil {
		return nil, conflict("não foi possível falar com o runner")
	}
	select {
	case r := <-ch:
		if r.Error != "" {
			return nil, conflict(r.Error)
		}
		return r.Data, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(timeout):
		return nil, fiber.NewError(fiber.StatusGatewayTimeout, "o runner demorou demais para responder")
	}
}

// deliverable reúne o que é preciso para ver ou enviar as alterações de uma tarefa.
func (a *App) deliverable(ctx context.Context, id int64) (db.Item, db.Project, error) {
	it, err := a.q.GetItem(ctx, id)
	if err != nil {
		return it, db.Project{}, err
	}
	p, err := a.q.GetProject(ctx, it.ProjectID)
	if err == nil && (p.BaseBranch == "" || it.Branch == "") {
		err = conflict("esta tarefa ainda não tem um branch próprio")
	}
	return it, p, err
}

func (a *App) getChanges(c fiber.Ctx) error {
	it, p, err := a.deliverable(c.Context(), fiber.Params[int64](c, "id"))
	if err != nil {
		return err
	}
	data, err := a.git(c.Context(), p, it.Branch, "diff", nil, 30*time.Second)
	if err != nil {
		return err
	}
	return c.JSON(data)
}

// deliver envia o que o usuário revisou: faz o commit pendente, o push e abre o PR.
func (a *App) deliver(c fiber.Ctx) error {
	in, err := body[struct{ Tree string }](c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	it, p, err := a.deliverable(ctx, fiber.Params[int64](c, "id"))
	if err != nil {
		return err
	}
	f, err := a.forgeOf(p)
	if err != nil {
		return err
	}
	if it.PrState == db.ItemsPrStateMerged || it.PrState == db.ItemsPrStateClosed {
		if it.Branch != branchName(it) {
			return conflict("o PR deste branch já foi encerrado; envie uma mensagem ao agente para começar outro")
		}
	}
	if _, busy := a.delivering.LoadOrStore(it.ID, true); busy {
		return conflict("o envio já está em andamento")
	}
	defer a.delivering.Delete(it.ID)
	if _, err := a.q.ActiveRunOnItem(ctx, it.ID); err == nil {
		return conflict("espere o agente terminar antes de enviar")
	}

	if err := flowBusy(ctx, a.q, it.ID); err != nil {
		return err
	}

	message := it.Title
	description := it.Description
	if it.IssueNumber != nil {
		message += fmt.Sprintf("\n\nRefs #%d", *it.IssueNumber)
		description = fmt.Sprintf("Closes #%d", *it.IssueNumber) // a descrição já está na issue
	}
	vars, err := a.variablesFor(ctx, a.q, p.ID)
	if err != nil {
		return err
	}
	secrets := map[string]string{} // o runner recusa o envio se achar um deles
	for _, v := range vars {
		if v.Secret {
			secrets[v.Name] = v.Value
		}
	}
	if _, err := a.git(ctx, p, it.Branch, "push", fiber.Map{"message": message, "tree": in.Tree, "secrets": secrets}, 3*time.Minute); err != nil {
		return err
	}
	pr, err := f.OpenPull(ctx, p.Repo, forge.NewPull{Base: p.BaseBranch, Head: it.Branch, Title: it.Title, Body: a.pullBody(ctx, it.ID, description)})
	if err != nil {
		return forgeError(err)
	}
	review := db.ItemsStatusReview
	who := userActor(c)
	err = a.tx(ctx, func(q *db.Queries) error {
		// Mantém a contagem anterior: comentário feito antes deste envio ainda deve avisar.
		seen := it.PrComments
		if it.PrNumber == nil || *it.PrNumber != pr.Number {
			seen = 0
		}
		if err := q.SetItemPR(ctx, db.SetItemPRParams{PrNumber: &pr.Number, PrUrl: pr.HTMLURL, PrState: pullState(pr), PrComments: seen, ID: it.ID}); err != nil {
			return err
		}
		if err := logEvent(ctx, q, who, p.ID, &it.ID, "delivered", fiber.Map{"number": pr.Number}); err != nil {
			return err
		}
		return patchItemTx(ctx, q, who, it.ID, itemPatch{Status: &review})
	})
	if err != nil {
		return err
	}
	a.bus.publish(change{Topic: "items", ItemID: it.ID})
	return c.JSON(fiber.Map{"number": pr.Number, "url": pr.HTMLURL})
}

// pullBody leva para o PR as decisões registradas na tarefa.
func (a *App) pullBody(ctx context.Context, item int64, description string) string {
	var b strings.Builder
	b.WriteString(description)
	ds, err := a.q.ListDecisions(ctx, item)
	if err != nil || len(ds) == 0 {
		return b.String()
	}
	b.WriteString("\n\n## Decisões\n")
	for i := len(ds) - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "\n### %s\n\n%s\n", ds[i].Title, ds[i].Body)
	}
	return strings.TrimSpace(b.String())
}

// cleanupWorktree é só limpeza: o runner recusa se houver algo não enviado.
func (a *App) cleanupWorktree(p db.Project, it db.Item) {
	if it.Branch == "" {
		return
	}
	go func() {
		if _, err := a.git(bg, p, it.Branch, "cleanup", nil, 30*time.Second); err != nil {
			var fe *fiber.Error
			if !errors.As(err, &fe) {
				log.Printf("limpeza do branch %s: %v", it.Branch, err)
			}
		}
	}()
}
