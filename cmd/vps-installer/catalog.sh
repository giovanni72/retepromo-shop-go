conf=/etc/ssh/sshd_config.d/30-rp-catalog.conf
cat >"$conf" <<'SSH'
Match User retepromo
 AllowTcpForwarding remote
 PermitListen 127.0.0.1:18448
 GatewayPorts no
 AllowStreamLocalForwarding no
 PermitTunnel no
Match all
SSH
sshd -t
sshd -T -C user=retepromo,host=localhost,addr=127.0.0.1 |grep -Fx 'permitlisten 127.0.0.1:18448'
systemctl reload ssh
command -v nft || apt-get install -y --no-install-recommends nftables
cat >/etc/rp-feed.nft <<'RULES'
table inet rp_feed
flush table inet rp_feed
table inet rp_feed {
 chain output {
  type filter hook output priority filter; policy accept;
  ip daddr 127.0.0.1 tcp dport 18448 meta skuid != "retepromo" reject
 }
}
RULES
cat >/etc/systemd/system/rp-feed-guard.service <<'UNIT'
[Unit]
Before=ssh.service
[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/sbin/nft -f /etc/rp-feed.nft
[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now rp-feed-guard
runuser -u retepromo -- env HOME=/home/retepromo XDG_RUNTIME_DIR=/run/user/$(id -u retepromo) bash -eu <<'USER'
mkdir -p ~/.config/systemd/user
cd ~/.config/systemd/user
cat >rp-feed.socket <<UNIT
[Socket]
ListenStream=%h/.local/share/rp-shop/shops/upstream.sock
SocketMode=0600
[Install]
WantedBy=sockets.target
UNIT
printf '[Service]\nExecStart=/usr/lib/systemd/systemd-socket-proxyd 127.0.0.1:18448\n' >rp-feed.service
systemctl --user daemon-reload
systemctl --user enable --now rp-feed.socket
USER
