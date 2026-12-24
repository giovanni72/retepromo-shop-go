#!/usr/bin/env bash
source scripts/public-lab/orb.sh
probe='cd ~/.local/share/rp-shop/installer; curl --max-time 5 --resolve negozio.retepromo.test:443:192.0.2.10 --cacert pebble-root.pem -fsS https://negozio.retepromo.test/health/ready -o /dev/null; openssl s_client -connect 192.0.2.10:443 -servername negozio.retepromo.test </dev/null 2>/dev/null |openssl x509 -noout -serial'
old=$(vm "$hub" "$probe")
r=$(addr "$router")
vm "$node" "sudo bash -es -- $r" <<'GUEST'
export REQUESTS_CA_BUNDLE=/etc/rp-pebble.pem
args=(--config-dir /etc/rp-certs --work-dir /var/lib/rp-certbot --logs-dir /var/log/rp-certbot --non-interactive)
prev=$(readlink -f /etc/rp-certs/live/negozio.retepromo.test/cert.pem)
certbot renew --no-random-sleep-on-renew "${args[@]}" --force-renewal --deploy-hook "systemctl reload rp-public"
test "$prev" != "$(readlink -f /etc/rp-certs/live/negozio.retepromo.test/cert.pem)"
certbot revoke "${args[@]}" --server "https://$1:14000/dir" --cert-path "$prev" --no-delete-after-revoke
systemctl start rp-renew.service
systemctl is-active rp-renew.timer
GUEST
new=$(vm "$hub" "$probe")
test "$old" != "$new"
echo "$old -> $new"
vm "$hub" 'cd ~/.local/share/rp-shop/installer
if curl --resolve errato.retepromo.test:443:192.0.2.10 --cacert pebble-root.pem -s https://errato.retepromo.test/;then exit 1;else test $? = 60;fi
openssl s_client -connect 192.0.2.10:443 -servername negozio.retepromo.test -attime "$(( $(date +%s)+31536000 ))" -CAfile pebble-root.pem </dev/null 2>&1 |grep "certificate has expired"'
