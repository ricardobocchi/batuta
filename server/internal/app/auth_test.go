package app

import (
	"fmt"
	"net/http"
	"testing"
)

func TestAccessControl(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.do("POST", "/api/users", map[string]string{"username": "ana", "password": "curta"}, 400)
	uid := e.do("POST", "/api/users", map[string]string{"username": "ana", "password": testPassword}, 201)["id"]
	rootCookie := e.cookie

	e.cookie = ""
	e.do("GET", "/api/items", nil, 401)
	e.do("GET", "/api/runner/ws", nil, 401)
	e.login("ana", "senha errada!", 401)
	e.login("ana", testPassword, 200)
	anaCookie := e.cookie
	e.do("GET", "/api/users", nil, 403)
	e.do("POST", "/api/runners", map[string]string{"name": "x"}, 403)

	e.cookie = rootCookie
	e.do("PATCH", fmt.Sprintf("/api/users/%v", uid), map[string]bool{"disabled": true}, 204)
	e.cookie = anaCookie
	e.do("GET", "/api/items", nil, 401)
}

func TestRejectsRequestsWithoutCustomHeader(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	req, _ := http.NewRequest("POST", e.url+"/api/items", nil)
	req.Header.Set("Cookie", e.cookie)
	res, err := http.DefaultClient.Do(req)
	must(t, err)
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("status %d, esperado 403", res.StatusCode)
	}
}

func TestPasswordChangeEndsOtherSessions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	old := e.cookie
	e.do("POST", "/api/me/password", map[string]string{"current": testPassword, "next": "outra-senha-boa"}, 204)
	e.do("GET", "/api/me", nil, 200)
	e.cookie = old
	e.do("GET", "/api/me", nil, 401)
}
