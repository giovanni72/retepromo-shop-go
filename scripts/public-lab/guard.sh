#!/bin/bash
source scripts/public-lab/orb.sh
for name in rp-wg-firewall rp-wg-peer;do
 vm "$hub" "sudo install -m755 /dev/stdin /usr/local/sbin/$name" <"scripts/$name"
done
vm "$hub" 'sudo bash -es' <<'SERVER'
set -euo pipefail
test "$(hostname)" = vps-node-1-centrale
dir=/etc/systemd/system/wg-quick@wg-rp.service.d
install -d "$dir"
printf '[Service]\nExecStartPre=/usr/local/sbin/rp-wg-firewall\n' >"$dir/guard.conf"
systemctl daemon-reload
/usr/local/sbin/rp-wg-firewall
systemctl enable wg-quick@wg-rp
umask 077
file=$(mktemp)
echo 'rpinstall ALL=(root) NOPASSWD: /usr/local/sbin/rp-wg-peer' >"$file"
visudo -cf "$file"
install -m440 "$file" /etc/sudoers.d/rpinstall
unlink "$file"
peer=$(wg show wg-rp allowed-ips|awk '$2=="10.50.0.2/32"{print $1}')
test -n "$peer"
printf %s "$peer" > /var/lib/rp-installer/profiles/vps-cc681b569559.peer
chown rpinstall /var/lib/rp-installer/profiles/vps-cc681b569559.peer
sed -i "/^VPS_WG_\(PUBLIC\|ENDPOINT\)=/d" /etc/rp-installer.env
printf "VPS_WG_ENDPOINT=%s:51820\nVPS_WG_PUBLIC=%s\n" "$(ip -o -4 addr show dev eth0|awk '{print $4}'|cut -d/ -f1)" "$(wg show wg-rp public-key)" >>/etc/rp-installer.env
runuser -u rpinstall -- sudo -n /usr/local/sbin/rp-wg-peer add 10.50.0.2 "$peer"
nc -z -w3 10.50.0.2 18444
SERVER
vm "$node" 'if nc -z -w3 10.50.0.1 22;then exit 1;fi; command -v nc'
