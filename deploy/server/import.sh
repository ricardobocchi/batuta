#!/usr/bin/env bash
# Carrega em um servidor novo o arquivo gerado por deploy/export.sh.
set -euo pipefail
umask 077
file=$(realpath "${1:?uso: $0 <arquivo>}")
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tar -C "$tmp" -xf "$file" banco.sql.gz secret.key
gzip -t "$tmp/banco.sql.gz"

docker compose up -d --wait mysql
sql() { docker compose exec -T mysql sh -c 'MYSQL_PWD=$MYSQL_ROOT_PASSWORD exec mysql -uroot batuta "$@"' sh "$@"; }
# Nunca sobrescreve dados, nem mistura o arquivo com tabelas de outra versão.
if [[ $(sql -Ne "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'batuta'") != 0 ]]; then
  cat >&2 <<'MSG'
Este servidor já foi usado, e a importação só vale para um banco vazio.
Se não há nada nele que você queira guardar, apague tudo e importe de novo:
  docker compose -f deploy/server/compose.yml down --volumes
MSG
  exit 1
fi
gunzip -c "$tmp/banco.sql.gz" | sql
# As sessões antigas não acompanham a mudança de endereço.
sql -e "DELETE FROM user_sessions"
docker run --rm -i -v batuta-server_data:/data alpine:3 \
  sh -c 'cat >/data/secret.key && chown 65532:65532 /data/secret.key && chmod 600 /data/secret.key' <"$tmp/secret.key"
docker compose up -d --build
echo "Importado. Entre com o mesmo usuário e senha."
