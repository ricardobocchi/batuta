package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"batuta/internal/db"
	"batuta/internal/forge"
)

const syncInterval = time.Minute

type syncStatus struct {
	At    time.Time `json:"at"`
	Error string    `json:"error"`
}

// syncer consulta os serviços em vez de receber webhooks: o painel costuma rodar em
// 127.0.0.1, onde eles não conseguiriam chamá-lo.
type syncer struct {
	run    sync.Mutex // uma sincronização por vez
	mu     sync.Mutex
	status map[int64]syncStatus
}

func (s *syncer) get(project int64) *syncStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.status[project]; ok {
		return &st
	}
	return nil
}

func (s *syncer) set(project int64, err error) (changed bool) {
	st := syncStatus{At: time.Now().UTC()}
	if err != nil {
		st.Error = err.Error()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old, seen := s.status[project]
	s.status[project] = st
	return !seen || old.Error != st.Error
}

// SyncLoop roda até o contexto acabar.
func (a *App) SyncLoop(ctx context.Context) {
	if len(a.forges) == 0 {
		return
	}
	t := time.NewTicker(syncInterval)
	defer t.Stop()
	for {
		ps, err := a.q.ListForgeProjects(ctx)
		if err != nil {
			log.Printf("sincronização: %v", err)
		}
		for _, p := range ps {
			_ = a.syncProject(ctx, p) // o erro aparece no projeto
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (a *App) syncProject(ctx context.Context, p db.Project) error {
	a.sync.run.Lock()
	defer a.sync.run.Unlock()
	f, err := a.forgeOf(p)
	if err == nil {
		err = a.syncIssues(ctx, f, p)
	}
	if err == nil {
		err = a.syncPulls(ctx, f, p)
	}
	if a.sync.set(p.ID, err) {
		a.bus.publish(change{Topic: "projects"})
	}
	return err
}

var forgeActor = actor{db.EventsActorTypeSystem, "sincronização"}

func (a *App) syncIssues(ctx context.Context, f *forge.Client, p db.Project) error {
	linked, err := a.q.ListLinkedItems(ctx, p.ID)
	if err != nil {
		return err
	}
	if !p.ImportIssues && len(linked) == 0 {
		return nil
	}
	issues, err := f.OpenIssues(ctx, p.Repo)
	if err != nil {
		return err
	}
	open := map[int64]bool{}
	for _, is := range issues {
		open[is.Number] = true
	}
	known := map[int64]bool{}
	for _, it := range linked {
		known[*it.IssueNumber] = true
		if open[*it.IssueNumber] || it.Status == db.ItemsStatusDone {
			continue
		}
		// Fora da lista não basta: pode ter sido transferida ou apagada.
		is, err := f.Issue(ctx, p.Repo, *it.IssueNumber)
		if forge.IsStatus(err, http.StatusNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if is.State == "closed" {
			if err := a.finishItem(ctx, it.ID, "issue_closed", fiber.Map{"number": is.Number}); err != nil {
				return err
			}
		}
	}
	if !p.ImportIssues {
		return nil
	}
	for _, is := range issues {
		if !known[is.Number] {
			if err := a.importIssue(ctx, p, is); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *App) importIssue(ctx context.Context, p db.Project, is forge.Issue) error {
	typ := db.ItemsTypeTask
	for _, l := range is.Labels {
		switch name := strings.ToLower(l.Name); {
		case strings.Contains(name, "bug"):
			typ = db.ItemsTypeBug
		case typ == db.ItemsTypeTask && (strings.Contains(name, "feature") || strings.Contains(name, "enhancement")):
			typ = db.ItemsTypeFeature
		}
	}
	title := []rune(strings.TrimSpace(is.Title))
	if len(title) > 200 {
		title = title[:200]
	}
	t := string(title)
	_, err := a.newItem(ctx, forgeActor, p.ID, itemPatch{Title: &t, Description: &is.Body, Type: &typ}, func(q *db.Queries, id int64) error {
		return q.LinkIssue(ctx, db.LinkIssueParams{IssueNumber: &is.Number, IssueUrl: is.HTMLURL, ID: id})
	})
	return err
}

func (a *App) syncPulls(ctx context.Context, f *forge.Client, p db.Project) error {
	items, err := a.q.ListOpenPRItems(ctx, p.ID)
	if err != nil {
		return err
	}
	for _, it := range items {
		pr, err := f.Pull(ctx, p.Repo, *it.PrNumber)
		if err != nil {
			return err
		}
		if err := a.applyPull(ctx, it, pr); err != nil {
			return err
		}
		if pr.Merged {
			if err := a.finishItem(ctx, it.ID, "pr_merged", fiber.Map{"number": pr.Number}); err != nil {
				return err
			}
			a.cleanupWorktree(p, it)
		}
	}
	return nil
}

func pullState(pr forge.Pull) db.ItemsPrState {
	switch {
	case pr.Merged:
		return db.ItemsPrStateMerged
	case pr.State == "closed":
		return db.ItemsPrStateClosed
	}
	return db.ItemsPrStateOpen
}

// applyPull grava o estado do PR e avisa sobre comentários novos.
func (a *App) applyPull(ctx context.Context, it db.Item, pr forge.Pull) error {
	state, comments := pullState(pr), pr.Comments+pr.ReviewComments
	if state == it.PrState && comments == it.PrComments {
		return nil
	}
	fresh := comments - it.PrComments
	err := a.tx(ctx, func(q *db.Queries) error {
		if err := q.SetItemPR(ctx, db.SetItemPRParams{PrNumber: &pr.Number, PrUrl: pr.HTMLURL, PrState: state, PrComments: comments, ID: it.ID}); err != nil {
			return err
		}
		if state == db.ItemsPrStateClosed && it.PrState != state {
			if err := logEvent(ctx, q, forgeActor, it.ProjectID, &it.ID, "pr_closed", fiber.Map{"number": pr.Number}); err != nil {
				return err
			}
		}
		if fresh <= 0 || state != db.ItemsPrStateOpen {
			return nil
		}
		payload, err := json.Marshal(fiber.Map{"count": fresh, "number": pr.Number, "url": pr.HTMLURL})
		if err != nil {
			return err
		}
		_, err = q.CreateRequest(ctx, db.CreateRequestParams{ID: uuid.NewString(), ItemID: it.ID, Kind: db.RequestsKindComment, Payload: payload})
		return err
	})
	if err != nil {
		return err
	}
	if fresh > 0 && state == db.ItemsPrStateOpen {
		a.announce(it.ID, string(db.RequestsKindComment))
	} else {
		a.bus.publish(change{Topic: "items", ItemID: it.ID})
	}
	return nil
}

// finishItem conclui a tarefa por algo que o usuário fez no Forgejo ou no GitHub.
func (a *App) finishItem(ctx context.Context, id int64, kind string, data fiber.Map) error {
	done := db.ItemsStatusDone
	err := a.tx(ctx, func(q *db.Queries) error {
		it, err := q.LockItem(ctx, id)
		if err != nil {
			return err
		}
		if err := logEvent(ctx, q, forgeActor, it.ProjectID, &id, kind, data); err != nil {
			return err
		}
		return patchItemTx(ctx, q, forgeActor, id, itemPatch{Status: &done})
	})
	if err == nil {
		a.bus.publish(change{Topic: "items", ItemID: id})
	}
	return err
}

func (a *App) syncNow(c fiber.Ctx) error {
	p, err := a.q.GetProject(c.Context(), fiber.Params[int64](c, "id"))
	if err != nil {
		return err
	}
	if err := a.syncProject(c.Context(), p); err != nil {
		return forgeError(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (a *App) listRepos(c fiber.Ctx) error {
	f := a.forges[db.ProjectsForge(c.Params("name"))]
	if f == nil {
		return fiber.ErrNotFound
	}
	repos, err := f.Repos(c.Context())
	if err != nil {
		return forgeError(err)
	}
	return c.JSON(repos)
}

func (a *App) forgeOf(p db.Project) (*forge.Client, error) {
	if p.Forge == db.ProjectsForgeNone {
		return nil, conflict("o projeto não está ligado ao Forgejo nem ao GitHub")
	}
	f := a.forges[p.Forge]
	if f == nil {
		return nil, conflict("o serviço de git deste projeto não está configurado no .env do servidor")
	}
	return f, nil
}

// forgeError mostra ao usuário as falhas do serviço, que ele mesmo pode resolver.
func forgeError(err error) error {
	var fe *forge.Error
	if errors.As(err, &fe) || errors.Is(err, forge.ErrOffline) {
		return fiber.NewError(fiber.StatusBadGateway, err.Error())
	}
	return err
}
