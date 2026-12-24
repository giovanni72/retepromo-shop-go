#!/usr/bin/env bash
source scripts/public-lab/orb.sh
vm "$node" 'cd ~; sed -i "/ rp-lab$/d" .ssh/authorized_keys; test ! -s .ssh/authorized_keys; unlink lab-guard; unlink approved.json'
vm "$hub" 'cd ~/.local/share/rp-shop/installer; test -f before-public.env; mv before-public.env installer.env; unlink labkey; unlink labkey.pub; systemctl --user restart rp-vps-installer'
