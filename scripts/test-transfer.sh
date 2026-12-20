#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ -d /opt/homebrew/opt/libpq/bin ]]; then export PATH="/opt/homebrew/opt/libpq/bin:$PATH"; fi
export NETWORK_TEST_ISOLATION="${NETWORK_TEST_ISOLATION:-development}"
export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
work=$(mktemp -d)
containers=()
cleanup(){ rm -rf -- "$work"; for id in "${containers[@]}"; do docker stop -t 2 "$id" >/dev/null; done; }
trap cleanup EXIT
export NETWORK_TEST_AGENT="$work/shop-node"
go build -o "$NETWORK_TEST_AGENT" ./cmd/shop-node
for side in SOURCE TARGET; do
 id=$(docker run --rm -d -e POSTGRES_PASSWORD -e POSTGRES_DB=shop_network_test -p 127.0.0.1::5432 postgres:17-alpine)
 containers+=("$id")
 port=$(docker port "$id" 5432/tcp | cut -d: -f2)
 export "NETWORK_${side}_URL=postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$port/shop_network_test?sslmode=disable"
done
for id in "${containers[@]}"; do
 for i in {1..60}; do if docker exec "$id" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi; sleep 0.5; done
done
go test -count=1 -run '^TestTransferNodes$' -v .
