#!/usr/bin/env bash
# Disposable, loopback-only SFTP endpoint for OrbStack. No production profiles.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
work=$(mktemp -d /tmp/rpbox.XXXXXXXX)
box=
cleanup(){
  if [[ -n "$box" ]]; then docker stop -t 1 "$box" >/dev/null; fi
  rm -rf "$work"
}
trap cleanup EXIT
docker build -q -t rp-storage-lab:local - <<'IMAGE'
FROM postgres:17-alpine
RUN apk add --no-cache openssh-server openssh-client restic
IMAGE
for u in node1 node2; do
  ssh-keygen -q -N '' -t ed25519 -f "$work/$u"
  openssl rand -hex 48 > "$work/$u.pass"
done
box=$(docker run --rm -d -p 127.0.0.1::23 \
  --add-host node1.box.test:127.0.0.1 --add-host node2.box.test:127.0.0.1 \
  --entrypoint sh rp-storage-lab:local -ec '
ssh-keygen -A >/dev/null
mkdir /auth
for u in node1 node2; do
  adduser -D -h /repo -H "$u"
  passwd -d "$u" >/dev/null
  mkdir -p "/box/$u/repo"
  chown "$u" "/box/$u/repo"
done
exec /usr/sbin/sshd -De -p 23 -o AuthenticationMethods=publickey -o PasswordAuthentication=no -o AuthorizedKeysFile=/auth/%u -o DisableForwarding=yes -o ChrootDirectory=/box/%u -o "ForceCommand=internal-sftp -d /repo"')
port=$(docker port "$box" 23/tcp | cut -d: -f2)
for i in {1..50}; do
  if docker exec "$box" test -d /box/node2/repo; then break; fi
  sleep .1
done
printf '[127.0.0.1]:%s ' "$port" >"$work/hosts"
docker exec "$box" cat /etc/ssh/ssh_host_ed25519_key.pub >>"$work/hosts"
for u in node1 node2; do
  docker exec -i "$box" sh -c "cat >/auth/$u; chmod 644 /auth/$u" <"$work/$u.pub"
  cat >>"$work/config" <<SSH
Host $u
 HostName 127.0.0.1
 Port $port
 User $u
 IdentityFile $work/$u
 IdentitiesOnly yes
 IdentityAgent none
 BatchMode yes
 StrictHostKeyChecking yes
 UserKnownHostsFile $work/hosts
 GlobalKnownHostsFile /dev/null
SSH
done
printf '#!/bin/sh\nexec /usr/bin/ssh -F %s/config "$@"\n' "$work" >"$work/ssh"
printf '#!/bin/sh\nexec /usr/bin/sftp -F %s/config "$@"\n' "$work" >"$work/sftp"
chmod 700 "$work/ssh" "$work/sftp"
export PATH="$work:/opt/homebrew/opt/libpq/bin:$PATH"
for u in node2 node1; do
  export RESTIC_REPOSITORY="sftp:$u:data" RESTIC_PASSWORD_FILE="$work/$u.pass"
  restic --no-cache init >/dev/null
  restic --no-cache cat config >/dev/null
done
if RESTIC_PASSWORD_FILE="$work/node2.pass" restic --no-cache cat config >/dev/null 2>&1; then exit 1; fi
if /usr/bin/sftp -F "$work/config" -b /dev/null node2@node1 2>/dev/null; then exit 1; fi
docker exec "$box" test -f /box/node2/repo/data/config
docker exec "$box" test -f /box/node1/repo/data/config
echo "Due repository SFTP distinti verificati"
export RP_LAB_BOX="$box" RP_LAB_DIR="$work"
if [[ $# -gt 0 ]]; then "$@"; fi
