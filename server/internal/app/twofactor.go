package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // exigido pelos aplicativos de autenticação (RFC 6238)
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/crypto/bcrypt"

	"batuta/internal/db"
)

const (
	totpPeriod    = 30
	recoveryCodes = 10
	maxFailures   = 5
	failureWindow = 15 * time.Minute
)

var base32Text = base32.StdEncoding.WithPadding(base32.NoPadding)

func totpStep(t time.Time) int64 { return t.Unix() / totpPeriod }

// totpCode calcula o código de 6 dígitos de um intervalo (RFC 4226 e 6238).
func totpCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	h := hmac.New(sha1.New, secret)
	h.Write(msg[:])
	sum := h.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[len(sum)-1]&0xf:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

// failures limita as tentativas por usuário: o limite por IP não basta contra quem já sabe a senha.
type failures struct {
	mu sync.Mutex
	at map[int64][]time.Time
}

// blocked também descarta as falhas antigas.
func (f *failures) blocked(id int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	recent := f.at[id][:0]
	for _, t := range f.at[id] {
		if time.Since(t) < failureWindow {
			recent = append(recent, t)
		}
	}
	f.at[id] = recent
	return len(recent) >= maxFailures
}

func (f *failures) add(id int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.at[id] = append(f.at[id], time.Now())
}

func (f *failures) clear(id int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.at, id)
}

// checkCode aceita o código do aplicativo ou um código de recuperação. Cada um vale uma única vez.
func (a *App) checkCode(ctx context.Context, u db.User, code string) error {
	if a.failures.blocked(u.ID) {
		return fiber.NewError(fiber.StatusTooManyRequests, "muitos códigos incorretos, aguarde 15 minutos")
	}
	code = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))
	ok, err := a.useCode(ctx, u, code)
	if err != nil {
		return err
	}
	if !ok {
		a.failures.add(u.ID)
		return fiber.NewError(fiber.StatusUnauthorized, "código incorreto ou já usado")
	}
	a.failures.clear(u.ID)
	return nil
}

func (a *App) useCode(ctx context.Context, u db.User, code string) (bool, error) {
	if len(code) != 6 {
		n, err := a.q.UseRecoveryCode(ctx, db.UseRecoveryCodeParams{UserID: u.ID, CodeHash: hashToken(code)})
		return n > 0, err
	}
	secret, err := a.vault.Open(nil, nil, u.TotpSecret, nil)
	if err != nil {
		return false, conflict("a chave do servidor mudou; no servidor, rode: batuta reset-2fa " + u.Username)
	}
	now := totpStep(time.Now())
	for step := now - 1; step <= now+1; step++ { // tolera relógios um pouco diferentes
		if hmac.Equal([]byte(totpCode(secret, step)), []byte(code)) {
			n, err := a.q.UseTotpStep(ctx, db.UseTotpStepParams{Step: step, ID: u.ID})
			return n > 0, err
		}
	}
	return false, nil
}

func checkPassword(u db.User, pw string) error {
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(pw)) != nil {
		return bad("senha incorreta")
	}
	return nil
}

// setupTwoFactor gera a chave que o aplicativo de autenticação lê. Só passa a valer depois de confirmada.
func (a *App) setupTwoFactor(c fiber.Ctx) error {
	in, err := body[struct{ Password string }](c)
	if err != nil {
		return err
	}
	u := user(c)
	if u.TotpEnabled {
		return conflict("a verificação em duas etapas já está ativa")
	}
	if err := checkPassword(u, in.Password); err != nil {
		return err
	}
	secret := make([]byte, 20)
	rand.Read(secret)
	if err := a.q.SetTotpSecret(c.Context(), db.SetTotpSecretParams{TotpSecret: a.vault.Seal(nil, nil, secret, nil), ID: u.ID}); err != nil {
		return err
	}
	text := base32Text.EncodeToString(secret)
	uri := "otpauth://totp/Batuta:" + url.PathEscape(u.Username) + "?issuer=Batuta&secret=" + text
	return c.JSON(fiber.Map{"secret": text, "uri": uri})
}

func (a *App) enableTwoFactor(c fiber.Ctx) error {
	in, err := body[struct{ Code string }](c)
	if err != nil {
		return err
	}
	u := user(c)
	if u.TotpEnabled || u.TotpSecret == nil {
		return conflict("comece a ativação de novo")
	}
	if err := a.checkCode(c.Context(), u, in.Code); err != nil {
		return asBad(err)
	}
	codes := make([]string, recoveryCodes)
	err = a.tx(c.Context(), func(q *db.Queries) error {
		if err := q.EnableTotp(c.Context(), u.ID); err != nil {
			return err
		}
		if err := q.DeleteRecoveryCodes(c.Context(), u.ID); err != nil {
			return err
		}
		for i := range codes {
			b := make([]byte, 10)
			rand.Read(b)
			code := base32Text.EncodeToString(b)
			if err := q.CreateRecoveryCode(c.Context(), db.CreateRecoveryCodeParams{UserID: u.ID, CodeHash: hashToken(code)}); err != nil {
				return err
			}
			codes[i] = code[:4] + "-" + code[4:8] + "-" + code[8:12] + "-" + code[12:]
		}
		// Uma sessão aberta só com a senha não pode continuar valendo.
		return q.DeleteOtherSessions(c.Context(), db.DeleteOtherSessionsParams{UserID: u.ID, TokenHash: hashToken(sessionToken(c))})
	})
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"recoveryCodes": codes})
}

func (a *App) disableTwoFactor(c fiber.Ctx) error {
	in, err := body[struct{ Password, Code string }](c)
	if err != nil {
		return err
	}
	u := user(c)
	if !u.TotpEnabled {
		return conflict("a verificação em duas etapas não está ativa")
	}
	if err := checkPassword(u, in.Password); err != nil {
		return err
	}
	if err := a.checkCode(c.Context(), u, in.Code); err != nil {
		return asBad(err)
	}
	if err := a.resetTwoFactor(c.Context(), u.ID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// asBad: com a sessão aberta, um 401 faria o painel voltar ao login.
func asBad(err error) error {
	if fe, ok := err.(*fiber.Error); ok && fe.Code == fiber.StatusUnauthorized {
		return bad(fe.Message)
	}
	return err
}

func (a *App) resetTwoFactor(ctx context.Context, id int64) error {
	return a.tx(ctx, func(q *db.Queries) error {
		if err := q.ClearTotp(ctx, id); err != nil {
			return err
		}
		return q.DeleteRecoveryCodes(ctx, id)
	})
}

// ResetTwoFactor é a saída para quem perdeu o celular e os códigos, e só existe na linha de comando do servidor.
func (a *App) ResetTwoFactor(ctx context.Context, username string) error {
	u, err := a.q.GetUserByName(ctx, username)
	if err != nil {
		return fmt.Errorf("usuário %q: %w", username, err)
	}
	return a.resetTwoFactor(ctx, u.ID)
}

func (a *App) endOtherSessions(c fiber.Ctx) error {
	err := a.q.DeleteOtherSessions(c.Context(), db.DeleteOtherSessionsParams{UserID: user(c).ID, TokenHash: hashToken(sessionToken(c))})
	if err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// requireTwoFactor deixa quem ainda não ativou a verificação só ativá-la.
func (a *App) requireTwoFactor(c fiber.Ctx) error {
	if a.setupRequired(user(c)) {
		return fiber.NewError(fiber.StatusForbidden, "ative a verificação em duas etapas para continuar")
	}
	return c.Next()
}

func (a *App) setupRequired(u db.User) bool { return a.RequireTwoFactor && !u.TotpEnabled }
