#!/usr/bin/env bash
source scripts/public-lab/orb.sh
r=$(addr "$router")
vm "$node" "sudo bash -es -- $r" <<'GUEST'
test "$(hostname)" = vps-node-4-public
install -d /var/www/rp-acme /etc/rp-acme
cat >/etc/nginx/rp-lab.conf <<'NGINX'
pid /run/rp-lab.pid;
user www-data;
events {}
http {
 server {
  listen 80;
  server_name negozio.retepromo.test;
  location /.well-known/acme-challenge/ { root /var/www/rp-acme; }
  location / { return 308 https://negozio.retepromo.test$request_uri; }
 }
 include /etc/rp-acme/*.conf;
}
NGINX
cat >/etc/systemd/system/rp-public.service <<UNIT
[Service]
ExecStart=/usr/sbin/nginx -c /etc/nginx/rp-lab.conf -g "daemon off;"
ExecReload=/usr/sbin/nginx -s reload -c /etc/nginx/rp-lab.conf
Restart=on-failure
[Install]
WantedBy=multi-user.target
UNIT
cat >/etc/systemd/system/rp-renew.service <<UNIT
[Unit]
After=rp-public.service
[Service]
Type=oneshot
Environment=REQUESTS_CA_BUNDLE=/etc/rp-pebble.pem
ExecStart=/usr/bin/certbot renew --no-random-sleep-on-renew --config-dir /etc/rp-certs --work-dir /var/lib/rp-certbot --logs-dir /var/log/rp-certbot --non-interactive --deploy-hook "/usr/bin/systemctl reload rp-public"
UNIT
cat >/etc/systemd/system/rp-renew.timer <<UNIT
[Timer]
OnCalendar=*-*-* 04,16:30:00
Persistent=true
[Install]
WantedBy=timers.target
UNIT
systemctl daemon-reload
systemctl enable --now rp-public
export REQUESTS_CA_BUNDLE=/etc/rp-pebble.pem
certbot certonly --config-dir /etc/rp-certs --work-dir /var/lib/rp-certbot --logs-dir /var/log/rp-certbot --non-interactive --agree-tos --register-unsafely-without-email --server "https://$1:14000/dir" --webroot -w /var/www/rp-acme -d negozio.retepromo.test --force-renewal
cat >/etc/rp-acme/https.conf <<'NGINX'
server {
 listen 443 ssl;
 server_name negozio.retepromo.test;
 ssl_certificate /etc/rp-certs/live/negozio.retepromo.test/fullchain.pem;
 ssl_certificate_key /etc/rp-certs/live/negozio.retepromo.test/privkey.pem;
 ssl_protocols TLSv1.2 TLSv1.3;
 if ($host != negozio.retepromo.test) { return 421; }
 location = /health/ready {
   proxy_set_header Host retepromo.localhost:8000;
   proxy_pass http://127.0.0.1:18081;
 }
 location / { return 404; }
}
NGINX
nginx -t -c /etc/nginx/rp-lab.conf
systemctl reload rp-public
systemctl enable --now rp-renew.timer
GUEST
