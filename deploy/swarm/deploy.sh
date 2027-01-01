#!/usr/bin/env bash
# Publica ou atualiza o Batuta no Docker Swarm. Rode em um nó manager.
# Uso: deploy/swarm/deploy.sh [batuta-mudanca-….tar]   (o arquivo de `make export`, só na primeira vez)
set -euo pipefail
umask 077
file=${1:+$(realpath "$1")}
cd "$(dirname "$0")"

if [[ ! -e .env ]]; then
  cat >.env <<'ENV'
# A imagem, em um registro que todos os nós alcancem
BATUTA_IMAGE=
# Rede overlay do proxy que atende o domínio
BATUTA_PROXY_NETWORK=
# Nó que guarda o banco, como aparece em `docker node ls`
BATUTA_NODE=
BATUTA_STACK=batuta
ENV
  echo "Preencha deploy/swarm/.env e rode de novo." >&2
  exit 1
fi
set -a && . ./.env && set +a
: "${BATUTA_IMAGE:?preencha em deploy/swarm/.env}" "${BATUTA_PROXY_NETWORK:?preencha em deploy/swarm/.env}"
: "${BATUTA_NODE:?preencha em deploy/swarm/.env}" "${BATUTA_STACK:=batuta}"
docker node inspect "$BATUTA_NODE" >/dev/null
docker network inspect "$BATUTA_PROXY_NETWORK" >/dev/null

random() { od -An -N24 -tx1 /dev/urandom | tr -d ' \n'; }
if [[ ! -d secrets ]]; then
  tmp=$(mktemp -d ./secrets.XXXXXX)
  trap 'rm -rf "$tmp"' EXIT
  if [[ $file ]]; then
    tar -C "$tmp" -xf "$file" secret.key
  else
    head -c 32 /dev/urandom >"$tmp/secret.key"
  fi
  password=$(random)
  printf %s "$password" >"$tmp/mysql_password"
  random >"$tmp/mysql_root_password"
  cat >"$tmp/batuta.env" <<ENV
BATUTA_DSN=batuta:$password@tcp(mysql:3306)/batuta?parseTime=true&loc=UTC&time_zone=%27%2B00%3A00%27
# Opcionais. Forgejo: write:repository e write:issue.
BATUTA_FORGEJO_URL=
BATUTA_FORGEJO_TOKEN=
BATUTA_GITHUB_TOKEN=
# Notificações no aplicativo. Veja docs/aplicativo.md.
BATUTA_PUSH_URL=
BATUTA_PUSH_CHANNEL=
BATUTA_PUSH_KEY=
ENV
  mv "$tmp" secrets
fi

hash() { sha256sum "secrets/$1" | cut -c1-12; }
deploy() {
  BATUTA_REPLICAS=$1 HASH_ENV=$(hash batuta.env) HASH_KEY=$(hash secret.key) \
    HASH_MYSQL=$(hash mysql_password) HASH_ROOT=$(hash mysql_root_password) \
    docker stack deploy --with-registry-auth --detach=true -c stack.yml "$BATUTA_STACK"
}

if [[ $file ]]; then
  MYSQL_PWD=$(<secrets/mysql_root_password)
  export MYSQL_PWD
  sql() {
    docker run --rm -i -e MYSQL_PWD --network "${BATUTA_STACK}_internal" mysql:8.4 mysql -hmysql -uroot "$@"
  }
  cmp -s <(tar -xOf "$file" secret.key) secrets/secret.key ||
    { echo "A chave do arquivo é diferente da que está em deploy/swarm/secrets: este servidor já foi configurado." >&2; exit 1; }
  deploy 0
  echo "Esperando o banco…"
  for ((i = 0; ; i++)); do
    tables=$(sql -Ne "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'batuta'" 2>/dev/null) && break
    ((i < 60)) || { echo "O banco não respondeu. Veja: docker service ps ${BATUTA_STACK}_mysql" >&2; exit 1; }
    sleep 3
  done
  # Nunca sobrescreve dados, nem mistura o arquivo com tabelas de outra versão.
  [[ $tables == 0 ]] || { echo "Este banco já tem dados; a importação só vale para um vazio. Nada foi importado." >&2; deploy 1; exit 1; }
  tar -xOf "$file" banco.sql.gz | gunzip | sql batuta
  sql batuta -e "DELETE FROM user_sessions" # as sessões antigas não acompanham a mudança de endereço
fi
deploy 1
echo "Publicado. Acompanhe com: docker service logs -f ${BATUTA_STACK}_app"
