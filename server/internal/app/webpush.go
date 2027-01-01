package app

import (
	"context"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/gofiber/fiber/v3"

	"batuta/internal/db"
)

// vapid identifica este servidor nos serviços de notificação dos navegadores.
type vapid struct{ public, private string }

// newVapid deriva as chaves da chave do servidor: elas acompanham os dados em uma mudança de máquina.
func newVapid(key []byte) (vapid, error) {
	b, err := hkdf.Key(sha256.New, key, nil, "batuta web push", 32)
	if err != nil {
		return vapid{}, err
	}
	k, err := ecdh.P256().NewPrivateKey(b)
	if err != nil {
		return vapid{}, err
	}
	enc := base64.RawURLEncoding
	return vapid{enc.EncodeToString(k.PublicKey().Bytes()), enc.EncodeToString(b)}, nil
}

// O navegador informa o endereço de envio. Só os serviços conhecidos valem, para o servidor não chamar qualquer endereço.
var webPushHosts = []string{".googleapis.com", ".google.com", ".push.services.mozilla.com", ".notify.windows.com", ".push.apple.com"}

func webPushAllowed(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Port() != "" || u.User != nil {
		return false
	}
	for _, h := range webPushHosts {
		if u.Host == h || h[0] == '.' && strings.HasSuffix(u.Host, h) {
			return true
		}
	}
	return false
}

func (a *App) webPushKey(c fiber.Ctx) error { return c.JSON(fiber.Map{"publicKey": a.vapid.public}) }

// registerWebPush liga a inscrição do navegador à sessão. Sem endereço, desliga.
func (a *App) registerWebPush(c fiber.Ctx) error {
	in, err := body[webpush.Subscription](c)
	if err != nil {
		return err
	}
	p := db.SetWebPushParams{TokenHash: hashToken(sessionToken(c))}
	if in.Endpoint != "" {
		if len(c.Body()) > 2000 || !a.webPushAllowed(in.Endpoint) {
			return bad("este navegador usa um serviço de notificações desconhecido")
		}
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		s := string(b)
		p.WebPush = &s
	}
	if err := a.q.SetWebPush(c.Context(), p); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

var errGone = errors.New("o navegador cancelou a inscrição")

// sendWeb cifra a notificação para o navegador: o serviço que a entrega não lê o conteúdo.
func (a *App) sendWeb(ctx context.Context, subscription string, n notification) error {
	var s webpush.Subscription
	if err := json.Unmarshal([]byte(subscription), &s); err != nil {
		return err
	}
	b, err := json.Marshal(n)
	if err != nil {
		return err
	}
	res, err := webpush.SendNotificationWithContext(ctx, b, &s, &webpush.Options{
		HTTPClient: &pushClient, Subscriber: "https://github.com/ricardobocchi/batuta", TTL: 4 * 60 * 60, Urgency: webpush.UrgencyHigh,
		VAPIDPublicKey: a.vapid.public, VAPIDPrivateKey: a.vapid.private,
	})
	if err != nil {
		return err
	}
	res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return errGone
	case res.StatusCode >= 300:
		return fmt.Errorf("serviço de notificações do navegador: %d", res.StatusCode)
	}
	return nil
}

// sendBrowsers devolve quantos navegadores receberam. Uma falha em um não impede os outros.
func (a *App) sendBrowsers(ctx context.Context, subscriptions []string, n notification) int {
	sent := 0
	for _, s := range subscriptions {
		err := a.sendWeb(ctx, s, n)
		if errors.Is(err, errGone) {
			err = a.q.DeleteWebPush(ctx, &s)
		} else if err == nil {
			sent++
		}
		if err != nil {
			log.Printf("notificações: %v", err)
		}
	}
	return sent
}
