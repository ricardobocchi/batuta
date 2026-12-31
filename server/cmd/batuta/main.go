package main

import (
	"bufio"
	"context"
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
	loadEnv(".env")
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
	pw, err := a.Bootstrap(context.Background(), os.Getenv("BATUTA_ROOT_PASSWORD"))
	if err != nil {
		log.Fatal(err)
	}
	if pw != "" {
		log.Printf("usuário root criado. Senha (mostrada só agora): %s", pw)
	}
	srv := a.Fiber()
	go a.SyncLoop(context.Background())
	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
		<-ch
		a.Close()
		os.Exit(0)
	}()
	log.Fatal(srv.Listen(addr))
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
