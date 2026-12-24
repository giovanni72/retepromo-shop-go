#!/usr/bin/env bash
source scripts/public-lab/orb.sh
vm "$standby" 'sudo systemctl disable --now wg-quick@rp-node'
orb stop "$standby"
vm "$hub" 'cd ~/.local/share/rp-shop/installer; sudo /usr/local/sbin/rp-wg-peer remove 10.50.0.2 "$(cat standby.pub)"'
orb start "$node"
bash scripts/public-lab/hub.sh
vm "$hub" 'cd ~/.local/share/rp-shop/installer; sudo /usr/local/sbin/rp-wg-peer add 10.50.0.2 "$(cat original.pub)"'
vm "$hub" 'curl --retry 10 --retry-delay 1 -fsS -o /dev/null -w "%{http_code}\n" -H "Host: ripristino-lab.localhost:8000" http://127.0.0.1:8000/'
