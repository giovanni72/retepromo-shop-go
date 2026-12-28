#!/usr/bin/env bash
# Validate the actual migration archives in a temporary PostgreSQL 17 cluster.
set -euo pipefail
umask 077
test "$(hostname)" = rp-staging
test "$USER" = retepromo
test "$PWD" = /home/retepromo/.local/share/rp-shop
shop=$1
[[ $shop =~ ^shop_[0-9a-f]{24}$ ]] || exit 2
export PATH=/usr/lib/postgresql/17/bin:$PATH
work=$(mktemp -d)
export PGHOST=$work PGPORT=25432 PGUSER=retepromo
openssl rand -hex 32 >"$work/password"
initdb -A scram-sha-256 --auth-local=trust --pwfile="$work/password" -E UTF8 --locale=C -D "$work/db" >/dev/null
pg_ctl -D "$work/db" -l "$work/log" -o "-h 127.0.0.1 -k $work -p $PGPORT" -w start
trap 'pg_ctl -D "$work/db" -w stop && rm -rf "$work"' EXIT
test "$(psql -XAt -d postgres -c 'show data_directory')" = "$work/db"
central=0
for backup in "$PWD"/control/backups/*/; do
    backup=${backup%/}
    control/current/bin/shop-recovery verify "$backup"
    central=$((central+1))
    db="central$central"
    createdb "$db"
    {
        grep -E '^APP_(KEY|CIPHER|PREVIOUS_KEYS)=|^SHOP_APP_KEY=' "$backup/configuration.env"
        echo "DATABASE_URL=postgres://retepromo:$(cat "$work/password")@127.0.0.1:$PGPORT/$db?sslmode=disable"
        echo "CATALOG_MEDIA_ROOT=$work/media$central"
    } >"$work/$db.env"
    control/current/bin/shop-recovery restore --env "$work/$db.env" --backup "$backup"
    test "$(psql -XAt -d "$db" -c "select id from managed_shops where domain='pilota.staging.localhost'")" = "$shop"
    psql -XAt -d "$db" -c 'select migration from migrations order by id desc limit 1'
done
pilot=0
for backup in "shops/$shop/backups/"*.dump; do
    pilot=$((pilot+1))
    db="pilot$pilot"
    createdb "$db"
    pg_restore --single-transaction --exit-on-error --no-owner --no-privileges -d "$db" "$backup"
    psql -XAt -d "$db" -c "select reference,gross_cents,c.email from shop_orders o join customers c on c.id=o.customer_id where snapshot->>'staging'='true'" |
        cmp - /opt/retepromo/pilot.order
    psql -XAt -d "$db" -c 'select migration from migrations order by id desc limit 1'
done
((central >= 2 && pilot >= 2)) || exit 1
echo "Ripristini verificati su cluster isolato, centrale $central e pilota $pilot"
