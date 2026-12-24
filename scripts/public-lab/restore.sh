#!/usr/bin/env bash
source scripts/public-lab/orb.sh
orb list |awk '$1=="vps-node-4-public" && $2=="stopped"{ok=1} END{exit !ok}'
vm "$standby" 'test "$(hostname)" = vps-node-5-recovery; sudo install -d -m700 /root/restore/repo'
vm "$backup" 'sudo tar -cf - -C /srv/vault4/repo/data .' |vm "$standby" 'sudo tar -xf - -C /root/restore/repo'
vm "$hub" 'cat ~/.local/share/rp-shop/installer/recovery.pass' | vm "$standby" 'sudo install -m600 /dev/stdin /root/restore/password'
vm "$standby" 'sudo bash -es' <<'GUEST'
set -euo pipefail
cd /root/restore
export RESTIC_REPOSITORY=$PWD/repo RESTIC_PASSWORD_FILE=$PWD/password
test ! -e data
restic restore latest --host vps-node-4-public --tag lab-recovery --target data --verify
cd data
stage=$(dirname tmp/*/roles.sql)
root=/home/retepromo/.local/share/rp-shop
test ! -e "$root"
sha256sum -c "$stage/image.sha256"
test "$(find "$stage" -name '*.dump'|wc -l)" = 2
runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -d postgres <"$stage/roles.sql" >/dev/null
for file in "$stage"/*.dump;do
 runuser -u postgres -- pg_restore -e -C -d postgres <"$file"
done
install -d -o retepromo -g retepromo -m700 "$root"
cp -a bin shops media modules control store.env shops.env distribution-*.json release.pub.pem module-publishers "$root/"
cp -a home/retepromo/.config /home/retepromo/
chown -R retepromo:retepromo /home/retepromo/.local /home/retepromo/.config
cd "$root"
runuser -u retepromo -- touch control/activation.lock
runuser -u retepromo -- mkdir -m700 -p control/backups
runuser -u retepromo -- bin/shop-release verify --directory "$(readlink -f control/current)" --key "$root/release.pub.pem" >/dev/null
export XDG_RUNTIME_DIR=/run/user/$(id -u retepromo)
svc(){ runuser -u retepromo -- env HOME=/home/retepromo XDG_RUNTIME_DIR="$XDG_RUNTIME_DIR" systemctl --user "$@"; }
svc daemon-reload
svc start rp-shop-ssr rp-module-product-configurator rp-module-central-catalog rp-shop-web
curl --retry 12 --retry-delay 1 --retry-connrefused -fsS -H 'Host: ripristino-lab.localhost:8000' http://127.0.0.1:18081/ -o /dev/null
date -u
GUEST
