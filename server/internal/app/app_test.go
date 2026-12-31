package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	ws "github.com/fasthttp/websocket"
	"github.com/gofiber/fiber/v3"
	"golang.org/x/crypto/bcrypt"
)

const testPassword = "senha-de-teste"

func TestMain(m *testing.M) {
	bcryptCost = bcrypt.MinCost
	os.Exit(m.Run())
}

// env é um servidor real, numa porta livre, com um banco descartável.
type env struct {
	t      *testing.T
	app    *App
	url    string
	cookie string
}

func newEnv(t *testing.T) *env { t.Helper(); return newForgeEnv(t, nil) }

func newForgeEnv(t *testing.T, fc Forges) *env {
	t.Helper()
	root := os.Getenv("BATUTA_TEST_DSN") // usuário com permissão de criar bancos, sem nome de banco
	if root == "" {
		t.Skip("defina BATUTA_TEST_DSN (use `make test`)")
	}
	name := fmt.Sprintf("batuta_test_%d", time.Now().UnixNano())
	admin, err := sql.Open("mysql", root)
	must(t, err)
	_, err = admin.Exec("CREATE DATABASE " + name + " CHARACTER SET utf8mb4")
	must(t, err)
	a, err := New(context.Background(), strings.Replace(root, "/?", "/"+name+"?", 1), false, fc, make([]byte, 32))
	must(t, err)
	_, err = a.Bootstrap(context.Background(), testPassword)
	must(t, err)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	srv := a.Fiber()
	go srv.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true})
	t.Cleanup(func() {
		srv.ShutdownWithTimeout(100 * time.Millisecond)
		a.Close()
		admin.Exec("DROP DATABASE " + name)
		admin.Close()
	})
	e := &env{t: t, app: a, url: "http://" + ln.Addr().String()}
	e.login("root", testPassword, 200)
	return e
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (e *env) do(method, path string, in any, want int, headers ...string) map[string]any {
	e.t.Helper()
	raw := e.raw(method, path, in, want, headers...)
	out := map[string]any{}
	json.Unmarshal(raw, &out)
	return out
}

func (e *env) list(path string) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	must(e.t, json.Unmarshal(e.raw("GET", path, nil, 200), &out))
	return out
}

func (e *env) raw(method, path string, in any, want int, headers ...string) []byte {
	e.t.Helper()
	b, _ := json.Marshal(in)
	req, _ := http.NewRequest(method, e.url+path, bytes.NewReader(b))
	req.Header.Set("X-BATUTA", "1")
	if e.cookie != "" {
		req.Header.Set("Cookie", e.cookie)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	must(e.t, err)
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		e.t.Fatalf("%s %s: status %d, esperado %d: %s", method, path, res.StatusCode, want, raw)
	}
	if c := res.Header.Get("Set-Cookie"); c != "" {
		e.cookie, _, _ = strings.Cut(c, ";")
	}
	return raw
}

func (e *env) login(u, p string, want int) {
	e.t.Helper()
	e.do("POST", "/api/login", map[string]string{"username": u, "password": p}, want)
}

// fakeRunner fala o protocolo do runner sem executar IA.
type fakeRunner struct {
	e     *env
	token string
	conn  *ws.Conn
}

func (r *fakeRunner) connect(runs, requests []string) {
	r.e.t.Helper()
	conn, _, err := ws.DefaultDialer.Dial(strings.Replace(r.e.url, "http", "ws", 1)+"/api/runner/ws", http.Header{"Authorization": {"Bearer " + r.token}})
	must(r.e.t, err)
	r.conn = conn
	r.e.t.Cleanup(func() { conn.Close() }) // também impede que o coletor de lixo feche a conexão no meio do teste
	r.send(map[string]any{"t": "hello", "profiles": []string{"claude-account"}, "runs": runs, "requests": requests})
	r.expect("welcome")
}

func (r *fakeRunner) send(v any) { r.e.t.Helper(); must(r.e.t, r.conn.WriteJSON(v)) }

func (r *fakeRunner) expect(kind string) map[string]any {
	r.e.t.Helper()
	r.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var m map[string]any
	must(r.e.t, r.conn.ReadJSON(&m))
	if m["t"] != kind {
		r.e.t.Fatalf("recebeu %v, esperado %s", m, kind)
	}
	return m
}

func (r *fakeRunner) emit(id string, m map[string]any) {
	r.e.t.Helper()
	m["id"] = id
	r.send(m)
	r.expect("ack")
}

// disconnect espera o servidor perceber a queda.
func (r *fakeRunner) disconnect() {
	r.e.t.Helper()
	r.conn.Close()
	for range 100 {
		if r.e.list("/api/runners")[0]["online"] == false {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.e.t.Fatal("o runner continua online")
}

func (e *env) seed() (r *fakeRunner, project, item int64) {
	e.t.Helper()
	rn := e.do("POST", "/api/runners", map[string]string{"name": "local"}, 201)
	r = &fakeRunner{e: e, token: rn["token"].(string)}
	project = int64(e.do("POST", "/api/projects", map[string]any{"name": "Loja", "repoPath": "/repo", "runnerId": rn["id"]}, 200)["id"].(float64))
	return r, project, e.item(project, "Corrigir login")
}

func (e *env) item(project int64, title string) int64 {
	e.t.Helper()
	return int64(e.do("POST", "/api/items", map[string]any{"projectId": project, "title": title}, 201)["id"].(float64))
}

func (e *env) start(r *fakeRunner, item int64) map[string]any {
	e.t.Helper()
	e.do("POST", fmt.Sprintf("/api/items/%d/messages", item), chat("faça"), 202)
	return r.expect("run")
}

func chat(text string) map[string]string {
	return map[string]string{"text": text, "profile": "claude-account"}
}

func id(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", n) }
