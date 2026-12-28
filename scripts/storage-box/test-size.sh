#!/usr/bin/env bash
# Run only under scripts/test-storage-box.sh. No production config is mounted.
set -euo pipefail
umask 077
: "${RP_LAB_BOX:?}" "${RP_LAB_DIR:?}"
case "${RP_LAB_LARGE:=32MiB}" in 32MiB|3GiB) ;; *) exit 2;; esac
work="$RP_LAB_DIR/size"
mkdir "$work"
export GOOS=linux CGO_ENABLED=0
go build -o "$work/shop-recovery" ./cmd/shop-recovery
go test -c -o "$work/test" ./internal/storagebox
cp "$RP_LAB_DIR/node2" "$work/identity"
cp "$RP_LAB_DIR/node2.pass" "$work/password"
printf '[127.0.0.1]:23 ' >"$work/known_hosts"
docker exec "$RP_LAB_BOX" cat /etc/ssh/ssh_host_ed25519_key.pub >>"$work/known_hosts"
cat >"$work/ssh.conf" <<'CONF'
Host rp-vault
 HostName 127.0.0.1
 Port 23
 User node2
 IdentityFile /lab/identity
 BatchMode yes
 IdentitiesOnly yes
 StrictHostKeyChecking yes
 UserKnownHostsFile /lab/known_hosts
 GlobalKnownHostsFile /dev/null
CONF
chmod 600 "$work/identity" "$work/password" "$work/ssh.conf"
docker run --rm --network "container:$RP_LAB_BOX" --tmpfs /scratch:mode=0700,size=128m,nosuid,nodev,noexec \
 -v "$work:/lab:ro" -e RP_LAB_LARGE="$RP_LAB_LARGE" --entrypoint sh rp-storage-lab:local -ec '
 export PATH="/lab:$PATH" SHOPS_RESTIC_TMPDIR=/scratch SHOPS_RESTIC_SSH_CONFIG=/lab/ssh.conf
 export SHOPS_RESTIC_PASSWORD_FILE=/lab/password SHOPS_BACKUP_NODE=size-lab SHOPS_RESTIC_REPOSITORY=sftp:rp-vault:rp-size-synthetic
 export RESTIC_PASSWORD_FILE=/lab/password RESTIC_REPOSITORY=$SHOPS_RESTIC_REPOSITORY
 restic --no-cache -o "sftp.command=ssh -F /lab/ssh.conf -s rp-vault sftp" init >/dev/null
 /lab/test -test.v -test.timeout 30m -test.run "^TestLargeMediaRestore$"
'
