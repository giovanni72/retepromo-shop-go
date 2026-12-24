#!/usr/bin/env bash
source scripts/public-lab/orb.sh
probe='cd ~/.local/share/rp-shop; curl --connect-timeout 2 --max-time 5 --haproxy-protocol -fsS --cacert edge/tls/ca.pem --resolve retepromo.localhost:18444:10.50.0.2 -H "Host: retepromo.localhost:8000" https://retepromo.localhost:18444/health/ready -D - -o /dev/null | grep -i X-RetePromo-Node'
vm "$hub" "for try in {1..15};do if ( $probe );then exit 0;fi;sleep 1;done;exit 1"
restore() { vm "$node" 'sudo systemctl start wg-quick@rp-node'; }
trap restore EXIT
vm "$node" 'sudo systemctl stop wg-quick@rp-node'
if vm "$hub" "$probe"; then exit 1;fi
restore
trap - EXIT
peer=$(vm "$node" 'sudo wg show rp-node public-key')
vm "$hub" "sudo /usr/local/sbin/rp-wg-peer add 10.50.0.2 '$peer'"
vm "$hub" "for try in {1..15};do if ( $probe );then exit 0;fi;sleep 1;done;exit 1"
