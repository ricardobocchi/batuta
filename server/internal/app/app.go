// Package app contém a API, as regras do quadro e a ponte com os runners.
package app

import (
	"context"
	"crypto/cipher"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/static"
	"github.com/pressly/goose/v3"

	"batuta/internal/db"
	"batuta/internal/forge"
	"batuta/internal/webui"
	"batuta/migrations"
)

// Forges são os serviços configurados, pelo nome gravado no projeto.
type Forges map[db.ProjectsForge]*forge.Client

type App struct {
	sql          *sql.DB
	q            *db.Queries
	secureCookie bool
	bus          *bus
	hub          *hub
	forges       Forges
	sync         *syncer
	vault        cipher.AEAD // cifra as variáveis dos agentes
	delivering   sync.Map    // tarefas com envio em andamento
	failures     failures    // códigos de verificação incorretos
	vapid        vapid
	webPushed    map[string]bool // já avisadas nos navegadores, à espera do envio aos aplicativos; só o PushLoop usa

	webPushAllowed func(endpoint string) bool // só os testes trocam

	// Definidos antes de Fiber().
	Pusher           *Pusher // nil: sem notificações no celular
	RequireTwoFactor bool    // ninguém usa o painel sem a verificação em duas etapas
	TrustProxy       bool    // o IP do cliente vem no X-Forwarded-For de um proxy na rede privada
}

func New(ctx context.Context, dsn string, secureCookie bool, forges Forges, key []byte) (*App, error) {
	vault, err := newVault(key)
	if err != nil {
		return nil, err
	}
	keys, err := newVapid(key)
	if err != nil {
		return nil, err
	}
	conn, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(20)
	conn.SetConnMaxLifetime(3 * time.Minute)
	for i := 0; ; i++ { // o MySQL pode estar subindo junto
		if err = conn.PingContext(ctx); err == nil {
			break
		}
		if i == 30 {
			return nil, fmt.Errorf("MySQL indisponível: %w", err)
		}
		time.Sleep(time.Second)
	}
	p, err := goose.NewProvider(goose.DialectMySQL, conn, migrations.FS)
	if err != nil {
		return nil, err
	}
	if _, err = p.Up(ctx); err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}
	q := db.New(conn)
	if err := q.FailInterruptedActions(ctx); err != nil {
		return nil, err
	}
	return &App{sql: conn, q: q, secureCookie: secureCookie, bus: newBus(), hub: newHub(), forges: forges, vault: vault, sync: &syncer{status: map[int64]syncStatus{}}, failures: failures{at: map[int64][]time.Time{}}, vapid: keys, webPushed: map[string]bool{}, webPushAllowed: webPushAllowed}, nil
}

func (a *App) Close() { a.sql.Close() }

func (a *App) tx(ctx context.Context, fn func(q *db.Queries) error) error {
	t, err := a.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer t.Rollback()
	if err := fn(a.q.WithTx(t)); err != nil {
		return err
	}
	return t.Commit()
}

func bad(msg string) error      { return fiber.NewError(fiber.StatusBadRequest, msg) }
func conflict(msg string) error { return fiber.NewError(fiber.StatusConflict, msg) }

func errorHandler(c fiber.Ctx, err error) error {
	err = publicError(err)
	var fe *fiber.Error
	if !errors.As(err, &fe) {
		log.Printf("%s %s: %v", c.Method(), c.Path(), err)
		fe = fiber.NewError(fiber.StatusInternalServerError, "erro interno")
	}
	return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
}

// publicError traduz os erros que o usuário pode resolver; os outros voltam como vieram.
func publicError(err error) error {
	var fe *fiber.Error
	var me *mysql.MySQLError
	switch {
	case errors.As(err, &fe):
		return fe
	case errors.Is(err, sql.ErrNoRows):
		return fiber.NewError(fiber.StatusNotFound, "não encontrado")
	case errors.As(err, &me) && me.Number == 1062:
		return conflict("já existe um registro com esse nome")
	case errors.As(err, &me) && me.Number == 1452:
		return bad("referência inexistente")
	case errors.As(err, &me) && me.Number == 1406:
		return bad("texto longo demais")
	}
	return err
}

func body[T any](c fiber.Ctx) (T, error) {
	var v T
	if err := json.Unmarshal(c.Body(), &v); err != nil {
		return v, bad("JSON inválido")
	}
	return v, nil
}

func (a *App) Fiber() *fiber.App {
	// Immutable: valores do ctx continuam válidos nas goroutines de SSE/WebSocket.
	cfg := fiber.Config{ErrorHandler: errorHandler, Immutable: true, BodyLimit: 2 << 20}
	if a.TrustProxy {
		cfg.TrustProxy, cfg.ProxyHeader, cfg.EnableIPValidation = true, fiber.HeaderXForwardedFor, true
		cfg.TrustProxyConfig = fiber.TrustProxyConfig{Loopback: true, Private: true}
	}
	f := fiber.New(cfg)
	f.Use(recover.New())
	f.Use(func(c fiber.Ctx) error {
		c.Set("X-Frame-Options", "DENY")
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Referrer-Policy", "no-referrer")
		c.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
		return c.Next()
	})

	r := f.Group("/api/runner", a.runnerAuth)
	r.Get("/ws", a.runnerWS())
	r.Post("/tools/:name", a.runnerTool)
	r.Post("/assistant/:name", a.assistantTool)

	api := f.Group("/api", csrf)
	api.Post("/login", loginLimiter(), a.login)
	u := api.Group("", a.userAuth)
	u.Post("/logout", a.logout)
	u.Get("/me", func(c fiber.Ctx) error { return c.JSON(a.me(user(c))) })
	u.Post("/me/password", a.changePassword)
	u.Post("/me/2fa/setup", a.setupTwoFactor)
	u.Post("/me/2fa/enable", a.enableTwoFactor)
	u.Post("/me/2fa/disable", a.disableTwoFactor)
	u.Post("/me/sessions/end-others", a.endOtherSessions)
	u.Use(a.requireTwoFactor)
	u.Post("/me/push", a.registerPush)
	u.Get("/me/webpush", a.webPushKey)
	u.Post("/me/webpush", a.registerWebPush)
	u.Get("/stream", a.stream)

	u.Get("/config", func(c fiber.Ctx) error {
		urls := map[db.ProjectsForge]string{}
		for name, f := range a.forges {
			urls[name] = f.URL()
		}
		return c.JSON(fiber.Map{"forges": urls})
	})
	u.Get("/forges/:name/repos", a.listRepos)

	u.Get("/users", rootOnly, a.listUsers)
	u.Post("/users", rootOnly, a.createUser)
	u.Patch("/users/:id", rootOnly, a.patchUser)
	u.Get("/runners", a.listRunners)
	u.Post("/runners", rootOnly, a.createRunner)
	u.Delete("/runners/:id", rootOnly, a.revokeRunner)

	u.Get("/projects", a.listProjects)
	u.Post("/projects", a.saveProject)
	u.Put("/projects/:id", a.saveProject)
	u.Post("/projects/:id/sync", a.syncNow)

	u.Get("/variables", a.listVariables)
	u.Post("/variables", a.saveVariable)
	u.Put("/variables/:id", a.saveVariable)
	u.Delete("/variables/:id", a.deleteVariable)

	u.Get("/items", a.listItems)
	u.Post("/items", a.createItem)
	u.Get("/items/:id", a.getItem)
	u.Patch("/items/:id", a.patchItem)
	u.Get("/items/:id/messages", a.listMessages)
	u.Post("/items/:id/messages", a.sendMessage)
	u.Post("/items/:id/stop", a.stopRun)
	u.Post("/items/:id/flow", a.startFlow)
	u.Post("/items/:id/flow/resume", a.resumeFlow)
	u.Post("/items/:id/flow/cancel", a.cancelFlow)
	u.Get("/items/:id/changes", a.getChanges)
	u.Post("/items/:id/deliver", a.deliver)
	u.Get("/events", a.listEvents)

	u.Get("/assistant", a.getAssistant)
	u.Post("/assistant/messages", a.askAssistant)
	u.Post("/assistant/stop", a.stopAssistant)
	u.Post("/assistant/reset", a.resetAssistant)
	u.Post("/assistant/actions/:id", a.answerAction)

	u.Get("/requests", a.listRequests)
	u.Post("/requests/:id/answer", a.answerRequest)
	api.Use(func(c fiber.Ctx) error { return fiber.ErrNotFound })

	f.Use(static.New("", static.Config{FS: webui.FS()}))
	f.Use(func(c fiber.Ctx) error { // rotas do SPA
		if c.Method() != fiber.MethodGet {
			return fiber.ErrNotFound
		}
		return c.SendFile("index.html", fiber.SendFile{FS: webui.FS()})
	})
	return f
}
