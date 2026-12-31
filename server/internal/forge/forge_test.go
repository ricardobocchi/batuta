package forge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func githubAt(t *testing.T, h http.HandlerFunc) *Client {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := NewGitHub("x")
	if err != nil {
		t.Fatal(err)
	}
	c.api = srv.URL
	return c
}

func TestGitHubListsIssuesWithoutPullRequests(t *testing.T) {
	c := githubAt(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "1" {
			w.Write([]byte("[]"))
			return
		}
		w.Write([]byte(`[{"number":1},{"number":2,"pull_request":{"url":"x"}}]`))
	})
	is, err := c.OpenIssues(context.Background(), "a/b")
	if err != nil || len(is) != 1 || is[0].Number != 1 {
		t.Fatalf("%v %v", is, err)
	}
}

func TestGitHubReusesOpenPullRequest(t *testing.T) {
	existing := true
	c := githubAt(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"message":"Validation Failed","errors":[{"message":"No commits between main and x"}]}`))
			return
		}
		if got := r.URL.Query().Get("head"); got != "org:batuta/1-x" {
			t.Errorf("head %q", got)
		}
		out := []Pull{}
		if existing {
			out = append(out, Pull{Number: 5})
		}
		json.NewEncoder(w).Encode(out)
	})
	p := NewPull{Base: "main", Head: "batuta/1-x"}
	if pr, err := c.OpenPull(context.Background(), "org/b", p); err != nil || pr.Number != 5 {
		t.Fatalf("%v %v", pr, err)
	}
	existing = false
	if _, err := c.OpenPull(context.Background(), "org/b", p); !IsStatus(err, 422) {
		t.Fatalf("esperava o erro original, veio %v", err)
	}
}

func TestForgejoRequiresHTTPSOutsideLocalhost(t *testing.T) {
	for url, ok := range map[string]bool{"https://git.example.com": true, "http://127.0.0.1:3000": true, "http://git.example.com": false, "git.example.com": false} {
		if _, err := NewForgejo(url, "x"); (err == nil) != ok {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func TestCreateRepoChecksOwnerBeforeUsingTheTokenAccount(t *testing.T) {
	created := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/user":
			w.Write([]byte(`{"login":"Ana"}`))
		case "POST /api/v1/user/repos":
			created = "user"
			w.Write([]byte(`{"full_name":"Ana/loja"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c, err := NewForgejo(srv.URL, "t")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateRepo(t.Context(), "outro/loja", true, ""); !IsStatus(err, http.StatusForbidden) || created != "" {
		t.Fatalf("criou em nome de outra conta: %v %q", err, created)
	}
	if r, err := c.CreateRepo(t.Context(), "ana/loja", true, ""); err != nil || r.FullName != "Ana/loja" {
		t.Fatal(r, err)
	}
}
