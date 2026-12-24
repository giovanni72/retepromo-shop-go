#!/usr/bin/env bash
source scripts/public-lab/orb.sh
vm "$node" 'sudo bash -es' <<'GUEST'
test "$(hostname)" = vps-node-4-public
db=$(runuser -u postgres -- psql -d rpnode -Atc "select id from managed_shops where domain='ripristino-lab.localhost'")
[[ $db =~ ^shop_[0-9a-f]{24}$ ]]
dir=/home/retepromo/.local/share/rp-shop/shops/$db/media
test -d "$dir"
runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -d "$db" <<'SQL'
BEGIN;
INSERT INTO catalog_products(name,model,slug,price_cents,stock,image_key,status,tax_class_id)
 VALUES('Tazza Laboratorio','RP-LAB-01','tazza-laboratorio',1250,20,'lab.png','draft',(select min(id) from catalog_tax_classes));
WITH client AS (
 INSERT INTO customers(group_id,first_name,last_name,email,password)
 VALUES(1,'Cliente','Laboratorio','prova@example.test','!') RETURNING id
)
INSERT INTO shop_orders(customer_id,reference,gross_cents,snapshot,created_at)
 SELECT id,'ORD-2026-9291',1250,'{"lab":true,"product":"RP-LAB-01"}',now() FROM client;
COMMIT;
SQL
echo 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=' |base64 -d|runuser -u retepromo -- tee "$dir/lab.png" >/dev/null
GUEST
