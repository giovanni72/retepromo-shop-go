#!/usr/bin/env bash
source scripts/public-lab/orb.sh
r=$(addr "$router")
endpoint=$(addr "$hub"):51820
pin=$(vm "$node" 'sudo ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub'|awk '{print $2}')
public=$(vm "$hub" 'sudo wg show wg-rp public-key')
cdhub='cd ~/.local/share/rp-shop/installer'
key=$(vm "$hub" "$cdhub; umask 077; test -f labkey || ssh-keygen -q -t ed25519 -N '' -f labkey; cut -d' ' -f1,2 labkey.pub")
read -r dir channel seq digest <<<"$(vm "$hub" 'cd ~/.local/share/rp-shop; python3 -c '\''import json;a=json.load(open("control/activation.json"))["active"];print(a["directory"],a["channel"],a["sequence"],a["feed_sha256"])'\''')"
python3 scripts/public-lab/approved.py "$pin" "$endpoint" "$public" "$dir" "$channel" "$seq" "$digest" | vm "$node" 'umask 077; cd ~; cat >approved.json; python3 -m json.tool approved.json >/dev/null'
vm "$node" 'cd ~; umask 077; cat >lab-guard; chmod 700 lab-guard' <scripts/public-lab/guard.py
expire=$(vm "$node" 'date -u -d "+2 hours" +%Y%m%d%H%M%SZ')
printf 'from="%s",expiry-time="%s",restrict,command="/home/giovanni/lab-guard" %s rp-lab\n' "$r" "$expire" "$key" | vm "$node" 'cd ~; umask 077; mkdir -p .ssh; touch .ssh/authorized_keys; sed -i "/ rp-lab$/d" .ssh/authorized_keys; cat >>.ssh/authorized_keys'
vm "$hub" "$cdhub; umask 077; test -e before-public.env || cp installer.env before-public.env; grep -vE '^VPS_(TARGETS|WG_|BOOTSTRAP_)' before-public.env >installer.env; cat >>installer.env; systemctl --user restart rp-vps-installer" <<ENV
VPS_TARGETS=192.0.2.10/32
VPS_WG_PUBLIC=$public
VPS_WG_ENDPOINT=$endpoint
VPS_BOOTSTRAP_KEY=/home/giovanni/.local/share/rp-shop/installer/labkey
VPS_BOOTSTRAP_PIN=$pin
VPS_BOOTSTRAP_TARGET=giovanni@192.0.2.10:22
ENV
echo "$pin"
