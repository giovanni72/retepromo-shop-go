#!/usr/bin/env bash
source scripts/public-lab/orb.sh
n=$(addr "$node"); b=$(addr "$backup")
host=$(vm "$backup" 'sudo cat /etc/ssh/ssh_host_ed25519_key.pub'|cut -d' ' -f1,2)
pub=$(vm "$node" 'sudo -Hu retepromo bash -ec '\''cd ~; umask 077; test -f .ssh/vault || ssh-keygen -q -t ed25519 -N "" -f .ssh/vault; cut -d" " -f1,2 .ssh/vault.pub'\''')
vm "$backup" "sudo bash -es -- $n '$pub'" <<'SERVER'
test "$(hostname)" = vps-backup
if ! id vault4 >/dev/null 2>&1;then useradd -m -s /usr/sbin/nologin vault4;fi
install -d -m755 /srv/vault4
install -d -m700 -o vault4 /srv/vault4/repo
install -d -m700 -o vault4 /home/vault4/.ssh
printf 'restrict,from="%s" %s\n' "$1" "$2" >/home/vault4/.ssh/authorized_keys
cat >/etc/ssh/sshd_config.d/20-rp-vault.conf <<CONF
Match User vault4
    ChrootDirectory /srv/vault4
    ForceCommand internal-sftp -d /repo
    DisableForwarding yes
    AuthenticationMethods publickey
Match all
CONF
mkdir -p /run/sshd
sshd -t
systemctl enable --now ssh
systemctl reload ssh
SERVER
vm "$node" "sudo -Hu retepromo bash -es -- $b '$host'" <<'CLIENT'
umask 077
cd ~
printf '%s %s\n' "$1" "$2" >.ssh/vault.hosts
cat >.ssh/config <<CONF
Host rp-vault
 HostName $1
 User vault4
 BatchMode yes
 IdentityFile ~/.ssh/vault
 IdentitiesOnly yes
 IdentityAgent none
 StrictHostKeyChecking yes
 UserKnownHostsFile ~/.ssh/vault.hosts
 GlobalKnownHostsFile /dev/null
CONF
cd .local/share/rp-shop
mkdir -p vault
if test ! -f vault/password;then openssl rand -hex 48 >vault/password;fi
cat >vault/settings <<ENV
SHOPS_RESTIC_REPOSITORY=sftp:rp-vault:/repo/data
SHOPS_RESTIC_PASSWORD_FILE=$PWD/vault/password
SHOPS_BACKUP_NODE=vps-node-4-public
SHOPS_BACKUP_INITIAL_FULL=true
ENV
cat >vault/env <<'VARS'
. ./vault/settings
export RESTIC_REPOSITORY=$SHOPS_RESTIC_REPOSITORY RESTIC_PASSWORD_FILE=$SHOPS_RESTIC_PASSWORD_FILE
VARS
. ./vault/env
if ! restic cat config >/dev/null 2>&1; then restic init; fi
restic cat config >/dev/null
unit=$HOME/.config/systemd/user
mkdir -p "$unit/rp-shop-web.service.d"
printf '[Service]\nEnvironmentFile=%s/vault/settings\n' "$PWD" >"$unit/rp-shop-web.service.d/vault.conf"
cat >vault/check <<'SCRIPT'
#!/bin/bash
set -euo pipefail
umask 077
cd ~/.local/share/rp-shop
. ./vault/env
restic check
restic forget --host vps-node-4-public --group-by host,tags --keep-last 3 --keep-daily 7 --keep-weekly 4 --keep-monthly 3
SCRIPT
chmod 700 vault/check
printf '[Service]\nType=oneshot\nExecStart=%s/vault/check\n' "$PWD" >"$unit/rp-check.service"
printf '[Timer]\nOnCalendar=*-*-* 03:10:00\nPersistent=true\n[Install]\nWantedBy=timers.target\n' >"$unit/rp-check.timer"
export XDG_RUNTIME_DIR=/run/user/$(id -u)
systemctl --user daemon-reload
systemctl --user enable --now rp-check.timer
systemctl --user restart rp-shop-web
CLIENT
