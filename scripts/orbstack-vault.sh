#!/usr/bin/env bash
# Run as the service user, once per application VM.
set -euo pipefail
umask 077
cd "$HOME/.local/share/rp-shop"
node=${1:?node}
root=${2:?mounted directory}
[[ "$node" =~ ^[a-z][a-z0-9-]{0,47}$ && "$root" =~ ^/Users/[a-zA-Z0-9._/-]+$ ]]
[[ -d /Users && ! -L "$root" ]]
command -v restic >/dev/null
mkdir -p "$root" vault
export RESTIC_REPOSITORY="$root/$node" RESTIC_PASSWORD_FILE="$PWD/vault/password"
if [[ ! -e "$RESTIC_PASSWORD_FILE" ]]; then
    [[ ! -e "$RESTIC_REPOSITORY" ]]
    (set -C; openssl rand -hex 48 > "$RESTIC_PASSWORD_FILE")
fi
[[ -f "$RESTIC_PASSWORD_FILE" && ! -L "$RESTIC_PASSWORD_FILE" && $(stat -c %a "$RESTIC_PASSWORD_FILE") == 600 ]]
if [[ ! -e "$RESTIC_REPOSITORY" ]]; then
    restic --no-cache init >/dev/null
fi
restic --no-cache cat config >/dev/null
if [[ -f vault/settings ]]; then
    grep -Fxq "SHOPS_RESTIC_REPOSITORY=$RESTIC_REPOSITORY" vault/settings
    grep -Fxq "SHOPS_BACKUP_NODE=$node" vault/settings
else
    printf '%s\n' "SHOPS_RESTIC_REPOSITORY=$RESTIC_REPOSITORY" \
      "SHOPS_RESTIC_PASSWORD_FILE=$RESTIC_PASSWORD_FILE" "SHOPS_BACKUP_NODE=$node" >vault/settings
fi
echo "Deposito verificato per $node"
