#!/usr/bin/env bash
source scripts/public-lab/orb.sh
r=$(addr "$router"); n=$(addr "$node")
vm "$router" "sudo bash -es -- $r $n" <<'CA'
test "$(hostname)" = vps-internet
umask 077
install -d -m700 /var/lib/rp-ca
cd /var/lib/rp-ca
if test ! -s server.pem;then
 openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 90 -keyout server.key -out server.pem -subj /CN=rp-pebble -addext "subjectAltName=IP:$1,DNS:rp-pebble"
fi
cat >pebble.json <<JSON
{"pebble":{"listenAddress":"$1:14000","managementListenAddress":"127.0.0.1:15000","certificate":"server.pem","privateKey":"server.key","httpPort":80,"tlsPort":443}}
JSON
nft -f - <<NFT
table inet rpca
flush table inet rpca
table inet rpca {
 chain input {
  type filter hook input priority filter; policy accept;
  ip saddr $2 tcp dport 14000 accept
  tcp dport 14000 drop
 }
}
NFT
cat >/etc/systemd/system/rp-validation-dns.service <<UNIT
[Service]
ExecStart=/usr/sbin/dnsmasq --keep-in-foreground --no-resolv --no-hosts --bind-interfaces --listen-address=127.0.0.1 --port=5354 --local=/retepromo.test/ --address=/negozio.retepromo.test/$2
UNIT
cat >/etc/systemd/system/rp-pebble.service <<UNIT
[Unit]
After=rp-validation-dns.service
Requires=rp-validation-dns.service
[Service]
WorkingDirectory=/var/lib/rp-ca
Environment=PEBBLE_VA_NOSLEEP=1
ExecStart=/usr/local/bin/pebble -config pebble.json -dnsserver 127.0.0.1:5354
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
CapabilityBoundingSet=
UNIT
systemctl daemon-reload
systemctl start rp-validation-dns
systemctl start rp-pebble
CA
vm "$router" 'sudo cat /var/lib/rp-ca/server.pem' | vm "$node" 'sudo install -m644 /dev/stdin /etc/rp-pebble.pem'
vm "$node" "curl --retry 4 --retry-connrefused --cacert /etc/rp-pebble.pem -fsS https://$r:14000/dir >/dev/null"
vm "$router" 'sudo curl -fsS --cacert /var/lib/rp-ca/server.pem --resolve rp-pebble:15000:127.0.0.1 https://rp-pebble:15000/roots/0' | vm "$hub" 'umask 077; cat >~/.local/share/rp-shop/installer/pebble-root.pem; openssl x509 -in ~/.local/share/rp-shop/installer/pebble-root.pem -noout -subject'
