#!/usr/bin/env bash
source scripts/public-lab/orb.sh
case "$1" in vps-node-4-public|vps-node-5-recovery|vps-node-6-auto) ;; *) exit 2;; esac
vm "$1" 'sudo bash -es' <<'GUEST'
set -euo pipefail
db=$(runuser -u postgres -- psql -d rpnode -Atc "select id from managed_shops where domain='ripristino-lab.localhost'")
[[ $db =~ ^shop_[0-9a-f]{24}$ ]]
row=$(runuser -u postgres -- psql -d "$db" -XAt -v ON_ERROR_STOP=1 <<'SQL'
SELECT p.model,p.price_cents,p.image_key,c.email,o.reference,o.gross_cents
FROM shop_orders o JOIN customers c ON c.id=o.customer_id
JOIN catalog_products p ON p.model=o.snapshot->>'product'
WHERE p.model='RP-LAB-01';
SQL
)
[[ $row = 'RP-LAB-01|1250|lab.png|prova@example.test|ORD-'*'|1250' ]]
echo "$row"
sha256sum "/home/retepromo/.local/share/rp-shop/shops/$db/media/lab.png"
GUEST
