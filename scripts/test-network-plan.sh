#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cat > "$work/plan.json" <<'JSON'
[
 {"central":"hub.test","address":"127.0.0.1:8443","shops":[],"budget":32,"central_cost":8},
 {"central":"other.test","address":"127.0.0.1:9443","shops":[],"budget":32,"central_cost":8}
]
JSON
echo '["a.test","b.test"]' > "$work/domains.json"
go run ./cmd/network-plan "$work/plan.json" "$work/domains.json" > "$work/nodes.conf"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=fixture.test -keyout "$work/key" -out "$work/cert" 2>/dev/null
cat > "$work/nginx.conf" <<'CONF'
events {}
stream { include /fixture/nodes.conf; }
http {
 ssl_certificate /fixture/cert;
 ssl_certificate_key /fixture/key;
 server { listen 127.0.0.1:8443 ssl proxy_protocol; if ($host != $ssl_server_name) { return 421; } return 200 "one|$host|$proxy_protocol_addr"; }
 server { listen 127.0.0.1:9443 ssl proxy_protocol; if ($host != $ssl_server_name) { return 421; } return 200 "two|$host|$proxy_protocol_addr"; }
}
CONF
docker run --rm --network none -v "$work:/fixture:ro" nginx:stable-alpine sh -ec '
 cp /fixture/nodes.conf /tmp/transfer.conf
 sed "s|/fixture/nodes.conf|/tmp/transfer.conf|" /fixture/nginx.conf >/tmp/nginx.conf
 nginx -c /tmp/nginx.conf
 get() { curl --noproxy "*" -kfsS --max-time 4 --resolve "$1:443:127.0.0.1" "https://$1/"; }
 test "$(get hub.test)" = "one|hub.test|127.0.0.1"
 test "$(get a.test)" = "one|a.test|127.0.0.1"
 test "$(get b.test)" = "two|b.test|127.0.0.1"
 if get unknown.test 2>/dev/null; then exit 1; fi
 test "$(curl --noproxy "*" -ksS --max-time 4 --resolve a.test:443:127.0.0.1 -H "Host: b.test" -o /dev/null -w "%{http_code}" https://a.test/)" = 421
 sed "s/a.test 127.0.0.1:8443;/a.test 127.0.0.1:9443;/" /fixture/nodes.conf > /tmp/transfer.conf
 sed "s|/fixture/nodes.conf|/tmp/transfer.conf|" /fixture/nginx.conf >/tmp/nginx.conf
 nginx -t -c /tmp/nginx.conf
 nginx -s reload -c /tmp/nginx.conf
 sleep 1
 test "$(get a.test)" = "two|a.test|127.0.0.1"
 echo "Domini e instradamento TLS verificati"
'
