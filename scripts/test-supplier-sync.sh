#!/usr/bin/env bash
# Run only against a fresh database inside a network-isolated container.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
GOOS=linux CGO_ENABLED=0 go test -trimpath -c -o "$work/sync.test" ./internal/platform
cp go.mod "$work/"
chmod 755 "$work" "$work/sync.test"
docker run --rm --network none --cpus=4 --memory=4g --memory-swap=4g \
    --user postgres -v "$work:/shop:ro" -w /shop --entrypoint sh \
    -e GOMAXPROCS=4 -e RP_SYNC_COUNT="${1:-0}" postgres:17-alpine -ec '
    initdb -D /tmp/pg --auth=trust --encoding=UTF8 --locale=C >/dev/null
    pg_ctl -D /tmp/pg -o "-h 127.0.0.1" -l /tmp/pg.log -w start >/dev/null
    createdb -h 127.0.0.1 retepromo_platform_test
    ./sync.test -test.run "^TestSupplierSync$" -test.v -test.timeout=3h
    cat /sys/fs/cgroup/memory.events
    echo "container_peak_bytes=$(cat /sys/fs/cgroup/memory.peak)"
    '
