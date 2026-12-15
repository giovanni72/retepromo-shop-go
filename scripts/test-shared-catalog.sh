#!/usr/bin/env bash
# From the project root on a Mac with OrbStack, Ubuntu and PostgreSQL 17 image.
set -euo pipefail
lab=$(mktemp -d /private/tmp/rp-shared.XXXXXXXX)
container=
cleanup() {
  if [[ -n "$container" ]]; then docker stop -t 2 "$container" >/dev/null; fi
  rm -rf -- "$lab"
}
trap cleanup EXIT
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -c -o "$lab/check" ./tests/feature
openssl rand -hex 24 > "$lab/password"
export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(cat "$lab/password")
container=$(docker run --rm -d -e POSTGRES_PASSWORD -p 127.0.0.1::5432 postgres:17-alpine)
port=$(docker port "$container" 5432/tcp | cut -d: -f2)
for i in {1..60}; do
  if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
  sleep 0.5
done
orb -m ubuntu bash -ec '
cd tests/feature
export DATABASE_URL="postgres://postgres:$(cat "$1/password")@host.orb.internal:$2/rp_shared_lab?sslmode=disable"
export SHARED_LAB=1 DB_READ_HOSTS=""
exec "$1/check" -test.v -test.timeout 6m -test.run "^Test(SharedCatalog|CentralImport)"
' bash "/mnt/mac$lab" "$port"
