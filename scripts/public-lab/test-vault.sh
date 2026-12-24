#!/usr/bin/env bash
source scripts/public-lab/orb.sh
vm "$node" 'sudo -Hu retepromo bash -es' <<'TEST'
cd ~/.local/share/rp-shop
. ./vault/env
set -uo pipefail
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
cd "$tmp"
mkdir source
dd if=/dev/urandom of=source/image bs=1M count=1 status=none
echo first >source/order
restic backup --tag lab-cycle source >/dev/null
echo second >>source/order
restic backup --tag lab-cycle source |grep 'Added to the repository'
restic restore latest --tag lab-cycle --target "$tmp/restore" --verify
diff -r source "$tmp/restore/source"
restic check --read-data |tail -1
# A separate repository for fault injection. No production pack is touched.
export RESTIC_REPOSITORY=$tmp/broken
restic init >/dev/null
restic backup source >/dev/null
pack=$(find broken/data -type f |head -1)
chmod u+w "$pack"
dd if=/dev/zero of="$pack" conv=notrunc bs=1 count=32 status=none
if restic check --read-data >error.log 2>&1;then exit 1;fi
grep -Ei 'error|invalid' error.log |tail -2
TEST
vm "$node" 'sudo unshare -m bash -es' <<'QUOTA'
set -eu
dir=$(mktemp -d)
trap 'cd /; umount "$dir"; rmdir "$dir"' EXIT
mount -t tmpfs -o size=2M tmpfs "$dir"
cd "$dir"
umask 077
openssl rand -hex 32 >password
export RESTIC_PASSWORD_FILE=$PWD/password RESTIC_REPOSITORY=$PWD/limited
dd if=/dev/zero of=fill bs=1M count=3 status=none 2>/dev/null || true
if timeout 10 restic --no-cache init >/dev/null 2>&1;then exit 1;fi
df -Pk . |awk 'END {exit $4>32}'
echo "Storage limit reached"
QUOTA
resume_sftp() { vm "$backup" 'sudo systemctl start ssh.socket ssh.service'; }
trap resume_sftp EXIT
vm "$backup" 'sudo systemctl stop ssh.socket ssh.service'
vm "$node" 'sudo -Hu retepromo bash -es' <<'FAIL'
cd ~/.local/share/rp-shop
. ./vault/env
if timeout 10 restic cat config >/dev/null;then exit 1;fi
FAIL
resume_sftp
trap - EXIT
vm "$node" 'sudo -Hu retepromo env XDG_RUNTIME_DIR=/run/user/$(id -u retepromo) systemctl --user start rp-check.service'
