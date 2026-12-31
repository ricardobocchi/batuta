#!/usr/bin/env bash
# Remove os serviços. O banco, os backups e as configurações ficam.
set -euo pipefail
units=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user
systemctl --user disable --now batuta-server.service batuta-runner.service batuta-backup.timer
rm -f "$units"/batuta-{server,runner,backup}.service "$units/batuta-backup.timer"
systemctl --user daemon-reload
