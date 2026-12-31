#!/usr/bin/env bash
# Remove os serviços. O banco, os backups e as configurações ficam.
set -euo pipefail
units=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user
systemctl --user disable --now iapm-server.service iapm-runner.service iapm-backup.timer
rm -f "$units"/iapm-{server,runner,backup}.service "$units/iapm-backup.timer"
systemctl --user daemon-reload
