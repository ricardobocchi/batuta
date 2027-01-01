package app

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakePusher responde como o pusherl e guarda o que recebeu.
func fakePusher(t *testing.T, e *env) (got chan map[string]any, status *int) {
	t.Helper()
	got, status = make(chan map[string]any, 10), new(int)
	*status = 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer chave" {
			w.WriteHeader(401)
			return
		}
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		m["path"] = r.URL.Path
		w.WriteHeader(*status)
		w.Write([]byte(`{"id":"1","sent":1,"failed":0}`))
		got <- m
	}))
	t.Cleanup(srv.Close)
	e.app.Pusher = &Pusher{URL: srv.URL, Key: "chave", Channel: "100", AppID: "app"}
	return got, status
}

func TestPushFollowsSessionAndPendingRequests(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx, device := context.Background(), map[string]any{"token": "fcm-1", "os": "android"}
	if e.do("POST", "/api/me/push", device, 200)["enabled"] != false {
		t.Fatal("sem configuração, as notificações ficam desligadas")
	}
	got, status := fakePusher(t, e)
	now := func() time.Time { return time.Now().UTC().Add(time.Second) }

	token := e.do("POST", "/api/login", map[string]string{"username": "root", "password": testPassword, "client": "app"}, 200)["token"].(string)
	bearer := []string{"Authorization", "Bearer " + token}
	e.do("POST", "/api/me/push", map[string]any{"token": "x", "os": "windows"}, 400, bearer...)
	*status = 404
	e.do("POST", "/api/me/push", device, 502, bearer...)
	<-got
	*status = 200
	e.do("POST", "/api/me/push", device, 200, bearer...)
	reg := <-got
	address := reg["user_email"]
	if reg["path"] != "/api/register" || reg["device_token"] != "fcm-1" || address == "" {
		t.Fatalf("registro: %v", reg)
	}

	r, _, item := e.seed()
	r.connect(nil, nil)
	run := e.start(r, item)
	r.emit(id(1), map[string]any{"t": "request", "runId": run["runId"], "kind": "permission", "payload": map[string]any{"tool": "Bash", "input": map[string]any{"command": "segredo"}}})

	must(t, e.app.pushPending(ctx, time.Now().UTC().Add(-pushDelay)))
	if len(got) != 0 {
		t.Fatal("avisou antes da espera")
	}
	*status = 500
	if e.app.pushPending(ctx, now()) == nil {
		t.Fatal("a falha do servidor de notificações passou despercebida")
	}
	<-got
	*status = 200
	must(t, e.app.pushPending(ctx, now())) // tenta de novo
	n := <-got
	to, vars := n["users"].([]any), n["vars"].(map[string]any)
	if n["path"] != "/api/notify/100" || len(to) != 1 || to[0] != address || vars["title"] != "Loja: Corrigir login" {
		t.Fatalf("notificação: %v", n)
	}
	if b, _ := json.Marshal(n); strings.Contains(string(b), "segredo") {
		t.Fatal("o comando saiu na notificação")
	}
	must(t, e.app.pushPending(ctx, now()))
	if len(got) != 0 {
		t.Fatal("avisou duas vezes")
	}
	if sent, err := e.app.TestPush(ctx, "root"); err != nil || sent != 1 {
		t.Fatal(sent, err)
	}
	<-got

	// Encerrar a sessão do aparelho corta as notificações dele.
	e.do("POST", "/api/logout", nil, 204, bearer...)
	r.emit(id(2), map[string]any{"t": "request", "runId": run["runId"], "kind": "permission", "payload": map[string]any{}})
	must(t, e.app.pushPending(ctx, now()))
	if _, err := e.app.TestPush(ctx, "root"); err == nil || len(got) != 0 {
		t.Fatal("o aparelho continua registrado depois de sair")
	}
}

func TestPushGroupsProposalsForTheirOwner(t *testing.T) {
	t.Parallel()
	e, _, r, _ := forgeEnv(t)
	got, _ := fakePusher(t, e)
	e.do("POST", "/api/me/push", map[string]any{"token": "fcm-1", "os": "ios"}, 200)
	<-got
	r.connect(nil, nil)
	run := e.ask(r, "crie dois")
	for _, name := range []string{"acme/a", "acme/b"} {
		r.panel(run, "create_repository", map[string]any{"forge": "forgejo", "repo": name}, 200)
	}
	must(t, e.app.pushPending(context.Background(), time.Now().UTC().Add(time.Second)))
	n := <-got
	if n["vars"].(map[string]any)["message"] != "Há 2 propostas esperando sua confirmação." || len(got) != 0 {
		t.Fatalf("propostas: %v", n)
	}
}

func TestWebPushReachesTheBrowserUntilItLeaves(t *testing.T) {
	t.Parallel()
	e, ctx := newEnv(t), context.Background()
	status, got := 201, make(chan *http.Request, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		got <- r
	}))
	t.Cleanup(srv.Close)
	browser, err := ecdh.P256().GenerateKey(rand.Reader)
	must(t, err)
	enc := base64.RawURLEncoding
	sub := map[string]any{"endpoint": srv.URL + "/abc", "keys": map[string]string{"p256dh": enc.EncodeToString(browser.PublicKey().Bytes()), "auth": enc.EncodeToString(make([]byte, 16))}}
	e.do("POST", "/api/me/webpush", sub, 400) // endereço fora dos serviços conhecidos
	e.app.webPushAllowed = func(string) bool { return true }
	e.do("POST", "/api/me/webpush", sub, 204)
	if k, _ := e.do("GET", "/api/me/webpush", nil, 200)["publicKey"].(string); len(k) != 87 {
		t.Fatalf("chave pública: %q", k)
	}

	r, _, item := e.seed()
	r.connect(nil, nil)
	run := e.start(r, item)
	ask := func(n int) {
		r.emit(id(n), map[string]any{"t": "request", "runId": run["runId"], "kind": "permission", "payload": map[string]any{}})
	}
	ask(1)
	now := func() time.Time { return time.Now().UTC().Add(time.Second) }
	must(t, e.app.pushPending(ctx, now()))
	if h := (<-got).Header; !strings.HasPrefix(h.Get("Authorization"), "vapid t=") || h.Get("Content-Encoding") != "aes128gcm" {
		t.Fatalf("cabeçalhos: %v", h)
	}

	// Com o servidor dos aplicativos fora do ar, a nova tentativa não repete o aviso no navegador.
	app, pusher := fakePusher(t, e)
	e.do("POST", "/api/me/push", map[string]any{"token": "fcm-1", "os": "android"}, 200)
	<-app
	*pusher = 500
	ask(2)
	for range 2 {
		if e.app.pushPending(ctx, now()) == nil {
			t.Fatal("a falha passou despercebida")
		}
	}
	*pusher = 200
	must(t, e.app.pushPending(ctx, now()))
	if len(got) != 1 || len(app) != 3 {
		t.Fatalf("navegador: %d, aplicativo: %d", len(got), len(app))
	}
	<-got

	status = 410 // o usuário revogou a permissão no navegador
	ask(3)
	must(t, e.app.pushPending(ctx, now()))
	<-got
	ask(4)
	must(t, e.app.pushPending(ctx, now()))
	if len(got) != 0 {
		t.Fatal("continuou avisando um navegador que saiu")
	}
}

func TestWebPushOnlyCallsKnownServices(t *testing.T) {
	for endpoint, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/x":                true,
		"https://updates.push.services.mozilla.com/wpush/v2/x": true,
		"https://jmt17.google.com/fcm/send/x":                  true,
		"https://web.push.apple.com/x":                         true,
		"http://fcm.googleapis.com/x":                          false,
		"https://fcm.googleapis.com.exemplo.com/x":             false,
		"https://fcm.googleapis.com:8443/x":                    false,
		"https://exemplo.com/?a=.push.apple.com":               false,
		"https://127.0.0.1/x":                                  false,
	} {
		if webPushAllowed(endpoint) != want {
			t.Errorf("%s: esperado %v", endpoint, want)
		}
	}
}
