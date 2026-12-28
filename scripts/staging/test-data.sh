#!/usr/bin/env bash
# Inside rp-staging, as root. No connection to another node.
set -euo pipefail
test "$(hostname)" = rp-staging
test "$(cat /opt/retepromo/owner)" = rp-staging
cd /home/retepromo/.local/share/rp-shop
sql(){ runuser -u postgres -- psql -XAt -v ON_ERROR_STOP=1 "$@"; }
shop=$(sql -d rpnode -c "select id from managed_shops where domain='pilota.staging.localhost'")
[[ $shop =~ ^shop_[0-9a-f]{24}$ ]] || exit 2
order(){ sql -d "$shop" -c "select reference,gross_cents,c.email from shop_orders o join customers c on c.id=o.customer_id where snapshot->>'staging'='true'"; }
if [[ $1 == restore ]]; then
    exec runuser -u retepromo -- bash -es -- "$shop" < /opt/retepromo/staging-restore.sh
fi
if [[ $1 == seed ]]; then
    test "$(sql -d "$shop" -c 'select count(*) from shop_orders')" = 0
    sql -d "$shop" <<'SQL'
WITH client AS (
 INSERT INTO customers(group_id,first_name,last_name,email,password)
 SELECT min(id),'Cliente','Staging','ordine@example.test','!' FROM customer_groups RETURNING id
)
INSERT INTO shop_orders(customer_id,gross_cents,snapshot,created_at)
 SELECT id,1250,'{"staging":true}',now() FROM client;
SQL
    (cd "shops/$shop/media" && find . -type f -print0 | sort -z | xargs -0 -r sha256sum) >/opt/retepromo/pilot.sha256
    order >/opt/retepromo/pilot.order
    chmod 644 /opt/retepromo/pilot.order
    test -s /opt/retepromo/pilot.sha256
    exit 0
fi
[[ $1 =~ ^[0-9]+$ ]] || exit 2
for db in rpnode "$shop"; do
    migration=$(sql -d "$db" -c 'select migration from migrations order by id desc limit 1')
    echo "$db $migration"
    [[ $migration == *"_000${1}_"* ]] || exit 2
done
[[ $(order) =~ ^ORD-[0-9]{4}-[0-9]+\|1250\|ordine@example\.test$ ]] || exit 2
order | cmp - /opt/retepromo/pilot.order
(cd "shops/$shop/media" && sha256sum -c --quiet /opt/retepromo/pilot.sha256)
wc -l /opt/retepromo/pilot.sha256
for page in staging.localhost:9000/ admin.staging.localhost:9000/admin/login pilota.staging.localhost:9000/ pilota.staging.localhost:9000/products/demo-tshirt-atelier; do
    host=${page%%/*}
    code=$(curl -sS --max-time 10 -H "Host: $host" -o /dev/null -w '%{http_code}' "http://127.0.0.1:9000/${page#*/}")
    echo "$page $code"
    test "$code" = 200
done
