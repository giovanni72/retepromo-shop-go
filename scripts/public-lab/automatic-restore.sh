#!/bin/bash
source scripts/public-lab/orb.sh
target=vps-node-6-auto
vm "$target" 'test "$(hostname)" = vps-node-6-auto; test ! -e /home/retepromo/.local/share/rp-shop; sudo install -d -m700 /root/restore/repo'
vm "$backup" 'sudo systemctl start rp-seal; sudo bash -ec '\''cd /var/lib/rp-safe; tar -cf - -C "$(ls -d sealed-*|tail -1)" . '\''' |
 vm "$target" 'sudo tar -xf - -C /root/restore/repo'
trap 'orb stop vps-keys' EXIT
decrypt(){ vm "$target" "sudo bash -ec 'cd /root/restore; cat $1'" |vm vps-keys 'sudo age -d -i /root/rp-recovery.agekey'; }
decrypt repo/keys.age |vm "$target" 'sudo tar -xf - -C /root/restore vault/password'
vm "$target" 'sudo bash -es' <<'GUEST'
cd /root/restore
export RESTIC_REPOSITORY=$PWD/repo/data RESTIC_PASSWORD_FILE=$PWD/vault/password
test ! -e data
restic restore latest --host vps-node-4-public --tag automatic-node --target data --verify
test "$(find data/tmp -name '*.dump'|wc -l)" = 2
GUEST
decrypt 'data/tmp/*/config.age' |vm "$target" 'sudo tar -xf - -C /root/restore/data store.env shops.env'
vm "$target" 'sudo cmp - /root/restore/data/release.pub.pem' <"$HOME/.config/retepromo/keys/local-release-public.pem"
decrypt 'data/tmp/*/roles.age' |vm "$target" 'sudo -u postgres psql -X -v ON_ERROR_STOP=1 -d postgres >/dev/null'
vm "$target" 'sudo bash -es' <<'GUEST'
cd /root/restore/data
for file in tmp/*/*.dump;do
 runuser -u postgres -- pg_restore -e -C -d postgres <"$file"
done
root=/home/retepromo/.local/share/rp-shop
install -d -m700 -o retepromo -g retepromo "$root"
cp -a bin shops media modules control store.env shops.env distribution-*.json release.pub.pem module-publishers "$root/"
chown -R retepromo:retepromo /home/retepromo/.local
GUEST
{
 echo 'set -euo pipefail; umask 077; cd ~/.local/share/rp-shop; export XDG_RUNTIME_DIR=/run/user/$(id -u)'
 echo 'touch control/activation.lock; mkdir -p control/backups; bin/shop-release verify --directory "$(readlink -f control/current)" --key "$PWD/release.pub.pem" >/dev/null'
 sed 's/units=(rp-shop-ssr rp-shop-queue rp-shop-schedule rp-shop-web)/units=(rp-shop-ssr rp-shop-web)/;s/enable --now/start/' cmd/vps-installer/services.sh
 echo 'curl -fsS -H "Host: ripristino-lab.localhost:8000" http://127.0.0.1:18081/ -o /dev/null'
} |vm "$target" 'sudo -Hu retepromo bash -es'
bash scripts/public-lab/verify-data.sh "$target"
