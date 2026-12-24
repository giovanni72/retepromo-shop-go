#!/bin/bash
set -euo pipefail
umask 077
test "$(hostname)" = vps-node-4-public
recipient=$(cat /etc/rp-dr.recipient)
db=$(runuser -u postgres -- psql -XAt -d rpnode -c "select id from managed_shops where domain='ripristino-lab.localhost'")
[[ $db =~ ^shop_[0-9a-f]{24}$ ]]
test "$(runuser -u postgres -- psql -XAt -d rpnode -c 'select count(*) from managed_shops')" = 1
svc(){ runuser -u retepromo -- env HOME=/home/retepromo XDG_RUNTIME_DIR=/run/user/$(id -u retepromo) "$@"; }
stage=$(mktemp -d)
units=(rp-shop-web rp-shop-schedule rp-shop-queue)
trap 'svc systemctl --user start "${units[@]}"; rm -rf -- "$stage"' EXIT
svc systemctl --user stop "${units[@]}"
runuser -u postgres -- pg_dumpall --roles-only | sed -E '/^(CREATE|ALTER) ROLE postgres[ ;]/d' | age -r "$recipient" >"$stage/roles.age"
for name in rpnode "$db";do
 runuser -u postgres -- pg_dump -Fc -C "$name" >"$stage/$name.dump"
 /usr/lib/postgresql/17/bin/pg_restore -l "$stage/$name.dump" >/dev/null
done
chown retepromo "$stage"/*
chown retepromo "$stage"
svc bash -euo pipefail -c '
cd ~/.local/share/rp-shop
. ./vault/env
tar -cf - store.env shops.env vault/password |age -r "$2" >"$1/config.age"
restic backup --tag automatic-node --host vps-node-4-public "$1" bin shops modules media module-publishers control/releases control/current control/activation.json release.pub.pem distribution-*.json --exclude "*.sock" --exclude "bin/renew"
' bash "$stage" "$recipient"
svc systemctl --user start "${units[@]}"
trap - EXIT
rm -rf -- "$stage"
svc bash -ec 'cd ~/.local/share/rp-shop; . ./vault/env; restic check --read-data'
