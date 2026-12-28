test "$(cat /opt/retepromo/owner)" = "$node"
test "$(runuser -u postgres -- psql -XAt -d rpnode -c "SELECT NOT EXISTS(SELECT FROM managed_shops) AND NOT EXISTS(SELECT FROM managed_placements) AND NOT EXISTS(SELECT FROM managed_transfers WHERE step<>'done' OR cleanup_at IS NOT NULL)")" = t
runuser -u retepromo -- env HOME=/home/retepromo XDG_RUNTIME_DIR=/run/user/$(id -u retepromo) bash -eu <<'USER'
cd "$HOME/.config/systemd/user"
shopt -s nullglob
for f in rp-feed.socket rp-feed.service rp-check.timer rp-check.service rp-monitor.timer rp-monitor.service rp-dist.service rp-shop-{supervisor,edge,web,queue,schedule,ssr}.service rp-module-{product-configurator,central-catalog,payment-paypal,stripe}.service;do
    if test -f "$f";then
        systemctl --user disable --now "$f"
        mv "$f" "$f.retired"
    fi
done
systemctl --user daemon-reload
if test -f "$HOME/.ssh/authorized_keys"; then
    sed -i '/restrict,port-forwarding,command="\/bin\/false"/d' "$HOME/.ssh/authorized_keys"
    sed -i '\|command="/home/retepromo/.local/share/rp-shop/bin/renew"|d' "$HOME/.ssh/authorized_keys"
    sed -i '\|command="/home/retepromo/.local/share/rp-shop/bin/shop-node /home/retepromo/.local/share/rp-shop/shops/control.sock"|d' "$HOME/.ssh/authorized_keys"
fi
USER
if grep -qx 'Description=RetePromo Restic tmpfs' /etc/systemd/system/run-rpbackup.mount 2>/dev/null; then
    systemctl disable --now run-rpbackup.mount
fi
