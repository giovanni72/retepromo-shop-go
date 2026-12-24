#!/bin/bash
set -euo pipefail
umask 077
cd /var/lib/rp-safe
exec 9>.lock
flock -x 9
repo=/srv/vault4/repo/data
test -s "$repo/config"
test -s keys.age
empty(){ test -z "$(find "$repo/locks" -mindepth 1 -print -quit)"; }
empty
stage=$(mktemp -d .stage-XXXXXXXX)
trap 'rm -rf -- "$stage"' EXIT
# Never follow links supplied by the SFTP writer.
cp -a --reflink=auto --no-preserve=ownership "$repo" "$stage/data"
test -z "$(find "$stage/data" ! -type d ! -type f -print -quit)"
empty
cmp "$repo/config" "$stage/data/config"
diff -qr "$repo/snapshots" "$stage/data/snapshots"
cp keys.age "$stage/"
mv -T "$stage" "sealed-$(date -u +%Y%m%dT%H%M%S%N)"
trap - EXIT
