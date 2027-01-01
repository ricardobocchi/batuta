#!/usr/bin/env bash
# Cria o .env do servidor com senhas aleatórias. Uso: deploy/server/setup.sh batuta.exemplo.com
set -euo pipefail
umask 077
cd "$(dirname "$0")"
[[ ${1:-} =~ ^[A-Za-z0-9.-]+$ ]] || { echo "uso: $0 <domínio>" >&2; exit 1; }
[[ ! -e .env ]] || { echo "deploy/server/.env já existe; edite-o" >&2; exit 1; }
random() { od -An -N24 -tx1 /dev/urandom | tr -d ' \n'; }
cat >.env <<ENV
BATUTA_DOMAIN=$1
MYSQL_PASSWORD=$(random)
MYSQL_ROOT_PASSWORD=$(random)

# Opcionais. Forgejo: write:repository e write:issue.
BATUTA_FORGEJO_URL=
BATUTA_FORGEJO_TOKEN=
BATUTA_GITHUB_TOKEN=
# Notificações no celular. Veja docs/aplicativo.md.
BATUTA_PUSH_URL=
BATUTA_PUSH_CHANNEL=
BATUTA_PUSH_KEY=
ENV
echo "deploy/server/.env criado. Próximo passo: make server-up"
