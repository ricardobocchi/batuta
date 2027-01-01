package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"golang.org/x/crypto/bcrypt"

	"batuta/internal/db"
)

const (
	cookieName = "batuta_session"
	sessionTTL = 14 * 24 * time.Hour
	appTTL     = 90 * 24 * time.Hour // o celular guarda o token em local protegido
)

// bcryptCost só é reduzido nos testes.
var bcryptCost = 12

type ctxKey int

const (
	keyUser ctxKey = iota
	keyRunner
)

func user(c fiber.Ctx) db.User     { return c.Locals(keyUser).(db.User) }
func runner(c fiber.Ctx) db.Runner { return c.Locals(keyRunner).(db.Runner) }

func newToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func hashPassword(pw string) (string, error) {
	if len(pw) < 10 || len(pw) > 72 {
		return "", bad("a senha deve ter de 10 a 72 caracteres")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost)
	return string(h), err
}

// Bootstrap cria o root na primeira execução e devolve a senha quando a gerou.
func (a *App) Bootstrap(ctx context.Context, pw string) (string, error) {
	n, err := a.q.CountUsers(ctx)
	if err != nil || n > 0 {
		return "", err
	}
	shown := ""
	if pw == "" {
		pw = newToken()[:20]
		shown = pw
	}
	h, err := hashPassword(pw)
	if err != nil {
		return "", err
	}
	_, err = a.q.CreateUser(ctx, db.CreateUserParams{Username: "root", PasswordHash: h, Role: db.UsersRoleRoot})
	return shown, err
}

// csrf: além do cookie SameSite=Strict, exige um cabeçalho que formulários de outros sites não enviam.
func csrf(c fiber.Ctx) error {
	if m := c.Method(); m != fiber.MethodGet && m != fiber.MethodHead && c.Get("X-BATUTA") != "1" {
		return fiber.NewError(fiber.StatusForbidden, "requisição recusada")
	}
	return c.Next()
}

func loginLimiter() fiber.Handler {
	return limiter.New(limiter.Config{Max: 10, Expiration: time.Minute, SkipSuccessfulRequests: true,
		LimitReached: func(c fiber.Ctx) error {
			return fiber.NewError(fiber.StatusTooManyRequests, "muitas tentativas, aguarde um minuto")
		}})
}

// dummyHash é calculado uma vez, com o mesmo custo das senhas reais.
var dummyHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("dummy-password"), bcryptCost)
	return h
})

func (a *App) login(c fiber.Ctx) error {
	in, err := body[struct{ Username, Password, Code, Client string }](c)
	if err != nil {
		return err
	}
	u, err := a.q.GetUserByName(c.Context(), in.Username)
	h := []byte(u.PasswordHash)
	if err != nil {
		h = dummyHash() // mesmo tempo de resposta para usuário inexistente
	}
	if bcrypt.CompareHashAndPassword(h, []byte(in.Password)) != nil || err != nil || u.Disabled {
		return fiber.NewError(fiber.StatusUnauthorized, "usuário ou senha incorretos")
	}
	if u.TotpEnabled {
		if strings.TrimSpace(in.Code) == "" {
			return c.JSON(fiber.Map{"needsCode": true})
		}
		if err := a.checkCode(c.Context(), u, in.Code); err != nil {
			return err
		}
	}
	_ = a.q.DeleteExpiredSessions(c.Context())
	if in.Client == "app" { // o aplicativo não usa cookies: guarda o token e o envia em Authorization
		t, _, err := a.createSession(c.Context(), u.ID, appTTL)
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"token": t, "user": a.me(u)})
	}
	if err := a.startSession(c, u.ID); err != nil {
		return err
	}
	return c.JSON(a.me(u))
}

type meView struct {
	db.User
	SetupRequired bool `json:"setupRequired"` // precisa ativar a verificação em duas etapas
}

func (a *App) me(u db.User) meView { return meView{u, a.setupRequired(u)} }

func (a *App) createSession(ctx context.Context, userID int64, ttl time.Duration) (string, time.Time, error) {
	t, exp := newToken(), time.Now().UTC().Add(ttl)
	return t, exp, a.q.CreateUserSession(ctx, db.CreateUserSessionParams{TokenHash: hashToken(t), UserID: userID, ExpiresAt: exp})
}

func (a *App) startSession(c fiber.Ctx, userID int64) error {
	t, exp, err := a.createSession(c.Context(), userID, sessionTTL)
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{Name: cookieName, Value: t, Path: "/", Expires: exp, HTTPOnly: true, Secure: a.secureCookie, SameSite: fiber.CookieSameSiteStrictMode})
	return nil
}

// sessionToken vem do cookie do navegador ou do cabeçalho enviado pelo aplicativo.
func sessionToken(c fiber.Ctx) string {
	if t, ok := strings.CutPrefix(c.Get("Authorization"), "Bearer "); ok {
		return t
	}
	return c.Cookies(cookieName)
}

func (a *App) userAuth(c fiber.Ctx) error {
	t := sessionToken(c)
	if t == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "faça login")
	}
	u, err := a.q.GetSessionUser(c.Context(), hashToken(t))
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "sessão expirada")
	}
	c.Locals(keyUser, u)
	return c.Next()
}

func rootOnly(c fiber.Ctx) error {
	if user(c).Role != db.UsersRoleRoot {
		return fiber.NewError(fiber.StatusForbidden, "somente o root pode fazer isso")
	}
	return c.Next()
}

func (a *App) runnerAuth(c fiber.Ctx) error {
	t, ok := strings.CutPrefix(c.Get("Authorization"), "Bearer ")
	if !ok {
		return fiber.ErrUnauthorized
	}
	r, err := a.q.GetRunnerByToken(c.Context(), hashToken(t))
	if err != nil {
		return fiber.ErrUnauthorized
	}
	c.Locals(keyRunner, r)
	return c.Next()
}

func (a *App) logout(c fiber.Ctx) error {
	c.Cookie(&fiber.Cookie{Name: cookieName, Path: "/", Expires: time.Unix(0, 0), HTTPOnly: true, SameSite: fiber.CookieSameSiteStrictMode})
	if err := a.q.DeleteUserSession(c.Context(), hashToken(sessionToken(c))); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (a *App) changePassword(c fiber.Ctx) error {
	in, err := body[struct{ Current, Next string }](c)
	if err != nil {
		return err
	}
	u := user(c)
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Current)) != nil {
		return bad("senha atual incorreta")
	}
	if err := a.setPassword(c.Context(), u.ID, in.Next); err != nil {
		return err
	}
	if err := a.startSession(c, u.ID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// setPassword também encerra as sessões abertas do usuário.
func (a *App) setPassword(ctx context.Context, id int64, pw string) error {
	h, err := hashPassword(pw)
	if err != nil {
		return err
	}
	return a.tx(ctx, func(q *db.Queries) error {
		if err := q.SetUserPassword(ctx, db.SetUserPasswordParams{PasswordHash: h, ID: id}); err != nil {
			return err
		}
		return q.DeleteUserSessions(ctx, id)
	})
}

func (a *App) listUsers(c fiber.Ctx) error {
	us, err := a.q.ListUsers(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(us)
}

func (a *App) createUser(c fiber.Ctx) error {
	in, err := body[struct{ Username, Password string }](c)
	if err != nil {
		return err
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Username == "" {
		return bad("informe o usuário")
	}
	h, err := hashPassword(in.Password)
	if err != nil {
		return err
	}
	id, err := a.q.CreateUser(c.Context(), db.CreateUserParams{Username: in.Username, PasswordHash: h, Role: db.UsersRoleAdmin})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

func (a *App) patchUser(c fiber.Ctx) error {
	in, err := body[struct {
		Disabled       *bool
		Password       *string
		ResetTwoFactor bool
	}](c)
	if err != nil {
		return err
	}
	u, err := a.q.GetUser(c.Context(), fiber.Params[int64](c, "id"))
	if err != nil {
		return err
	}
	if u.Role == db.UsersRoleRoot {
		return bad("o root só é alterado pela própria conta")
	}
	if in.Password != nil {
		if err := a.setPassword(c.Context(), u.ID, *in.Password); err != nil {
			return err
		}
	}
	if in.ResetTwoFactor {
		if err := a.resetTwoFactor(c.Context(), u.ID); err != nil {
			return err
		}
	}
	if in.Disabled != nil {
		if err := a.q.SetUserDisabled(c.Context(), db.SetUserDisabledParams{Disabled: *in.Disabled, ID: u.ID}); err != nil {
			return err
		}
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (a *App) listRunners(c fiber.Ctx) error {
	rs, err := a.q.ListRunners(c.Context())
	if err != nil {
		return err
	}
	type out struct {
		db.Runner
		Online   bool     `json:"online"`
		Profiles []string `json:"profiles"`
	}
	res := []out{}
	for _, r := range rs {
		o := out{Runner: r, Profiles: []string{}}
		if rc := a.hub.get(r.ID); rc != nil {
			o.Online, o.Profiles = true, rc.profiles
		}
		res = append(res, o)
	}
	return c.JSON(res)
}

func (a *App) createRunner(c fiber.Ctx) error {
	in, err := body[struct{ Name string }](c)
	if err != nil {
		return err
	}
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" {
		return bad("informe o nome")
	}
	t := newToken()
	id, err := a.q.CreateRunner(c.Context(), db.CreateRunnerParams{Name: in.Name, TokenHash: hashToken(t)})
	if err != nil {
		return err
	}
	a.bus.publish(change{Topic: "runners"})
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id, "token": t})
}

func (a *App) revokeRunner(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if err := a.q.RevokeRunner(c.Context(), id); err != nil {
		return err
	}
	if rc := a.hub.get(id); rc != nil {
		rc.conn.Close()
	}
	// Sem o runner, ninguém mais encerraria essas execuções.
	runs, err := a.q.RunningOnRunner(c.Context(), id)
	if err != nil {
		return err
	}
	for _, r := range runs {
		if err := a.endRun(c.Context(), r, db.RunsStateFailed, nil, "o runner foi revogado"); err != nil {
			return err
		}
	}
	a.bus.publish(change{Topic: "runners"})
	return c.SendStatus(fiber.StatusNoContent)
}
