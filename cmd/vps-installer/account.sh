# Run as the application user, from the installation root.
test -x control/current/bin/shop-recovery
unit=$HOME/.config/systemd/user
mkdir -p "$unit/rp-shop-web.service.d"
printf '[Service]\nEnvironment=SHOPS_STORAGE_NODE=%s\nEnvironment=SHOPS_BACKUP_HOME=%s\n' "$node" "$PWD" >"$unit/rp-shop-web.service.d/storage-account.conf"
cat >"$unit/rp-check.service" <<UNIT
[Unit]
ConditionPathExists=$PWD/vault/settings
[Service]
Type=oneshot
TimeoutStartSec=25min
ExecCondition=/usr/bin/grep -q ^SHOPS_BOX_PROFILE= $PWD/vault/settings
WorkingDirectory=$PWD
ExecStart=$PWD/control/current/bin/shop-recovery account scheduled-check $node
UNIT
printf '[Timer]\nOnCalendar=*-*-* *:10,40:00 UTC\nPersistent=true\n[Install]\nWantedBy=timers.target\n' >"$unit/rp-check.timer"
systemctl --user daemon-reload
systemctl --user enable rp-check.timer
systemctl --user restart rp-check.timer
