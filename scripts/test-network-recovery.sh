#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
GOOS=linux CGO_ENABLED=0 go build -o "$work/recovery" ./cmd/network-recovery
docker run --rm -i --network none --user postgres -v "$work/recovery:/tmp/recovery:ro" \
    --entrypoint sh postgres:17-alpine -eu <<'LAB'
cd "$(mktemp -d)"
mkdir shops media private modules shops/shared-catalog
echo fixture > private/.env
echo foto > shops/shared-catalog/image
echo logo > media/logo
echo package > modules/package
initdb --no-locale -D db >/dev/null
start() {
    pg_ctl -D "$1" -o "-k $PWD -c listen_addresses=''" -l postgres.log -w start
}
export PGHOST="$PWD"
start db
psql -X -v ON_ERROR_STOP=1 -d postgres <<'SQL'
CREATE ROLE tenant LOGIN;
CREATE DATABASE tenant OWNER tenant;
CREATE TABLE managed_shops(id text);
INSERT INTO managed_shops VALUES('tenant');
\connect tenant tenant
CREATE TABLE orders(id int);
INSERT INTO orders VALUES(42);
SQL
backup() {
    /tmp/recovery backup --postgres "$PWD/db" --shops "$PWD/shops" --media "$PWD/media" \
        --modules "$PWD/modules" --private "$PWD/private" --output "$PWD/archive"
}
if backup; then exit 1; fi
pg_ctl -D db -w stop
sum=$(backup)
if /tmp/recovery verify --input "$PWD/archive" --sha256 "bad"; then exit 1; fi
/tmp/recovery verify --input "$PWD/archive" --sha256 "$sum"
/tmp/recovery restore --input "$PWD/archive" --sha256 "$sum" --output "$PWD/restored"
if /tmp/recovery restore --input "$PWD/archive" --sha256 "$sum" --output "$PWD/restored"; then exit 1; fi
for f in shops/shared-catalog/image media/logo private/.env modules/package; do cmp "$f" "restored/$f"; done
start restored/postgres
test "$(psql -XAt -d postgres -c 'SELECT id FROM managed_shops')" = tenant
test "$(psql -XAt -U tenant -d tenant -c 'SELECT id FROM orders')" = 42
pg_ctl -D restored/postgres -w stop
echo broken > archive/media/logo
if /tmp/recovery restore --input "$PWD/archive" --sha256 "$sum" --output "$PWD/invalid"; then exit 1; fi
test ! -e invalid
echo "Ripristino PostgreSQL e media verificato"
LAB
