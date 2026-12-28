#!/usr/bin/env bash
# Run in the disposable SFTP and PostgreSQL lab.
set -euo pipefail
umask 077
: "${RP_LAB_BOX:?}" "${RP_LAB_DIR:?}" "${RP_LAB_DSN:?}"
export POSTGRES_PASSWORD=$(openssl rand -hex 24)
other=$(docker run --rm -d -e POSTGRES_PASSWORD -p 127.0.0.1::5432 postgres:17-alpine)
trap 'docker stop -t 1 "$other" >/dev/null' EXIT
port=$(docker port "$other" 5432/tcp | cut -d: -f2)
export RP_RECOVERY_DSN="postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$port/postgres?sslmode=disable"
go test -count=1 -p 1 ./internal/storagebox ./cmd/shop-release ./cmd/shop-recovery ./internal/shops . -run 'StorageBox|MigrationRemote|RemoteDeployment|TestBoxRecovery|TestWALFailure|TestNodeFiles'
root="$RP_LAB_DIR/.local/share/rp-shop"
mkdir -p "$root/vault" "$root/control/current/bin"
go build -o "$root/control/current/bin/shop-recovery" ./cmd/shop-recovery
printf 'SHOPS_RESTIC_REPOSITORY=%s\nSHOPS_RESTIC_PASSWORD_FILE=%s\nSHOPS_BACKUP_NODE=node1\n' "$RESTIC_REPOSITORY" "$RESTIC_PASSWORD_FILE" >"$root/vault/settings"
HOME="$RP_LAB_DIR" bash scripts/check-vault.sh
