dir=$HOME/.config/systemd/user
mkdir -p "$dir"
unit(){
    name=$1
    command=$2
    cat >"$dir/rp-$name.service" <<UNIT
[Unit]
Description=RetePromo $name
StartLimitIntervalSec=0
[Service]
WorkingDirectory=$PWD/control/current
EnvironmentFile=$PWD/store.env
EnvironmentFile=$PWD/shops.env
Environment=NODE_ENV=production
UMask=0077
ExecStart=$command
Restart=on-failure
RestartSec=5
[Install]
WantedBy=default.target
UNIT
}
unit shop-ssr "$PWD/bin/node-22.24.0 bootstrap/ssr/app.js"
unit shop-web "$PWD/control/current/bin/retepromo serve"
unit shop-queue "$PWD/control/current/bin/retepromo queue:work"
unit shop-schedule "$PWD/control/current/bin/retepromo schedule:work"
units=(rp-shop-ssr rp-shop-queue rp-shop-schedule rp-shop-web)
enabled=$(python3 -c 'import json;print(" ".join(m["id"] for m in json.load(open("modules/registry.json")) if m["enabled"] and m["id"] in ("product-configurator","central-catalog","payment-paypal","stripe")))')
for id in product-configurator central-catalog payment-paypal stripe;do
    unit "module-$id" "$PWD/bin/shop-module run --root $PWD/modules --id $id --release-root $PWD/control"
    if [[ " $enabled " == *" $id "* ]];then units+=("rp-module-$id");fi
done
systemctl --user daemon-reload
systemctl --user enable --now "${units[@]}"
curl --max-time 25 -fsS --retry 8 --retry-connrefused --retry-delay 1 http://127.0.0.1:13714/health
curl --max-time 25 -fsS --retry 8 --retry-connrefused --retry-delay 1 -H "Host: $(sed -n 's|^APP_URL=https*://||p' store.env)" http://127.0.0.1:18081/health/ready
for u in "${units[@]}";do systemctl --user is-active --quiet "$u";done
test -S shops/control.sock
