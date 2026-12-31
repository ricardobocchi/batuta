// Package forge é um cliente mínimo das APIs do Forgejo e do GitHub, que são quase iguais.
package forge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Client struct {
	name string // como aparece nas mensagens
	web  string
	api  string
	auth string
	http *http.Client
	gh   bool
}

// NewGitHub usa o github.com.
func NewGitHub(token string) (*Client, error) {
	if token == "" {
		return nil, errors.New("falta o token do GitHub")
	}
	return &Client{name: "GitHub", web: "https://github.com", api: "https://api.github.com", auth: "Bearer " + token, http: httpClient(), gh: true}, nil
}

func httpClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		// Um redirecionamento indica endereço errado; segui-lo poderia transformar POST em GET.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// NewForgejo recusa HTTP fora da máquina local: o token iria em texto puro.
func NewForgejo(base, token string) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("endereço do Forgejo inválido: %q", base)
	}
	if h := u.Hostname(); u.Scheme == "http" && h != "127.0.0.1" && h != "localhost" {
		return nil, errors.New("o endereço do Forgejo precisa usar https")
	}
	if token == "" {
		return nil, errors.New("falta o token do Forgejo")
	}
	return &Client{name: "Forgejo", web: u.String(), api: u.String() + "/api/v1", auth: "token " + token, http: httpClient()}, nil
}

func (c *Client) URL() string { return c.web }

type Error struct {
	Service string
	Status  int
	Message string
}

func (e *Error) Error() string {
	switch e.Status {
	case http.StatusUnauthorized:
		return "o " + e.Service + " recusou o token"
	case http.StatusForbidden:
		return "o token do " + e.Service + " não tem permissão para isso: " + e.Message
	case http.StatusNotFound:
		return "não encontrado no " + e.Service + " (repositório errado ou token sem acesso)"
	}
	return fmt.Sprintf("%s respondeu %d: %s", e.Service, e.Status, e.Message)
}

func IsStatus(err error, status int) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == status
}

// ErrOffline indica que o serviço não respondeu.
var ErrOffline = errors.New("sem conexão com o serviço de git")

type User struct {
	Login string `json:"login"`
}

type Issue struct {
	Number  int64  `json:"number"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	State   string `json:"state"`
	HTMLURL string `json:"html_url"`
	User    User   `json:"user"`
	Labels  []struct {
		Name string `json:"name"`
	} `json:"labels"`
	PullRequest *struct{} `json:"pull_request,omitempty"` // o GitHub lista PRs como issues
}

type Comment struct {
	Body      string    `json:"body"`
	User      User      `json:"user"`
	CreatedAt time.Time `json:"created_at"`
}

type Pull struct {
	Number         int64  `json:"number"`
	Title          string `json:"title"`
	Body           string `json:"body"`
	State          string `json:"state"`
	Merged         bool   `json:"merged"`
	HTMLURL        string `json:"html_url"`
	Comments       int64  `json:"comments"`
	ReviewComments int64  `json:"review_comments"`
}

type Review struct {
	ID       int64           `json:"id"`
	State    string          `json:"state"`
	Body     string          `json:"body"`
	User     User            `json:"user"`
	Comments []ReviewComment `json:"comments,omitempty"`
}

type ReviewComment struct {
	Path     string `json:"path"`
	Body     string `json:"body"`
	DiffHunk string `json:"diff_hunk"`
	User     User   `json:"user"`
}

type NewPull struct {
	Base  string `json:"base"`
	Head  string `json:"head"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*/[A-Za-z0-9_-][A-Za-z0-9._-]*$`)

// ValidRepo confere o formato dono/nome, que entra no caminho das URLs.
func ValidRepo(repo string) bool { return repoPattern.MatchString(repo) }

const (
	pageSize = 50
	maxPages = 40
)

func (c *Client) OpenIssues(ctx context.Context, repo string) ([]Issue, error) {
	if !c.gh {
		return pages[Issue](ctx, c, "/repos/"+repo+"/issues?state=open&type=issues")
	}
	all, err := pages[Issue](ctx, c, "/repos/"+repo+"/issues?state=open")
	return slices.DeleteFunc(all, func(i Issue) bool { return i.PullRequest != nil }), err
}

type Repo struct {
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	HTMLURL       string `json:"html_url"`
	SSHURL        string `json:"ssh_url"`
	CloneURL      string `json:"clone_url"`
}

func (c *Client) Repository(ctx context.Context, repo string) (Repo, error) {
	return get[Repo](ctx, c, "/repos/"+repo)
}

// CreateRepo cria o repositório já com um commit, para existir um branch base.
func (c *Client) CreateRepo(ctx context.Context, repo string, private bool, description string) (Repo, error) {
	owner, name, _ := strings.Cut(repo, "/")
	in := map[string]any{"name": name, "private": private, "description": description, "auto_init": true}
	if !c.gh {
		in["default_branch"] = "main"
	}
	var out Repo
	err := c.do(ctx, http.MethodPost, "/orgs/"+owner+"/repos", in, &out)
	if !IsStatus(err, http.StatusNotFound) {
		return out, err
	}
	// Não é organização. Confere a conta antes: a API criaria em nome do dono do token, seja ele quem for.
	me, err := get[User](ctx, c, "/user")
	if err != nil {
		return out, err
	}
	if !strings.EqualFold(me.Login, owner) {
		return out, &Error{Service: c.name, Status: http.StatusForbidden, Message: owner + " não é uma organização acessível nem a conta deste token"}
	}
	return out, c.do(ctx, http.MethodPost, "/user/repos", in, &out)
}

// Repos lista os repositórios que o token alcança.
func (c *Client) Repos(ctx context.Context) ([]Repo, error) {
	if c.gh {
		return pages[Repo](ctx, c, "/user/repos?sort=full_name")
	}
	// /user/repos exigiria também o escopo read:user, que um token só de repositórios não tem.
	return pagesOf(func(page int) ([]Repo, error) {
		r, err := get[struct{ Data []Repo }](ctx, c, fmt.Sprintf("/repos/search?page=%d&limit=%d", page, pageSize))
		return r.Data, err
	}, c.name)
}

func (c *Client) Issue(ctx context.Context, repo string, n int64) (Issue, error) {
	return get[Issue](ctx, c, fmt.Sprintf("/repos/%s/issues/%d", repo, n))
}

// Comments serve para issues e para a conversa do PR, que o Forgejo numera em conjunto.
func (c *Client) Comments(ctx context.Context, repo string, n int64) ([]Comment, error) {
	return get[[]Comment](ctx, c, fmt.Sprintf("/repos/%s/issues/%d/comments", repo, n))
}

func (c *Client) Pull(ctx context.Context, repo string, n int64) (Pull, error) {
	return get[Pull](ctx, c, fmt.Sprintf("/repos/%s/pulls/%d", repo, n))
}

// Reviews traz as revisões do PR com os comentários feitos em cada uma.
func (c *Client) Reviews(ctx context.Context, repo string, n int64) ([]Review, error) {
	path := fmt.Sprintf("/repos/%s/pulls/%d/reviews", repo, n)
	rs, err := pages[Review](ctx, c, path+"?")
	if err != nil {
		return nil, err
	}
	for i := range rs {
		if rs[i].Comments, err = get[[]ReviewComment](ctx, c, fmt.Sprintf("%s/%d/comments", path, rs[i].ID)); err != nil {
			return nil, err
		}
	}
	return rs, nil
}

// OpenPull cria o PR ou devolve o que já está aberto para o mesmo branch.
func (c *Client) OpenPull(ctx context.Context, repo string, p NewPull) (Pull, error) {
	var out Pull
	err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/pulls", p, &out)
	if c.gh && IsStatus(err, http.StatusUnprocessableEntity) {
		owner, _, _ := strings.Cut(repo, "/")
		q := url.Values{"state": {"open"}, "base": {p.Base}, "head": {owner + ":" + p.Head}}
		found, findErr := get[[]Pull](ctx, c, "/repos/"+repo+"/pulls?"+q.Encode())
		if findErr == nil && len(found) > 0 {
			return found[0], nil
		}
		return out, err // 422 por outro motivo, como nenhum commit novo
	}
	if IsStatus(err, http.StatusConflict) {
		return get[Pull](ctx, c, fmt.Sprintf("/repos/%s/pulls/%s/%s", repo, url.PathEscape(p.Base), url.PathEscape(p.Head)))
	}
	return out, err
}

func pages[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	return pagesOf(func(page int) ([]T, error) {
		return get[[]T](ctx, c, fmt.Sprintf("%s&page=%d&limit=%d&per_page=%d", path, page, pageSize, pageSize))
	}, c.name)
}

func pagesOf[T any](fetch func(page int) ([]T, error), service string) ([]T, error) {
	all := []T{}
	for page := 1; page <= maxPages; page++ {
		batch, err := fetch(page)
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
		// O servidor pode ter um limite menor que o pedido; só uma página vazia encerra.
		if len(batch) == 0 {
			return all, nil
		}
	}
	return nil, errors.New("resultados demais no " + service)
}

func get[T any](ctx context.Context, c *Client, path string) (T, error) {
	var out T
	err := c.do(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.api+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", c.auth)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w (%s): %v", ErrOffline, c.name, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("%w (%s): %v", ErrOffline, c.name, err)
	}
	if res.StatusCode >= 300 {
		var m struct {
			Message string
			Errors  []struct{ Message string }
		}
		_ = json.Unmarshal(raw, &m) // sem corpo legível, fica só o status
		for _, e := range m.Errors {
			m.Message = strings.TrimSpace(m.Message + " " + e.Message)
		}
		return &Error{Service: c.name, Status: res.StatusCode, Message: m.Message}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("resposta inesperada do %s: %w", c.name, err)
	}
	return nil
}
