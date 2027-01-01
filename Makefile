# Uso: make <alvo>
export BATUTA_TEST_DSN := root:test@tcp(127.0.0.1:3308)/?parseTime=true&loc=UTC&time_zone=%27%2B00%3A00%27

.PHONY: build server web runner check test lint fmt sqlc

build: web server

web:
	cd web && npm run build

server:
	cd server && go build -o ../bin/batuta ./cmd/batuta

runner:
	cd runner && npm start

.PHONY: install uninstall backup
install: build
	deploy/install.sh
uninstall:
	deploy/uninstall.sh
backup:
	deploy/backup.sh

# Batuta em um servidor, com HTTPS. Veja docs/servidor.md.
.PHONY: server-up server-password export
server-up:
	docker compose -f deploy/server/compose.yml up -d --build
server-password:
	docker compose -f deploy/server/compose.yml logs batuta | grep Senha
export:
	deploy/export.sh

# Aplicativo para celular. Requer o Flutter.
.PHONY: app check-app
app:
	cd app && flutter build apk --release
check-app:
	cd app && dart format --output=none --set-exit-if-changed . && flutter analyze && flutter test

# Imagem dos agentes isolados.
.PHONY: sandbox litellm
sandbox:
	docker build -t batuta-agent deploy/sandbox
# Vários provedores de IA em um endereço só. Antes, preencha deploy/litellm/.env e config.yaml.
litellm:
	docker network inspect batuta-agents >/dev/null 2>&1 || docker network create batuta-agents
	docker compose -f deploy/litellm/compose.yml up -d --wait

# Tudo o que precisa passar antes de um commit. Use `make -j check`.
check: lint test

test: test-server test-runner
lint: lint-server lint-runner lint-web

.PHONY: test-server test-runner lint-server lint-runner lint-web
test-server:
	docker compose --profile test up -d --wait mysql-test
	cd server && go test -race ./...
test-runner:
	cd runner && npm test
lint-server:
	cd server && test -z "$$(gofmt -l .)" && go vet ./... && go tool staticcheck ./...
lint-runner:
	cd runner && npm run lint
lint-web:
	cd web && npm run lint

fmt:
	cd server && gofmt -w .
	cd runner && npx prettier --write src
	cd web && npx prettier --write src

sqlc:
	docker run --rm -u $$(id -u):$$(id -g) -v "$(CURDIR)/server:/src" -w /src sqlc/sqlc:latest generate
