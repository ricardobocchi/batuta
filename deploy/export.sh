#!/usr/bin/env bash
# Junta o banco e a chave de criptografia em um arquivo, para levar o Batuta a outro servidor.
set -euo pipefail
umask 077 # quem tiver este arquivo lê as variáveis secretas e as conversas
root=$(cd "$(dirname "$0")/.." && pwd)
key=${BATUTA_KEY_FILE:-$HOME/.local/share/batuta/secret.key}
[[ -f $key ]] || { echo "chave não encontrada: $key" >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
dump=$(BATUTA_BACKUPS=$tmp "$root/deploy/backup.sh")
mv "$dump" "$tmp/banco.sql.gz"
cp "$key" "$tmp/secret.key"
out=${1:-$PWD/batuta-mudanca-$(date +%Y%m%d-%H%M%S).tar}
tar -C "$tmp" -cf "$out" banco.sql.gz secret.key
echo "$out"
