#!/usr/bin/env bash
source scripts/public-lab/orb.sh
test "$(vm "$node" hostname)" = vps-node-4-public
vm "$node" 'sudo wg show rp-node public-key' |vm "$hub" 'cat >~/.local/share/rp-shop/installer/original.pub'
orb stop "$node"
date -u
create_lab_vm "$standby"
check_lab_vm "$standby"
vm "$standby" 'sudo env node=recovery bash -euo pipefail' <cmd/vps-installer/system.sh
vm "$standby" 'sudo env DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends wireguard-tools restic >/tmp/rp-apt.log'
