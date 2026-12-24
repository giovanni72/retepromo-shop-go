exec 8>install.lock
flock -n 8
mkdir -p -m700 control/backups
if [ -e control/activation.json ]; then
    # SSH must finish copying stdin before the remote command returns.
    cat >/dev/null
    bin/shop-release deployment-status --root "$PWD/control" | python3 -c 'import json,sys
state=json.load(sys.stdin)
sys.exit(0 if not state["fenced"] and state["active"]["feed_sha256"]==sys.argv[1] else 1)' "$expected"
    exit 0
fi
tar --same-permissions --no-same-owner -xf -
chmod 700 modules
touch modules/activation.lock
mv registry.json modules/registry.json
python3 - <<'PY'
import json,secrets,pathlib
for m in json.load(open("modules/registry.json")):
    p=pathlib.Path("modules",m["id"]+".token")
    if not p.exists(): p.write_text(secrets.token_hex(32))
PY
bin/shop-release verify --key "$PWD/release.pub.pem" --directory "$candidate" >/dev/null
bin/shop-release verify-feed --channel "$channel" --feed "$feed" --key "$PWD/release.pub.pem" |grep -q "$expected"
(
set -a
. ./store.env
unset RELEASE_CONTROL_ROOT
cd "$candidate"
bin/retepromo migrate --force
)
bin/shop-release adopt --root "$PWD/control" --candidate "$candidate" --env "$PWD/store.env" --key "$PWD/release.pub.pem" --feed "$feed" --channel "$channel" --expect "$expected"
