#!/usr/bin/env bash
# Provider simulation is outside both chroots in the disposable SFTP container.
set -euo pipefail
umask 077
: "${RP_LAB_BOX:?}" "${RP_LAB_DIR:?}"
test "$RESTIC_REPOSITORY" = sftp:node1:data
test "$RESTIC_PASSWORD_FILE" = "$RP_LAB_DIR/node1.pass"
test "$(docker inspect --format '{{.Config.Image}}' "$RP_LAB_BOX")" = rp-storage-lab:local
export RESTIC_REPOSITORY=sftp:node1:dr
fixture=$(openssl rand -hex 48)
restic --no-cache init >/dev/null
printf %s "$fixture" | restic --no-cache backup --stdin --stdin-filename fixture
docker exec "$RP_LAB_BOX" sh -ec '
 mkdir -m700 /provider
 cp -a /box/node1/repo/dr /provider/snapshot
'
if printf 'ls /provider/snapshot\n' | sftp -b - node1 >/dev/null 2>&1; then exit 1;fi
# Delete the synthetic namespace with only the permissions of this subaccount.
printf 'rename dr lost\n' | sftp -b - node1
if restic --no-cache cat config >/dev/null 2>&1; then exit 1;fi
docker exec "$RP_LAB_BOX" cp -a /provider/snapshot /box/node1/repo/recovered
export RESTIC_REPOSITORY=sftp:node1:recovered
restic --no-cache check --read-data
test "$(restic --no-cache dump latest /fixture)" = "$fixture"
echo 'Snapshot esterno al chroot verificato in un percorso nuovo'
