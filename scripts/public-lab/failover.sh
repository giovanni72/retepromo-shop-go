#!/usr/bin/env bash
source scripts/public-lab/orb.sh
orb list |awk '$1=="vps-node-4-public" && $2=="stopped"{ok=1} END{exit !ok}'
s=$(addr "$standby")
[[ $s =~ ^192\.168\.[0-9]+\.[0-9]+$ ]]
pub=$(vm "$hub" 'sudo wg show wg-rp public-key')
endpoint=$(addr "$hub"):51820
id=$(vm "$hub" 'cd ~/.local/share/rp-shop/installer/profiles; grep -lFx 10.50.0.2:18444 *.profile'|cut -d. -f1)
[[ $id =~ ^vps-[a-f0-9]{12}$ ]]
vm "$hub" "sudo nft insert rule inet rphub input ip saddr $s udp dport 51820 accept"
peer=$(vm "$standby" "sudo env address=10.50.0.2 public=$pub endpoint=$endpoint bash -euo pipefail" <cmd/vps-installer/tunnel.sh)
vm "$hub" "cd ~/.local/share/rp-shop/installer; sudo /usr/local/sbin/rp-wg-peer remove 10.50.0.2 \"\$(cat original.pub)\"; echo '$peer' >standby.pub; sudo /usr/local/sbin/rp-wg-peer add 10.50.0.2 '$peer'"
app='sudo -Hu retepromo env XDG_RUNTIME_DIR=/run/user/$(id -u retepromo) bash -ec'
vm "$standby" "$app 'umask 077; cd ~/.local/share/rp-shop; mkdir -p edge; cd edge; openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:prime256v1 -out node.key; openssl req -new -key node.key -subj /CN=rp-recovery'" |
 vm "$hub" "cd ~/.local/share/rp-shop/edge/tls; openssl x509 -req -CA ca.pem -CAkey issuer.key -days 2 -set_serial 0x\$(openssl rand -hex 16) -subj /CN=$id -extfile node.ext" |
 vm "$standby" 'sudo -Hu retepromo tee /home/retepromo/.local/share/rp-shop/recovery.pem >/dev/null'
vm "$standby" 'sudo -Hu retepromo tee /home/retepromo/.local/share/rp-shop/edge.sh >/dev/null' <cmd/vps-installer/edge.sh
vm "$standby" "$app 'umask 077; cd ~/.local/share/rp-shop; hub=10.50.0.1 address=10.50.0.2 node=$id bash -euo pipefail edge.sh <recovery.pem'"
vm "$hub" 'curl --retry 8 --retry-delay 1 -fsS -o /dev/null -w "%{http_code}\n" -H "Host: ripristino-lab.localhost:8000" http://127.0.0.1:8000/; date -u'
