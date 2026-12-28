#!/usr/bin/env bash
# Run inside scripts/test-storage-box.sh
set -euo pipefail
: "${RP_LAB_BOX:?}"
export POSTGRES_PASSWORD=$(openssl rand -hex 24)
pg=$(docker run --rm -d -e POSTGRES_PASSWORD -p 127.0.0.1::5432 postgres:17-alpine)
trap 'docker stop -t 1 "$pg" >/dev/null' EXIT
port=$(docker port "$pg" 5432/tcp | cut -d: -f2)
export RP_LAB_DSN="postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$port/postgres?sslmode=disable"
for i in {1..50}; do
 if docker exec "$pg" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
 sleep .2
done
docker exec "$pg" psql -U postgres -v ON_ERROR_STOP=1 -c 'CREATE TABLE lab AS SELECT generate_series(1,10000) AS id; CREATE TABLE migrations AS SELECT 1 AS id; CREATE TABLE media_files(storage_key text, purging boolean)'
"$@"
