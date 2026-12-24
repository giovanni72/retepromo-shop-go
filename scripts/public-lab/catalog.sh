#!/bin/bash
source scripts/public-lab/orb.sh
vm "$node" 'sudo bash -es' <cmd/vps-installer/catalog.sh
vm "$hub" 'sudo bash -es' <<'SERVER'
set -eu
printf 'd /run/rp-catalog 0750 giovanni giovanni -\n' >/etc/tmpfiles.d/rp-catalog.conf
systemd-tmpfiles --create /etc/tmpfiles.d/rp-catalog.conf
grep -q '^VPS_CATALOG_SOCKET=' /etc/rp-installer.env || echo VPS_CATALOG_SOCKET=/run/rp-catalog/feed.sock >>/etc/rp-installer.env
cd /var/lib/rp-installer/profiles
test -s vps-cc681b569559.catalog || runuser -u rpinstall -- ssh-keygen -q -t ed25519 -N '' -f vps-cc681b569559.catalog
SERVER
vm "$hub" 'sudo cut -d" " -f1,2 /var/lib/rp-installer/profiles/vps-cc681b569559.catalog.pub' |
 vm "$node" 'sudo -Hu retepromo bash -ec '\''cd ~; read -r pub; sed -i "/ rp-feed$/d" .ssh/authorized_keys; printf "from=\\\"10.50.0.1\\\",restrict,port-forwarding,command=\\\"/bin/false\\\" %s rp-feed\\n" "$pub" >>.ssh/authorized_keys; cd .local/share/rp-shop; grep -q "^SHOPS_CATALOG_UPSTREAM=" shops.env || echo SHOPS_CATALOG_UPSTREAM=$PWD/shops/upstream.sock >>shops.env; export XDG_RUNTIME_DIR=/run/user/$(id -u); systemctl --user restart rp-shop-web'\'''
