#!/bin/bash
# Linux arm64, disposable PostgreSQL URL on stdin, absolute kit and shop paths.
set -euo pipefail
umask 077
kit=${1:?}
repo=${2:?}
read -r DATABASE_URL
[[ $DATABASE_URL == postgres://*/phase6vm\?* ]]
dir=$(mktemp -d /tmp/rp6-test-XXXXXX)
cd "$dir"
units=()
runtime=${XDG_RUNTIME_DIR:?}/systemd/user
cleanup() {
    set +e
    if (( ${#units[@]} )); then
        systemctl --user stop "${units[@]}"
        systemctl --user reset-failed "${units[@]}" 2>/dev/null
        for service in "${units[@]}"; do rm -f "$runtime/$service"; done
        systemctl --user daemon-reload
    fi
    rm -rf "$dir"
}
trap cleanup EXIT
mkdir -p control media public publishers "$runtime"
cp "$kit"/{app,shop-module,supervisor.test,koala-import,stripe,product-configurator-3.*.rpmodule} .
chmod +x app shop-module supervisor.test koala-import stripe
cp "$kit/publishers/pilot.pem" publishers/
shift 2
for package_dir in "$@"; do
    for version in 3.0.1 4.0.0; do
        package="$package_dir/product-configurator-$version-linux-arm64.rpmodule"
        if [[ -f "$package" ]]; then
            cp "$package" .
            cp "$package_dir/firmatario-test.pub.pem" "publishers/test-$version.pem"
        fi
    done
done
cp "$repo/go.mod" .
cp -R "$repo/public/build" public/
port=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])')
cat >shop.env <<ENV
APP_ENV=local
APP_DEBUG=false
APP_KEY=base64:$(openssl rand -base64 32)
APP_URL=http://127.0.0.1:$port
DATABASE_URL=$DATABASE_URL
DB_WRITE_URL=$DATABASE_URL
CATALOG_MEDIA_ROOT=$dir/media
SHOP_MODULE_ROOT=$dir/modules
SHOP_MODULE_PUBLISHERS_DIR=$dir/publishers
SHOP_CONFIGURATOR=auto
INERTIA_SSR=false
SESSION_DRIVER=database
CACHE_STORE=database
QUEUE_CONNECTION=sync
MAIL_MAILER=log
OTEL_SDK_DISABLED=true
ENV
./shop-module init --root "$dir/modules"
printf 'STRIPE_ACCOUNT_ID=acct_fixture\nSTRIPE_SECRET_KEY=sk_test_fixture\nSTRIPE_WEBHOOK_SECRET=whsec_fixture\n' >stripe.env
unit() {
    local service="${dir##*/}-$1.service"
    (set -C; cat >"$runtime/$service" <<UNIT
[Unit]
StartLimitIntervalSec=0
[Service]
Type=exec
WorkingDirectory=$dir
$2
ExecStart=$dir/$3
UNIT
    )
    units+=("$service")
}
for id in stripe koala-import product-configurator; do
    unit "$id" "" "shop-module run --root $dir/modules --id $id"
    [[ $id != product-configurator ]] || continue
    digest=$(./shop-module pack --id "$id" --version 1.0.0 --executable "$dir/$id" --output "$dir/$id.rpmodule" | python3 -c 'import sys,json;print(json.load(sys.stdin)["manifest_sha256"])')
    ./shop-module install --root "$dir/modules" --artifact "$dir/$id.rpmodule" --expect "$digest"
    args=()
    if [[ $id == stripe ]]; then args=(--env "$dir/stripe.env"); fi
    ./shop-module enable --root "$dir/modules" --id "$id" "${args[@]}"
done
unit web "EnvironmentFile=$dir/shop.env" "app serve --host 127.0.0.1 --port $port"
systemctl --user daemon-reload
while IFS= read -r line;do export "$line";done <shop.env
./app migrate --force
CONFIGURATOR_SYSTEMD_TEST="$dir" ./supervisor.test -test.run '^TestConfiguratorSystemd$' -test.v || {
    for service in "${units[@]}";do journalctl --user -u "$service" -n 6 --no-pager;done
    exit 1
}
