mkdir -p vault
if test ! -f vault/password;then openssl rand -hex 48 >vault/password;fi
cat >vault/settings <<ENV
SHOPS_RESTIC_REPOSITORY=sftp:rp-vault:${vault_base}data
SHOPS_RESTIC_PASSWORD_FILE=$PWD/vault/password
SHOPS_BACKUP_NODE=$backup_node
SHOPS_BACKUP_HOME=$PWD
SHOPS_BACKUP_INITIAL_FULL=true
ENV
cat >vault/env <<'VARS'
. ./vault/settings
export RESTIC_REPOSITORY=$SHOPS_RESTIC_REPOSITORY RESTIC_PASSWORD_FILE=$SHOPS_RESTIC_PASSWORD_FILE
VARS
. ./vault/env
if ! restic cat config >/dev/null 2>&1; then restic init; fi
restic cat config >/dev/null
unit=$HOME/.config/systemd/user
mkdir -p "$unit/rp-shop-web.service.d"
printf '[Service]\nEnvironmentFile=%s/vault/settings\n' "$PWD" >"$unit/rp-shop-web.service.d/vault.conf"
mkdir -p "$unit/rp-shop-supervisor.service.d"
cp "$unit/rp-shop-web.service.d/vault.conf" "$unit/rp-shop-supervisor.service.d/vault.conf"
cat >vault/check <<'SCRIPT'
#!/bin/bash
set -euo pipefail
umask 077
cd ~/.local/share/rp-shop
. ./vault/env
restic check
SCRIPT
chmod 700 vault/check
printf '[Service]\nType=oneshot\nExecStart=%s/vault/check\n' "$PWD" >"$unit/rp-check.service"
printf '[Timer]\nOnCalendar=*-*-* 03:10:00\nPersistent=true\n[Install]\nWantedBy=timers.target\n' >"$unit/rp-check.timer"
export XDG_RUNTIME_DIR=/run/user/$(id -u)
systemctl --user daemon-reload
systemctl --user enable --now rp-check.timer
