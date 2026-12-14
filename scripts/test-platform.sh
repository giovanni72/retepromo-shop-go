#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
command -v pg_dump >/dev/null
command -v pg_restore >/dev/null
work=$(mktemp -d)
pw=$(openssl rand -hex 18)
id=$(docker run -d --rm -p 127.0.0.1::5432 -e POSTGRES_PASSWORD="$pw" -e POSTGRES_DB=retepromo_platform_test --tmpfs /var/lib/postgresql/data postgres:17-alpine)
trap 'docker stop "$id" >/dev/null; rm -f "$work/shop-recovery"; rmdir "$work"' EXIT
port=$(docker port "$id" 5432/tcp | cut -d: -f2)
for i in {1..30}; do
    docker exec "$id" pg_isready -h 127.0.0.1 -U postgres >/dev/null && break
    sleep 1
done
export RP_PLATFORM_TEST_URL="postgres://postgres:$pw@127.0.0.1:$port/retepromo_platform_test?sslmode=disable"
export RP_RECOVERY_BIN="$work/shop-recovery"
go build -o "$RP_RECOVERY_BIN" ./cmd/shop-recovery
go test -count=1 -race ./internal/platform
