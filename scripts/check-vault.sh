#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$HOME/.local/share/rp-shop"
export PATH="$PWD/pg-client/bin:/usr/lib/postgresql/17/bin:$PATH"
source vault/settings
export RESTIC_REPOSITORY=$SHOPS_RESTIC_REPOSITORY RESTIC_PASSWORD_FILE=$SHOPS_RESTIC_PASSWORD_FILE
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
restic --no-cache check --read-data
restic --no-cache snapshots --host "$SHOPS_BACKUP_NODE" --json > "$work/list"
python3 - "$work/list" > "$work/latest" <<'PY'
import json, sys
latest = {}
for item in json.load(open(sys.argv[1])):
    key = tuple(sorted(item["tags"]))
    if key not in latest or item["time"] > latest[key]["time"]:
        latest[key] = item
if not latest:
    sys.exit("Deposito vuoto")
for item in latest.values():
    print(item["id"])
PY
while read -r id; do
    target="$work/$id"
    restic --no-cache restore "$id" --target "$target" --verify
    mapfile -d '' dumps < <(find "$target" -type f -name '*.dump' -print0)
    [[ ${#dumps[@]} == 1 ]]
    pg_restore --file=/dev/null "${dumps[0]}"
    echo "Dump verificato ${id:0:12}"
done < "$work/latest"
