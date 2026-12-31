#!/usr/bin/env bash
# Instala o servidor, o runner e o backup diário como serviços do usuário no systemd.
# Pode ser repetido: rode de novo depois de mover o projeto ou de trocar a versão do Node.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
units=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user
[[ -x $root/bin/iapm ]] || { echo "rode make build antes" >&2; exit 1; }
[[ -f $root/.env ]] || { echo "crie o .env antes (veja o README)" >&2; exit 1; }

# O systemd não lê o perfil do shell; os serviços precisam achar as mesmas ferramentas que o terminal.
path=
for tool in node claude git gh docker; do
  bin=$(command -v "$tool") || continue
  dir=$(cd "$(dirname "$bin")" && pwd)
  [[ :$path: == *":$dir:"* ]] || path+=${path:+:}$dir
done
path+=:/usr/local/bin:/usr/bin:/bin
node=$(command -v node) || { echo "node não encontrado" >&2; exit 1; }

mkdir -p "$units"
service() { # nome, descrição, linhas de [Unit], linhas de [Service]
  cat >"$units/$1" <<UNIT
# Gerado por $root/deploy/install.sh
[Unit]
Description=$2
$3

[Service]
Environment="PATH=$path"
$4
UNIT
}
enabled=$'\n\n[Install]\nWantedBy=default.target'

# Insiste até o MySQL subir, porque um serviço do usuário não pode esperar pelo Docker.
service iapm-server.service "IA Project Manager: servidor" "StartLimitIntervalSec=0" \
  "WorkingDirectory=$root
ExecStart=\"$root/bin/iapm\"
Restart=on-failure
RestartSec=5$enabled"

service iapm-runner.service "IA Project Manager: runner dos agentes" \
  "ConditionPathExists=$root/runner/.env
StartLimitIntervalSec=0
After=iapm-server.service" \
  "WorkingDirectory=$root/runner
ExecStart=\"$node\" --import tsx src/main.ts
Restart=on-failure
RestartSec=5
# 78: falta configuração, e tentar de novo não resolve.
RestartPreventExitStatus=78
TimeoutStopSec=15$enabled"

service iapm-backup.service "IA Project Manager: backup do banco" "" \
  "Type=oneshot
ExecStart=\"$root/deploy/backup.sh\""

cat >"$units/iapm-backup.timer" <<UNIT
# Gerado por $root/deploy/install.sh
[Unit]
Description=IA Project Manager: backup diário do banco

[Timer]
OnCalendar=daily
Persistent=true

[Install]
WantedBy=timers.target
UNIT

systemctl --user daemon-reload
systemctl --user enable iapm-server.service iapm-runner.service iapm-backup.timer
systemctl --user restart iapm-server.service iapm-runner.service iapm-backup.timer
[[ -f $root/runner/.env ]] || echo "O runner começa quando runner/.env existir: systemctl --user start iapm-runner"
