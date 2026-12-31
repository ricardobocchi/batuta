#!/usr/bin/env bash
# Grava uma cópia completa do banco e mantém as mais recentes.
set -euo pipefail
umask 077 # o backup contém as conversas e os hashes de senha

root=$(cd "$(dirname "$0")/.." && pwd)
dir=${IAPM_BACKUPS:-$HOME/.local/share/iapm/backups}
keep=14
mkdir -p "$dir"
file=$dir/iapm-$(date +%Y%m%d-%H%M%S).sql.gz
trap 'rm -f "$file.part"' EXIT

# Só vira backup depois de terminar inteiro.
docker compose --project-directory "$root" exec -T mysql sh -c \
  'MYSQL_PWD=$MYSQL_ROOT_PASSWORD exec mysqldump -uroot --single-transaction --no-tablespaces --set-gtid-purged=OFF iapm' |
  gzip >"$file.part"
mv "$file.part" "$file"
echo "$file"

find "$dir" -maxdepth 1 -name 'iapm-*.sql.gz' | sort -r | tail -n +$((keep + 1)) | xargs -r -d '\n' rm --
