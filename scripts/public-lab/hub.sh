#!/usr/bin/env bash
source scripts/public-lab/orb.sh
n=$(addr "$node")
[[ $n =~ ^192\.168\.[0-9]+\.[0-9]+$ ]]
vm "$hub" 'sudo install -m755 /dev/stdin /usr/local/sbin/rp-wg-peer' <scripts/rp-wg-peer
vm "$hub" "sudo bash -es -- $n" <<'HUB'
test "$(hostname)" = vps-node-1-centrale
command -v wg
command -v nft
umask 077
cd /etc/wireguard
if [ ! -e wg-rp.conf ];then
    { echo '[Interface]'; echo 'Address = 10.50.0.1/24'; echo 'ListenPort = 51820'; printf 'PrivateKey = '; wg genkey; } >wg-rp.conf
    touch .rp-lab
fi
test -f .rp-lab
nft -f - <<NFT
table inet rphub
flush table inet rphub
table inet rphub {
 chain input {
  type filter hook input priority filter; policy accept;
  ip saddr $1 udp dport 51820 accept
  udp dport 51820 drop
  iifname wg-rp ct state established,related accept
  iifname wg-rp drop
 }
 chain forward {
  type filter hook forward priority filter; policy accept;
  iifname wg-rp drop
 }
}
NFT
systemctl start wg-quick@wg-rp
test "$(wg show wg-rp listen-port)" = 51820
HUB
