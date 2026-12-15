#!/usr/bin/env bash
set -euo pipefail
lab=$(mktemp -d /tmp/rpc.XXXXXXXX)
container=
worker=
cleanup() {
    if [[ -n "$worker" ]]; then kill "$worker" 2>/dev/null || true; wait "$worker" || true; fi
    if [[ -n "$container" ]]; then docker stop -t 2 "$container" >/dev/null; fi
    rm -rf -- "$lab"
}
trap cleanup EXIT
export CENTRAL_TEST_ROOT="$lab/modules"
go build -o "$lab/tool" ./cmd/shop-module
go build -o "$lab/module" ./modules/central-catalog
digest=$("$lab/tool" pack --id central-catalog --version 1.0.0 --executable "$lab/module" --output "$lab/central.rpmodule" | python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])')
"$lab/tool" install --root "$CENTRAL_TEST_ROOT" --artifact "$lab/central.rpmodule" --expect "$digest" >/dev/null
"$lab/tool" enable --root "$CENTRAL_TEST_ROOT" --id central-catalog >/dev/null
"$lab/tool" run --root "$CENTRAL_TEST_ROOT" --id central-catalog &
worker=$!
export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
container=$(docker run --rm -d -e POSTGRES_PASSWORD -p 127.0.0.1::5432 postgres:17-alpine)
for i in {1..60}; do
    if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
    sleep 0.5
done
port=$(docker port "$container" 5432/tcp | cut -d: -f2)
export SHARED_LAB=1 DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$port/rp_shared_lab?sslmode=disable"
go test -count=1 -v ./tests/feature -run '^TestCentralImport'
