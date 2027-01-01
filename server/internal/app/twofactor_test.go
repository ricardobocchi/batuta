package app

import (
	"context"
	"testing"
	"time"
)

// Vetores do RFC 6238, com os 6 últimos dígitos.
func TestTotpMatchesTheStandard(t *testing.T) {
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 20000000000: "353130"} {
		if got := totpCode([]byte("12345678901234567890"), totpStep(time.Unix(at, 0))); got != want {
			t.Errorf("%d: %s, esperado %s", at, got, want)
		}
	}
}

func (e *env) code(secret string, offset int64) string {
	e.t.Helper()
	b, err := base32Text.DecodeString(secret)
	must(e.t, err)
	return totpCode(b, totpStep(time.Now())+offset)
}

func TestTwoFactorLogin(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.app.RequireTwoFactor = true
	other := &env{t: t, app: e.app, url: e.url}
	other.login("root", testPassword, 200)

	if me := e.do("GET", "/api/me", nil, 200); me["setupRequired"] != true {
		t.Fatal(me)
	}
	e.do("GET", "/api/items", nil, 403)
	e.do("POST", "/api/me/2fa/setup", map[string]string{"password": "errada"}, 400)
	secret := e.do("POST", "/api/me/2fa/setup", map[string]string{"password": testPassword}, 200)["secret"].(string)
	e.do("POST", "/api/me/2fa/enable", map[string]string{"code": "000"}, 400)
	used := e.code(secret, -1)
	recovery := e.do("POST", "/api/me/2fa/enable", map[string]string{"code": used}, 200)["recoveryCodes"].([]any)
	e.list("/api/items")
	other.do("GET", "/api/me", nil, 401) // aberta só com a senha

	app := &env{t: t, app: e.app, url: e.url}
	in := map[string]string{"username": "root", "password": testPassword, "client": "app"}
	if r := app.do("POST", "/api/login", in, 200); r["needsCode"] != true || r["token"] != nil {
		t.Fatal(r)
	}
	in["code"] = used // cada código vale uma vez
	app.do("POST", "/api/login", in, 401)
	in["code"] = e.code(secret, 0)
	token := app.do("POST", "/api/login", in, 200)["token"].(string)
	if app.cookie != "" {
		t.Fatal("o aplicativo não deve receber cookie")
	}
	bearer := []string{"Authorization", "Bearer " + token}
	app.raw("GET", "/api/items", nil, 200, bearer...)

	in["code"] = recovery[0].(string)
	app.do("POST", "/api/login", in, 200)
	app.do("POST", "/api/login", in, 401)

	e.do("POST", "/api/me/sessions/end-others", nil, 204)
	app.raw("GET", "/api/items", nil, 401, bearer...)
	e.list("/api/items")

	must(t, e.app.ResetTwoFactor(context.Background(), "root"))
	e.do("GET", "/api/items", nil, 403)
}

func TestWrongCodesAreLimitedPerUser(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	secret := e.do("POST", "/api/me/2fa/setup", map[string]string{"password": testPassword}, 200)["secret"].(string)
	e.do("POST", "/api/me/2fa/enable", map[string]string{"code": e.code(secret, -1)}, 200)
	in := map[string]string{"username": "root", "password": testPassword, "code": "AAAAAAA"}
	for range maxFailures {
		e.do("POST", "/api/login", in, 401)
	}
	in["code"] = e.code(secret, 0)
	e.do("POST", "/api/login", in, 429)
}
