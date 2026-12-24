#!/usr/bin/env bash
source scripts/public-lab/orb.sh
bundle=${1:?directory with signed preview and feed}
seq=${2:?sequence}
expected=${3:?feed digest}
[[ $seq =~ ^[0-9]+$ && $expected =~ ^[a-f0-9]{64}$ ]]
vm "$node" 'sudo -Hu retepromo bash -ec '\''cd ~/.local/share/rp-shop; umask 077; cat >preview.tar.gz'\''' <"$bundle/preview.tar.gz"
vm "$node" "sudo -Hu retepromo tee /home/retepromo/.local/share/rp-shop/distribution-$seq.json.next >/dev/null" <"$bundle/distribution-$seq.json"
vm "$node" "sudo -Hu retepromo bash -es -- $seq $expected" <<'GUEST'
set -euo pipefail
test "$(hostname)" = vps-node-4-public
cd ~/.local/share/rp-shop
export XDG_RUNTIME_DIR=/run/user/$(id -u)
seq=$1
mkdir -p -m700 control/backups
feed=$PWD/distribution-$seq.json
bin/shop-release verify-feed --key "$PWD/release.pub.pem" --feed "$feed.next" --channel preview |grep -q "$2"
if test -e "$feed";then
 cmp "$feed.next" "$feed"
 unlink "$feed.next"
else
 mv "$feed.next" "$feed"
fi
bin/shop-release deployment-status --root "$PWD/control" | python3 -c 'import json,sys;s=json.load(sys.stdin);sys.exit(0 if not s["fenced"] and s["active"]["sequence"]<int(sys.argv[1]) else "Release non successiva o attivazione in corso")' "$seq"
opts=(--key "$PWD/release.pub.pem" --feed "$feed" --channel preview)
bin/shop-release verify-feed "${opts[@]}" |grep -q "$2"
if ! compgen -G "$PWD/control/releases/0.4.0-dev.$seq-linux-arm64-*" >/dev/null;then
 bin/shop-release stage --archive "$PWD/preview.tar.gz" --releases "$PWD/control/releases" "${opts[@]}" >/dev/null
fi
bin/shop-release check-backup --env "$PWD/store.env"
mapfile -t dirs < <(find "$PWD/control/releases" -mindepth 1 -maxdepth 1 -type d -name "0.4.0-dev.$seq-linux-arm64-*")
test "${#dirs[@]}" = 1
bin/shop-release verify --directory "${dirs[0]}" --key "$PWD/release.pub.pem" >/dev/null
core=(rp-shop-web rp-shop-schedule rp-shop-queue)
modules=(rp-shop-ssr rp-module-product-configurator rp-module-central-catalog)
resume(){
 if bin/shop-release deployment-status --root "$PWD/control" | grep -q '"fenced":false';then
  systemctl --user start "${modules[@]}"
  systemctl --user start "${core[@]}"
 fi
}
trap resume EXIT
systemctl --user stop "${core[@]}"
systemctl --user stop "${modules[@]}"
bin/shop-release activate --root "$PWD/control" --candidate "${dirs[0]}" --env "$PWD/store.env" "${opts[@]}" --expect "$2"
resume
trap - EXIT
pid=$(systemctl --user show -p MainPID --value rp-shop-web)
test "$(readlink /proc/$pid/exe)" = "${dirs[0]}/bin/retepromo"
curl --retry 10 --retry-connrefused --retry-delay 1 -fsS -H 'Host: retepromo.localhost:8000' http://127.0.0.1:18081/health/ready
GUEST
