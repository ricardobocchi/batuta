#!/usr/bin/env bash
# Grava uma cópia completa do banco e mantém as mais recentes.
set -euo pipefail
umask 077 # o backup contém as conversas e os hashes de senha

root=$(cd "$(dirname "$0")/.." && pwd)
dir=${BATUTA_BACKUPS:-$HOME/.local/share/batuta/backups}
keep=14
mkdir -p "$dir"
file=$dir/batuta-$(date +%Y%m%d-%H%M%S).sql.gz
trap 'rm -f "$file.part"' EXIT

# Só vira backup depois de terminar inteiro.
# BATUTA_COMPOSE: outro compose.yml, como o de deploy/server. BATUTA_SERVICE: o serviço do banco no Swarm, neste nó.
if [[ ${BATUTA_SERVICE:-} ]]; then
  container=$(docker ps -q --filter "label=com.docker.swarm.service.name=$BATUTA_SERVICE")
  mysql=(docker exec -i "${container:?o banco não está neste nó}")
else
  mysql=(docker compose -f "${BATUTA_COMPOSE:-$root/compose.yml}" exec -T mysql)
fi
"${mysql[@]}" sh -c 'MYSQL_PWD=${MYSQL_ROOT_PASSWORD:-$(cat "$MYSQL_ROOT_PASSWORD_FILE")} exec mysqldump -uroot \
  --single-transaction --no-tablespaces --set-gtid-purged=OFF batuta' |
  gzip >"$file.part"
mv "$file.part" "$file"
echo "$file"

find "$dir" -maxdepth 1 -name 'batuta-*.sql.gz' | sort -r | tail -n +$((keep + 1)) | xargs -r -d '\n' rm --
