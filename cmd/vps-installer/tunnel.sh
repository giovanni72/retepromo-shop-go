export DEBIAN_FRONTEND=noninteractive
apt-get install -y --no-install-recommends wireguard-tools >&2
umask 077
cd /etc/wireguard
if [ ! -s /opt/retepromo/wg.key ];then wg genkey >/opt/retepromo/wg.key;fi
cat >rp-node.conf <<WG
[Interface]
Address=$address/32
PrivateKey=$(cat /opt/retepromo/wg.key)

[Peer]
PublicKey=$public
Endpoint=$endpoint
AllowedIPs=10.50.0.1/32
PersistentKeepalive=25
WG
systemctl enable wg-quick@rp-node >&2
systemctl restart wg-quick@rp-node >&2
wg pubkey </opt/retepromo/wg.key
