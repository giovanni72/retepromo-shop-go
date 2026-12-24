#!/bin/bash
source scripts/public-lab/orb.sh
vm vps-keys 'sudo age-keygen -y /root/rp-recovery.agekey' |vm "$node" 'sudo install -m644 /dev/stdin /etc/rp-dr.recipient'
orb stop vps-keys
vm "$node" 'sudo install -m700 /dev/stdin /usr/local/sbin/rp-dr' <scripts/public-lab/automatic.sh
vm "$node" 'sudo bash -es' <<'GUEST'
printf '[Service]\nType=oneshot\nExecStart=/usr/local/sbin/rp-dr\nTimeoutStartSec=30min\n' >/etc/systemd/system/rp-dr.service
printf '[Timer]\nOnActiveSec=5s\nOnCalendar=*-*-* 02:45:00\nPersistent=true\n[Install]\nWantedBy=timers.target\n' >/etc/systemd/system/rp-dr.timer
systemctl daemon-reload
systemctl enable --now rp-dr.timer
systemctl list-timers rp-dr.timer
GUEST
