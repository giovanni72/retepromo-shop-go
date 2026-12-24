#!/usr/bin/env bash
# Source from the checkout root on macOS.
set -euo pipefail
hub=vps-node-1-centrale
router=vps-internet
backup=vps-backup
node=vps-node-4-public
standby=vps-node-5-recovery
vm() { orb -m "$1" bash -euo pipefail -c "$2"; }
addr() { vm "$1" "ip -o -4 addr show dev eth0 | awk '{print \$4}' | cut -d/ -f1"; }
create_lab_vm() {
    case "$1" in vps-internet|vps-backup|vps-node-4-public|vps-node-5-recovery|vps-node-6-auto) ;; *) return 2;; esac
    orb create --isolated --memory 3072 --cpus 2 ubuntu:noble "$1"
}
check_lab_vm() {
    vm "$1" 'cd /; . /etc/os-release; test "$VERSION_ID" = 24.04; test "$(ps -p1 -o comm=)" = systemd; test ! -d /mnt/mac/Users; sudo -n unshare -n ip link add test-wg type wireguard; hostname; ip -br -4 addr show dev eth0'
}
