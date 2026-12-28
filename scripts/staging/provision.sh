#!/usr/bin/env bash
# Run as root only inside a dedicated, freshly created rp-staging VM.
set -euo pipefail
test "$(hostname)" = rp-staging && test "$(id -u)" = 0 || exit 2
test ! -d /mnt/mac/Users
test "$(dpkg --print-architecture)" = arm64
base=/opt/retepromo
node=rp-staging
test "$(cat "$base/owner")" = "$node"
test ! -e "$base/secrets"
export DEBIAN_FRONTEND=noninteractive
apt-get install -y --no-install-recommends xz-utils jq nftables
cd "$base"
curl -fsSLo node.tar.xz https://nodejs.org/dist/v22.24.0/node-v22.24.0-linux-arm64.tar.xz
echo '2c80687029b236cb3db838be270e061391b6cee0bf32ac9aa303a3f15c405152  node.tar.xz' | sha256sum -c
tar xJf node.tar.xz --strip-components=2 -C /usr/local/bin node-v22.24.0-linux-arm64/bin/node
node -v
curl -fsSLo mailpit.tar.gz https://github.com/axllent/mailpit/releases/download/v1.31.6/mailpit-linux-arm64.tar.gz
echo 'de07955b783236d9129da76da9a5970f1777834a18b2c07611de957be784dafe  mailpit.tar.gz' | sha256sum -c
tar xzf mailpit.tar.gz -C /usr/local/bin mailpit
cat >/etc/systemd/system/rp-mailpit.service <<'UNIT'
[Unit]
Description=Staging SMTP sink
[Service]
DynamicUser=true
ExecStart=/usr/local/bin/mailpit --disable-version-check --listen 127.0.0.1:19025 --smtp 127.0.0.1:19026
Restart=on-failure
[Install]
WantedBy=multi-user.target
UNIT
# No connections from the application account to any external provider.
cat >/etc/nftables.conf <<RULES
table inet staging {
    chain outbound {
        type filter hook output priority 0; policy accept;
        meta skuid $(id -u retepromo) oifname != "lo" counter reject
    }
}
RULES
systemctl daemon-reload
systemctl enable --now nftables rp-mailpit
nft list chain inet staging outbound
origin=http://staging.localhost:9000
environment=production
source "$base/database.sh"
exec 8>&-
cd "$dir"
rmdir control/releases control modules
sed -i 's/^MAIL_MAILER=log$/MAIL_MAILER=smtp/;s/^INERTIA_SSR=false$/INERTIA_SSR=true/' store.env
cat shops.env >>store.env
cat >>store.env <<ENV
MAIL_HOST=127.0.0.1
MAIL_PORT=19026
MAIL_ENCRYPTION=local
SHOPS_SKIP_LOCAL_BACKUP=false
SHOPS_SSR_AUTOSTART=false
SHOP_MODULE_MANAGE_PUBLISHERS=false
RELEASE_CHANNEL=stable
RELEASE_FEED_URL=https://127.0.0.1:18449/distribution.json
RELEASE_PUBLIC_KEY=$dir/trust/release.pem
RELEASE_UPDATE_SOCKET=$dir/control/control.sock
ENV
chown retepromo:retepromo store.env
chmod 600 store.env
install -d -o retepromo -g retepromo -m700 trust candidates
install -d -o retepromo -g www-data -m2750 /srv/rp-candidates
openssl req -new -x509 -nodes -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -days 180 \
    -subj /CN=rp-staging-feed -addext subjectAltName=IP:127.0.0.1 \
    -keyout /etc/nginx/feed.key -out /usr/local/share/ca-certificates/rp-staging.crt
chmod 644 /usr/local/share/ca-certificates/rp-staging.crt
update-ca-certificates
test -L /etc/nginx/sites-enabled/default && unlink /etc/nginx/sites-enabled/default
cat >/etc/nginx/sites-enabled/staging <<'NGINX'
server {
    listen 127.0.0.1:18449 ssl;
    ssl_certificate /usr/local/share/ca-certificates/rp-staging.crt;
    ssl_certificate_key /etc/nginx/feed.key;
    root /srv/rp-candidates;
}
server {
    listen 127.0.0.1:9000 default_server;
    server_name localhost 127.0.0.1;
    return 302 http://staging.localhost:9000$request_uri;
}
server {
    listen 127.0.0.1:9000;
    server_name staging.localhost *.staging.localhost;
    client_max_body_size 131136k;
    add_header X-Robots-Tag "noindex, nofollow" always;
    location / {
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_pass http://127.0.0.1:18081;
        proxy_intercept_errors on;
        error_page 502 504 = @maintenance;
    }
    location @maintenance {
        add_header Retry-After 15 always;
        return 503;
    }
}
NGINX
chmod 644 /etc/nginx/sites-enabled/staging
nginx -t
systemctl unmask nginx
systemctl enable --now nginx
systemctl is-active nginx rp-mailpit nftables postgresql@17-main
