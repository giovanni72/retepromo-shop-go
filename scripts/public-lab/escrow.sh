#!/bin/bash
source scripts/public-lab/orb.sh
recipient=$(vm vps-keys 'sudo age-keygen -y /root/rp-recovery.agekey')
[[ $recipient =~ ^age1[a-z0-9]{58}$ ]]
vm "$backup" 'sudo install -d -m700 /var/lib/rp-safe; sudo install -m700 /dev/stdin /usr/local/sbin/rp-seal' < scripts/public-lab/seal.sh
pack='cd /home/retepromo/.local/share/rp-shop; tar -cf - store.env shops.env vault/password'
vm "$node" "sudo -Hu retepromo bash -ec '$pack | age -r $recipient'" |
 vm "$backup" 'sudo install -m600 /dev/stdin /var/lib/rp-safe/keys.new'
expected=$(vm "$node" "sudo -Hu retepromo bash -ec '$pack'" | shasum -a 256)
actual=$(vm "$backup" 'sudo cat /var/lib/rp-safe/keys.new' |vm vps-keys 'sudo age -d -i /root/rp-recovery.agekey' | shasum -a 256)
test "$expected" = "$actual"
vm "$backup" 'sudo bash -es' <<'SERVER'
cd /var/lib/rp-safe
mv keys.new keys.age
printf '[Service]\nType=oneshot\nExecStart=/usr/local/sbin/rp-seal\n' >/etc/systemd/system/rp-seal.service
printf '[Timer]\nOnCalendar=daily\nPersistent=true\n[Install]\nWantedBy=timers.target\n' >/etc/systemd/system/rp-seal.timer
systemctl daemon-reload
systemctl enable --now rp-seal.timer
systemctl start rp-seal
if runuser -u vault4 -- test -w "$PWD";then exit 1;fi
du -sh sealed-*
SERVER
vm "$node" 'sudo sed -i "/^restic forget /d" /home/retepromo/.local/share/rp-shop/vault/check'
orb stop vps-keys
vm "$backup" 'sudo cat /var/lib/rp-safe/keys.age' |
 vm "$hub" 'sudo install -o rpinstall -m600 /dev/stdin /var/lib/rp-installer/profiles/vps-cc681b569559.age'
