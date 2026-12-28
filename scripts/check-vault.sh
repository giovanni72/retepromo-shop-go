#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$HOME/.local/share/rp-shop"
export PATH="$PWD/pg-client/bin:/usr/lib/postgresql/17/bin:$PATH"
source vault/settings
export SHOPS_RESTIC_REPOSITORY SHOPS_RESTIC_PASSWORD_FILE SHOPS_BACKUP_NODE
export RESTIC_REPOSITORY=$SHOPS_RESTIC_REPOSITORY RESTIC_PASSWORD_FILE=$SHOPS_RESTIC_PASSWORD_FILE
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
restic --no-cache check --read-data
restic --no-cache snapshots --host "$SHOPS_BACKUP_NODE" --json > "$work/list"
python3 - "$work/list" > "$work/latest" <<'PY'
import json, sys
latest = {}
for item in json.load(open(sys.argv[1])):
    key = tuple(sorted(item.get("tags") or []))
    if "pending" in key:
        continue
    if key not in latest or item["time"] > latest[key]["time"]:
        latest[key] = item
if not latest:
    sys.exit("Deposito vuoto o senza copie completate")
for key, item in latest.items():
    source="legacy"
    if "verified" in key:
        source=item["paths"][0].split("/")[-1]
        if source not in ("database.dump","files.tar","complete.rp"):
            sys.exit("Formato non riconosciuto")
    print(item["id"],source)
PY
while read -r id source; do
    if [[ "$source" == legacy ]]; then
        path=$(restic --no-cache ls --json "$id" | python3 -c '
import sys,json
paths=[o["path"] for o in map(json.loads,sys.stdin) if o.get("type")=="file" and o["path"].endswith(".dump")]
if len(paths)!=1: sys.exit("Archivio legacy senza dump univoco")
print(paths[0])')
        restic --no-cache dump "$id" "$path" | pg_restore --file=/dev/null
    else
        control/current/bin/shop-recovery box --snapshot "$id" --source "$source" --verify
    fi
    echo "Verificato ${id:0:12}"
done < "$work/latest"
