#!/usr/bin/env bash
# One-time migration of the OrbStack preview from the per-user installer.
source scripts/public-lab/orb.sh
binary=${1:?linux installer binary}
vm "$hub" 'sudo install -D -m755 /dev/stdin /usr/local/libexec/rp-installer' <"$binary"
vm "$hub" 'sudo install -m644 /dev/stdin /etc/systemd/system/rp-installer.service' <scripts/rp-installer-system.service
vm "$hub" 'sudo bash -es' <<'ROOT'
set -eu
test "$(hostname)" = vps-node-1-centrale
d=/var/lib/rp-installer
test ! -e "$d"
useradd -r -M -d "$d" -s /usr/sbin/nologin rpinstall
install -d -m700 -o rpinstall "$d"
cd /home/giovanni/.local/share/rp-shop
install -m600 installer/installer.env /etc/rp-installer.env
sed -i "s|$PWD/installer/|$d/|g;s|$PWD/edge/|$d/app/edge/|g" /etc/rp-installer.env
cp -a installer/{state,profiles,pebble-root.pem} "$d/"
sed -i "s|$PWD/installer/profiles|$d/profiles|g" "$d"/profiles/*.ssh
mkdir -p "$d/app"/{edge/tls,control/releases,bin,modules}
cp edge/tls/{node.ext,ca.pem,issuer.key,preview-trust.pem} "$d/app/edge/tls/"
cp bin/{shop-module,shop-node,shop-release,node-22.24.0} "$d/app/bin/"
cp distribution-332.json release.pub.pem "$d/app/"
cp control/activation.json "$d/app/control/"
cp -a control/releases/0.4.0-dev.332-linux-arm64-* "$d/app/control/releases/"
cp -a modules/{central-catalog,product-configurator,stripe,payment-paypal,registry.json,activation.lock} "$d/app/modules/"
chown -R rpinstall:rpinstall "$d"
systemctl daemon-reload
systemctl enable --now rp-installer
ROOT
