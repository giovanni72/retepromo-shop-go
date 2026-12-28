mkdir -p vault
if test ! -f vault/password;then openssl rand -hex 48 >vault/password;fi
cat >vault/settings <<ENV
SHOPS_RESTIC_REPOSITORY=sftp:rp-vault:${vault_base}data
SHOPS_RESTIC_PASSWORD_FILE=$PWD/vault/password
SHOPS_RESTIC_TMPDIR=/run/rpbackup
SHOPS_BACKUP_NODE=$backup_node
SHOPS_BACKUP_HOME=$PWD
SHOPS_BACKUP_INITIAL_FULL=true
ENV
cat >vault/env <<'VARS'
. ./vault/settings
findmnt -rn -M "$SHOPS_RESTIC_TMPDIR" -t tmpfs >/dev/null || return 1
test "$(stat -c '%u:%a' "$SHOPS_RESTIC_TMPDIR")" = "$(id -u):700" || return 1
export SHOPS_RESTIC_REPOSITORY SHOPS_RESTIC_PASSWORD_FILE SHOPS_RESTIC_TMPDIR SHOPS_BACKUP_NODE
export TMPDIR=$SHOPS_RESTIC_TMPDIR RESTIC_PACK_SIZE=4
export RESTIC_REPOSITORY=$SHOPS_RESTIC_REPOSITORY RESTIC_PASSWORD_FILE=$SHOPS_RESTIC_PASSWORD_FILE
vault_restic(){ restic --no-cache --pack-size 4 -o sftp.connections=1 "$@"; }
VARS
. ./vault/env
if ! vault_restic cat config >/dev/null 2>&1; then vault_restic init; fi
vault_restic cat config >/dev/null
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
exec 8<"$RESTIC_PASSWORD_FILE"
flock -w 5 8
vault_restic check
SCRIPT
chmod 700 vault/check
printf '[Service]\nType=oneshot\nTimeoutStartSec=10min\nExecStart=%s/vault/check\n' "$PWD" >"$unit/rp-check.service"
printf '[Timer]\nOnCalendar=*-*-* 08:10:00 UTC\nPersistent=true\n[Install]\nWantedBy=timers.target\n' >"$unit/rp-check.timer"
export XDG_RUNTIME_DIR=/run/user/$(id -u)
systemctl --user daemon-reload
systemctl --user enable --now rp-check.timer
