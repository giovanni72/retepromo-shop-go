#!/usr/bin/env bash
# Repeat the feature suite with two independently migrated shop databases.
set -euo pipefail
cd "$(dirname "$0")/.."
pw=$(openssl rand -hex 18)
id=$(docker run -d --rm -p 127.0.0.1::5432 -e POSTGRES_PASSWORD="$pw" --tmpfs /var/lib/postgresql/data postgres:17-alpine)
trap 'docker stop "$id" >/dev/null' EXIT
port=$(docker port "$id" 5432/tcp | cut -d: -f2)
for i in {1..30}; do
    docker exec "$id" pg_isready -h 127.0.0.1 -U postgres >/dev/null && break
    sleep 1
done
for db in shop_a_test shop_b_test; do
    docker exec "$id" createdb -U postgres "$db"
    export DATABASE_URL="postgres://postgres:$pw@127.0.0.1:$port/$db?sslmode=disable"
    export DB_WRITE_URL="$DATABASE_URL" DB_READ_URL="" DB_READ_HOSTS=""
    echo "$db"
    go test -count=1 ./tests/feature
done
