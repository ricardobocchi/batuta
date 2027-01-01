package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"batuta/internal/app"
	"batuta/internal/db"
	"batuta/internal/forge"
)

func main() {
	loadEnv(cmp.Or(os.Getenv("BATUTA_ENV_FILE"), ".env"))
	dsn := os.Getenv("BATUTA_DSN")
	if dsn == "" {
		log.Fatal("defina BATUTA_DSN (veja o README)")
	}
	addr := os.Getenv("BATUTA_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	forges, err := loadForges()
	if err != nil {
		log.Fatal(err)
	}
	key, err := loadKey()
	if err != nil {
		log.Fatal(err)
	}
	a, err := app.New(context.Background(), dsn, os.Getenv("BATUTA_SECURE_COOKIE") == "1", forges, key)
	if err != nil {
		log.Fatal(err)
	}
	a.RequireTwoFactor = os.Getenv("BATUTA_REQUIRE_2FA") == "1"
	a.TrustProxy = os.Getenv("BATUTA_TRUST_PROXY") == "1"
	if a.Pusher, err = loadPusher(); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 {
		if err := command(a, os.Args[1:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	pw, err := a.Bootstrap(context.Background(), os.Getenv("BATUTA_ROOT_PASSWORD"))
	if err != nil {
		log.Fatal(err)
	}
	if pw != "" {
		log.Printf("usuário root criado. Senha (mostrada só agora): %s", pw)
	}
	srv := a.Fiber()
	go a.SyncLoop(context.Background())
	go a.PushLoop(context.Background())
	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
		<-ch
		a.Close()
		os.Exit(0)
	}()
	log.Fatal(srv.Listen(addr))
}

// command executa uma tarefa de manutenção, em vez de iniciar o servidor.
func command(a *app.App, args []string) error {
	if len(args) != 2 {
		args = []string{"", ""}
	}
	switch args[0] {
	case "reset-2fa":
		if err := a.ResetTwoFactor(context.Background(), args[1]); err != nil {
			return err
		}
		log.Printf("verificação em duas etapas desativada para %s", args[1])
	case "test-push":
		n, err := a.TestPush(context.Background(), args[1])
		if err != nil {
			return err
		}
		log.Printf("notificação de teste entregue a %d aparelho(s) ou navegador(es) de %s", n, args[1])
	default:
		return errors.New("uso: batuta [reset-2fa <usuário> | test-push <usuário>]")
	}
	return nil
}

// loadEnv lê KEY=valor sem interpretar o conteúdo; o ambiente tem prioridade.
func loadEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	for s := bufio.NewScanner(f); s.Scan(); {
		k, v, ok := strings.Cut(s.Text(), "=")
		if ok && !strings.HasPrefix(k, "#") && os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}

func loadKey() ([]byte, error) {
	path := os.Getenv("BATUTA_KEY_FILE")
	if path == "" {
		path = "~/.local/share/batuta/secret.key"
	}
	path, err := expandHome(path)
	if err != nil {
		return nil, err
	}
	return app.LoadKey(path)
}

func expandHome(path string) (string, error) {
	rest, ok := strings.CutPrefix(path, "~/")
	if !ok {
		return path, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, rest), err
}

func loadForges() (app.Forges, error) {
	forges := app.Forges{}
	if url := os.Getenv("BATUTA_FORGEJO_URL"); url != "" {
		token, err := secret("BATUTA_FORGEJO_TOKEN")
		if err != nil {
			return nil, err
		}
		if forges[db.ProjectsForgeForgejo], err = forge.NewForgejo(url, token); err != nil {
			return nil, err
		}
	}
	token, err := secret("BATUTA_GITHUB_TOKEN")
	if err != nil {
		return nil, err
	}
	if token == "" && os.Getenv("BATUTA_GITHUB_CLI") == "1" {
		out, err := exec.Command("gh", "auth", "token").Output()
		if err != nil {
			return nil, fmt.Errorf("gh auth token: %w (faça login com `gh auth login`)", err)
		}
		token = strings.TrimSpace(string(out))
	}
	if token != "" {
		if forges[db.ProjectsForgeGithub], err = forge.NewGitHub(token); err != nil {
			return nil, err
		}
	}
	return forges, nil
}

func loadPusher() (*app.Pusher, error) {
	p := app.Pusher{URL: strings.TrimRight(os.Getenv("BATUTA_PUSH_URL"), "/"), Channel: os.Getenv("BATUTA_PUSH_CHANNEL"), AppID: os.Getenv("BATUTA_PUSH_APP")}
	if p.URL == "" {
		return nil, nil
	}
	if p.AppID == "" {
		p.AppID = "br.com.batuta.batuta"
	}
	var err error
	if p.Key, err = secret("BATUTA_PUSH_KEY"); err != nil {
		return nil, err
	}
	if p.Key == "" || p.Channel == "" {
		return nil, errors.New("BATUTA_PUSH_URL precisa de BATUTA_PUSH_KEY e BATUTA_PUSH_CHANNEL")
	}
	return &p, nil
}

// secret lê NOME ou, para não duplicar credenciais, o arquivo indicado em NOME_FILE.
func secret(name string) (string, error) {
	if v := os.Getenv(name); v != "" {
		return v, nil
	}
	path := os.Getenv(name + "_FILE")
	if path == "" {
		return "", nil
	}
	path, err := expandHome(path)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	return strings.TrimSpace(string(b)), err
}
