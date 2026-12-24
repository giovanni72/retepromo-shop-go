#!/usr/bin/env bash
source scripts/public-lab/orb.sh
r=$(addr "$router"); h=$(addr "$hub"); n=$(addr "$node"); b=$(addr "$backup")
for ip in "$r" "$h" "$n" "$b";do [[ $ip =~ ^192\.168\.[0-9]+\.[0-9]+$ ]];done
# Only dedicated lab guests receive input filters.
vm "$node" "sudo bash -es -- $r" <<'GUEST'
test "$(hostname)" = vps-node-4-public
cat >/etc/rp-filter.nft <<NFT
table inet rpfilter
flush table inet rpfilter
table inet rpfilter {
 chain input {
  type filter hook input priority filter; policy drop;
  iifname lo accept
  ct state established,related accept
  udp sport 67 udp dport 68 accept
  ip saddr $1 tcp dport {22,80,443} accept
  iifname rp-node ip saddr 10.50.0.1 tcp dport {22,18444} accept
 }
}
NFT
nft -c -f /etc/rp-filter.nft
cat >/etc/systemd/system/rp-filter.service <<UNIT
[Unit]
Before=ssh.service ssh.socket network-pre.target
DefaultDependencies=no
After=local-fs.target
[Service]
Type=oneshot
ExecStart=/usr/sbin/nft -f /etc/rp-filter.nft
RemainAfterExit=yes
[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable rp-filter ssh
systemctl restart rp-filter
systemctl start ssh
GUEST
vm "$router" "sudo bash -es -- $r $h $n $b" <<'ROUTER'
test "$(hostname)" = vps-internet
ip addr replace 192.0.2.10/32 dev lo
nft -f - <<NFT
table ip rplab
flush table ip rplab
table ip rplab {
 chain inbound {
  type nat hook prerouting priority dstnat;
  ip saddr $2 ip daddr 192.0.2.10 tcp dport {22,80,443} dnat to $3
 }
 chain forward {
  type filter hook forward priority filter; policy drop;
  ct state established,related accept
  ct status dnat ip saddr $2 ip daddr $3 tcp dport {22,80,443} accept
 }
 chain outbound {
  type nat hook postrouting priority srcnat;
  ct status dnat ip daddr $3 snat to $1
 }
}
NFT
sysctl -qw net.ipv4.ip_forward=1
sysctl -qw net.ipv4.conf.all.send_redirects=0 net.ipv4.conf.eth0.send_redirects=0
cat >/etc/systemd/system/rp-dns.service <<UNIT
[Service]
ExecStart=/usr/sbin/dnsmasq --keep-in-foreground --no-resolv --no-hosts --bind-interfaces --listen-address=$1 --local=/retepromo.test/ --address=/negozio.retepromo.test/192.0.2.10 --address=/backup.retepromo.test/$4 --address=/centrale.retepromo.test/$2
UNIT
systemctl daemon-reload
systemctl restart rp-dns
ROUTER
vm "$hub" "ip route show 192.0.2.10/32 | grep -q 'via $r ' || sudo ip route add 192.0.2.10/32 via $r
test \"\$(dig +short @$r negozio.retepromo.test)\" = 192.0.2.10
timeout 4 bash -c 'head -1 </dev/tcp/192.0.2.10/22' |grep SSH
if timeout 3 bash -c 'true </dev/tcp/$n/22';then exit 1;fi
echo 'DNS, NAT e blocco diretto verificati'"
