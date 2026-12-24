dir=$HOME/.config/systemd/user
mkdir -p "$dir"
sed -i -E '/^(SHOPS_NODE_UPDATES|RELEASE_(UPDATE_SOCKET|FEED_URL|PUBLIC_KEY|CHANNEL))=/d' shops.env
channel=$(python3 -c 'import json;print(json.load(open("control/activation.json"))["active"]["channel"])')
[[ $channel == stable || $channel == preview ]]
cat >>shops.env <<ENV
SHOPS_NODE_UPDATES=true
RELEASE_UPDATE_SOCKET=$PWD/control/control.sock
RELEASE_PUBLIC_KEY=$PWD/release.pub.pem
RELEASE_FEED_URL=$feedurl
RELEASE_CHANNEL=$channel
ENV
args=""
for id in product-configurator central-catalog stripe payment-paypal;do
 args+=" --managed-module $id=rp-module-$id.service"
done
cat >"$dir/rp-shop-supervisor.service" <<UNIT
[Unit]
Description=RetePromo release supervisor
[Service]
WorkingDirectory=$PWD
EnvironmentFile=$PWD/shops.env
UMask=0077
ExecStart=$PWD/bin/shop-release supervise --root $PWD/control --env $PWD/store.env --key $PWD/release.pub.pem --feed-url $feedurl --channel $channel --web rp-shop-web.service --writer rp-shop-queue.service --writer rp-shop-schedule.service --ssr rp-shop-ssr.service --probe http://127.0.0.1:18081$args
Restart=on-failure
RestartSec=10
[Install]
WantedBy=default.target
UNIT
systemctl --user daemon-reload
systemctl --user enable --now rp-shop-supervisor
for i in {1..15};do
 if test -S control/control.sock && systemctl --user is-active --quiet rp-shop-supervisor;then break;fi
 sleep 1
done
test -S control/control.sock
systemctl --user is-active --quiet rp-shop-supervisor
