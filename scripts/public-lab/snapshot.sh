#!/usr/bin/env bash
source scripts/public-lab/orb.sh
# Keep the recovery password outside both the source and the repository.
vm "$node" 'sudo cat /home/retepromo/.local/share/rp-shop/vault/password' |
 vm "$hub" 'cd ~/.local/share/rp-shop/installer; umask 077; if test -f recovery.pass;then cmp - recovery.pass; else cat >recovery.pass;fi'
vm "$node" 'sudo bash -es' <<'GUEST'
set -euo pipefail
test "$(hostname)" = vps-node-4-public
cd /home/retepromo/.local/share/rp-shop
db=$(runuser -u postgres -- psql -d rpnode -Atc "select id from managed_shops where domain='ripristino-lab.localhost'")
[[ $db =~ ^shop_[0-9a-f]{24}$ ]]
test "$(runuser -u postgres -- psql -d rpnode -Atc 'select count(*) from managed_shops')" = 1
svc(){ runuser -u retepromo -- env HOME=/home/retepromo XDG_RUNTIME_DIR=/run/user/$(id -u retepromo) "$@"; }
units=(rp-shop-web rp-shop-schedule rp-shop-queue)
trap 'svc systemctl --user start "${units[@]}"' EXIT
svc systemctl --user stop "${units[@]}"
umask 077
stage=$(svc mktemp -d)
trap 'svc systemctl --user start "${units[@]}"; rm -rf -- "$stage"' EXIT
runuser -u postgres -- pg_dumpall --roles-only | sed -E '/^(CREATE|ALTER) ROLE postgres[ ;]/d' >"$stage/roles.sql"
for name in rpnode "$db";do
 runuser -u postgres -- pg_dump -Fc -C "$name" >"$stage/$name.dump"
 /usr/lib/postgresql/17/bin/pg_restore -l "$stage/$name.dump" >/dev/null
done
sha256sum "shops/$db/media/lab.png" >"$stage/image.sha256"
chown retepromo "$stage"/*
svc bash -ec '. ./vault/env; restic backup --tag lab-recovery --host vps-node-4-public "$1" bin shops modules media store.env shops.env module-publishers control/releases control/current control/activation.json release.pub.pem distribution-*.json /home/retepromo/.config/systemd/user --exclude "*.sock" --exclude "rp-check.*" --exclude "rp-shop-web.service.d" --exclude "rp-shop-edge.service"; restic check --read-data' bash "$stage"
GUEST
