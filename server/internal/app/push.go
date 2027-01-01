package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/gofiber/fiber/v3"

	"batuta/internal/db"
)

const (
	pushEvery   = 5 * time.Second
	pushBackoff = time.Minute
	// Quem responde logo pelo painel não recebe a notificação.
	pushDelay = 15 * time.Second
	// Depois disso, uma pendência deixa de ser novidade.
	pushWindow = 10 * time.Minute
)

// Pusher envia as notificações do aplicativo por um servidor pusherl.
type Pusher struct {
	URL, Key, AppID string
	// O pusherl procura o canal pelo nome, mas a rota dele só aceita algarismos: o nome precisa ser um número.
	Channel string
}

type notification struct {
	ID      string `json:"id"` // repetida, substitui a anterior no navegador
	Title   string `json:"title"`
	Message string `json:"message"`
	URL     string `json:"url"` // o que o painel abre
}

var pushClient = http.Client{
	Timeout:       15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // a chave não segue para outro endereço
}

func (p *Pusher) call(ctx context.Context, path string, in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.URL+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.Key)
	res, err := pushClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("servidor de notificações: %d %.300s", res.StatusCode, raw)
	}
	return json.Unmarshal(raw, out)
}

// register liga o aparelho a um endereço que só existe enquanto a sessão dele existir.
func (p *Pusher) register(ctx context.Context, address, token, os string, debug bool) error {
	return p.call(ctx, "/api/register", fiber.Map{
		"app_id": p.AppID, "device_token": token, "device_id": hashToken(token), "os": os, "debug": debug,
		"user_email": address, "user_name": "Batuta", "lang": "pt_BR",
	}, &struct{}{})
}

// send devolve quantos aparelhos receberam. O texto vai em vars para que um ${...} no título não seja interpretado.
// O campo data fica de fora porque o pusherl falha ao repassá-lo ao Firebase.
func (p *Pusher) send(ctx context.Context, to []string, n notification) (int, error) {
	var out struct{ Sent, Failed int }
	err := p.call(ctx, "/api/notify/"+url.PathEscape(p.Channel), fiber.Map{
		"users": to, "title": "${var.title}", "message": "${var.message}", "sound": "default",
		"vars": fiber.Map{"title": n.Title, "message": n.Message},
	}, &out)
	if err == nil && out.Failed > 0 {
		log.Printf("notificações: %d aparelho(s) não receberam; veja o histórico do canal no pusherl", out.Failed)
	}
	return out.Sent, err
}

// registerPush recebe do aplicativo o token do aparelho. A chave do pusherl fica só no servidor.
func (a *App) registerPush(c fiber.Ctx) error {
	in, err := body[struct {
		Token, OS string
		Debug     bool
	}](c)
	if err != nil {
		return err
	}
	if in.Token == "" || len(in.Token) > 255 || in.OS != "android" && in.OS != "ios" {
		return bad("aparelho inválido")
	}
	if a.Pusher == nil {
		return c.JSON(fiber.Map{"enabled": false})
	}
	// Deriva da sessão: registrar de novo atualiza o mesmo endereço.
	session := hashToken(sessionToken(c))
	address := hashToken("push:" + session)
	if err := a.Pusher.register(c.Context(), address, in.Token, in.OS, in.Debug); err != nil {
		log.Print(err)
		return fiber.NewError(fiber.StatusBadGateway, "o servidor de notificações não respondeu como esperado")
	}
	if err := a.q.SetPushAddress(c.Context(), db.SetPushAddressParams{PushAddress: &address, TokenHash: session}); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"enabled": true})
}

// targets são os destinos com sessão válida, sem repetição.
type targets struct{ apps, browsers []string }

func (t *targets) add(r db.ListPushTargetsRow) {
	if r.PushAddress != nil {
		t.apps = append(t.apps, *r.PushAddress)
	}
	if r.WebPush != nil && !slices.Contains(t.browsers, *r.WebPush) {
		t.browsers = append(t.browsers, *r.WebPush)
	}
}

func (a *App) pushTargets(ctx context.Context) (all *targets, byUser map[int64]*targets, err error) {
	rows, err := a.q.ListPushTargets(ctx)
	all, byUser = &targets{}, map[int64]*targets{}
	for _, r := range rows {
		if byUser[r.UserID] == nil {
			byUser[r.UserID] = &targets{}
		}
		byUser[r.UserID].add(r)
		all.add(r)
	}
	return all, byUser, err
}

// notify devolve quantos receberam. O erro é do envio aos aplicativos; numa nova tentativa, os navegadores não recebem outra vez.
func (a *App) notify(ctx context.Context, to *targets, n notification) (sent int, err error) {
	if to == nil {
		return 0, nil
	}
	if !a.webPushed[n.ID] {
		sent = a.sendBrowsers(ctx, to.browsers, n)
	}
	if a.Pusher != nil && len(to.apps) > 0 {
		apps, err := a.Pusher.send(ctx, to.apps, n)
		if err != nil {
			a.webPushed[n.ID] = true
			return sent, err
		}
		sent += apps
	}
	delete(a.webPushed, n.ID)
	return sent, nil
}

// TestPush confere a configuração, do servidor até os aparelhos e navegadores.
func (a *App) TestPush(ctx context.Context, username string) (int, error) {
	u, err := a.q.GetUserByName(ctx, username)
	if err != nil {
		return 0, fmt.Errorf("usuário %s: %w", username, err)
	}
	_, byUser, err := a.pushTargets(ctx)
	if err != nil {
		return 0, err
	}
	if byUser[u.ID] == nil {
		return 0, errors.New("nenhum aparelho ou navegador registrado: entre e permita as notificações")
	}
	return a.notify(ctx, byUser[u.ID], notification{ID: "test", Title: "Batuta", Message: "As notificações estão funcionando.", URL: "/pendencias"})
}

// PushLoop avisa sobre as pendências que continuam abertas.
func (a *App) PushLoop(ctx context.Context) {
	for wait := pushEvery; ; {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = pushEvery
		if err := a.pushPending(ctx, time.Now().UTC().Add(-pushDelay)); err != nil {
			log.Printf("notificações: %v", err)
			wait = pushBackoff
		}
	}
}

var pushText = map[db.RequestsKind]string{
	db.RequestsKindPermission: "O agente pede permissão para continuar.",
	db.RequestsKindQuestion:   "O agente tem uma pergunta.",
	db.RequestsKindPlan:       "O plano está pronto para você aprovar.",
	db.RequestsKindFinished:   "O agente terminou.",
	db.RequestsKindFailure:    "O agente parou por causa de uma falha.",
	db.RequestsKindComment:    "Há comentários novos no PR.",
}

// pushPending envia o que foi criado até o momento indicado. Comandos e perguntas não saem daqui: só os títulos.
func (a *App) pushPending(ctx context.Context, until time.Time) error {
	since := until.Add(-pushWindow)
	requests, err := a.q.ListRequestsToPush(ctx, db.ListRequestsToPushParams{Since: since, Until: until})
	if err != nil {
		return err
	}
	actions, err := a.q.ListActionsToPush(ctx, db.ListActionsToPushParams{Since: since, Until: until})
	if err != nil || len(requests)+len(actions) == 0 {
		return err
	}
	all, byUser, err := a.pushTargets(ctx)
	if err != nil {
		return err
	}
	for _, r := range requests {
		n := notification{r.ID, r.ProjectName + ": " + r.ItemTitle, pushText[r.Kind], fmt.Sprintf("/?item=%d", r.ItemID)}
		if _, err := a.notify(ctx, all, n); err != nil {
			return err
		}
		if err := a.q.MarkRequestPushed(ctx, r.ID); err != nil {
			return err
		}
	}
	proposals := map[int64][]int64{} // as de um usuário vão em uma notificação só
	for _, ac := range actions {
		proposals[ac.UserID] = append(proposals[ac.UserID], ac.ID)
	}
	for userID, ids := range proposals {
		text := "Há uma proposta esperando sua confirmação."
		if len(ids) > 1 {
			text = fmt.Sprintf("Há %d propostas esperando sua confirmação.", len(ids))
		}
		if _, err := a.notify(ctx, byUser[userID], notification{fmt.Sprintf("actions-%d", ids[0]), "Assistente", text, "/assistente"}); err != nil {
			return err
		}
		for _, id := range ids {
			if err := a.q.MarkActionPushed(ctx, id); err != nil {
				return err
			}
		}
	}
	return nil
}
