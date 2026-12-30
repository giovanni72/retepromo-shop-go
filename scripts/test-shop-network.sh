#!/usr/bin/env bash
set -euo pipefail
if ! command -v pg_dump >/dev/null && [[ -x /opt/homebrew/opt/libpq/bin/pg_dump ]]; then
    export PATH="/opt/homebrew/opt/libpq/bin:$PATH"
fi
export NETWORK_TEST_ISOLATION="${NETWORK_TEST_ISOLATION:-development}"
export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
container=$(docker run --rm -d -e POSTGRES_PASSWORD -e POSTGRES_DB=shop_network_test -p 127.0.0.1::5432 postgres:17-alpine)
catalog_worker=
config_worker=
worker=
work=
cleanup() {
    if [[ -n ${ai_worker:-} ]]; then
        kill "$ai_worker" 2>/dev/null || true
        wait "$ai_worker" || true
    fi
    if [[ -n $config_worker ]]; then
        kill "$config_worker" 2>/dev/null || true
        wait "$config_worker" 2>/dev/null || true
    fi
    if [[ -n $catalog_worker ]]; then
        kill "$catalog_worker" 2>/dev/null || true
        wait "$catalog_worker" || true
    fi
    if [[ -n ${worker:-} ]]; then
        kill "$worker" 2>/dev/null || true
        wait "$worker" || true
    fi
    docker stop -t 2 "$container" >/dev/null
    if [[ -n ${work:-} ]]; then rm -rf -- "$work"; fi
}
trap cleanup EXIT
work=$(mktemp -d /tmp/shops-test.XXXXXXXX)
export NETWORK_TEST_MODULES="$work/modules"
go build -o "$work/tool" ./cmd/shop-module
# Keep real module IPC and verification, with no external API traffic.
printf '{"Replace":{"modules/stripe/test_transport.go":"tests/testdata/payments/transport.go","modules/payment-paypal/test_transport.go":"tests/testdata/payments/transport.go"}}' >"$work/overlay.json"
go build -overlay "$work/overlay.json" -o "$work/stripe" ./modules/stripe
go build -overlay "$work/overlay.json" -o "$work/payment-paypal" ./modules/payment-paypal
digest=$("$work/tool" pack --id payment-paypal --version 1.0.0 --executable "$work/payment-paypal" --output "$work/paypal.rpmodule" | python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])')
"$work/tool" install --root "$NETWORK_TEST_MODULES" --artifact "$work/paypal.rpmodule" --expect "$digest" >/dev/null
digest=$("$work/tool" pack --id stripe --version 1.0.0 --executable "$work/stripe" --output "$work/stripe.rpmodule" | python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])')
"$work/tool" install --root "$NETWORK_TEST_MODULES" --artifact "$work/stripe.rpmodule" --expect "$digest" >/dev/null
PILOT_VERSION=4.0.0 npm run build:configurator >"$work/config-build.log"
go build -o "$work/config" ./modules/product-configurator
digest=$("$work/tool" pack --id product-configurator --version 4.0.0 --executable "$work/config" --output "$work/config.rpmodule" | python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])')
"$work/tool" install --root "$NETWORK_TEST_MODULES" --artifact "$work/config.rpmodule" --expect "$digest" >/dev/null
"$work/tool" enable --root "$NETWORK_TEST_MODULES" --id product-configurator >/dev/null
"$work/tool" run --root "$NETWORK_TEST_MODULES" --id product-configurator &
config_worker=$!
go build -o "$work/central" ./modules/central-catalog
digest=$("$work/tool" pack --id central-catalog --version 1.1.0 --executable "$work/central" --output "$work/central.rpmodule" | python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])')
"$work/tool" install --root "$NETWORK_TEST_MODULES" --artifact "$work/central.rpmodule" --expect "$digest" >/dev/null
"$work/tool" enable --root "$NETWORK_TEST_MODULES" --id central-catalog >/dev/null
"$work/tool" run --root "$NETWORK_TEST_MODULES" --id central-catalog &
catalog_worker=$!
if [[ ${NETWORK_TEST_OMLX:-} == 1 || ${NETWORK_TEST_OMLX:-} == fixture ]]; then
    if [[ $NETWORK_TEST_OMLX == fixture ]]; then
        printf '{"Replace":{"modules/ai-assistant/test_transport.go":"tests/testdata/ai/transport.go"}}' >"$work/ai-overlay.json"
        go build -overlay "$work/ai-overlay.json" -o "$work/ai" ./modules/ai-assistant
        (umask 077; printf '{"auth":{"api_key":"fixture"}}' >"$NETWORK_TEST_MODULES/ai-assistant.settings.json")
    else
        go build -o "$work/ai" ./modules/ai-assistant
    fi
    digest=$("$work/tool" pack --id ai-assistant --version 1.12.0 --executable "$work/ai" --output "$work/ai.rpmodule" | python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])')
    "$work/tool" install --root "$NETWORK_TEST_MODULES" --artifact "$work/ai.rpmodule" --expect "$digest" >/dev/null
    "$work/tool" enable --root "$NETWORK_TEST_MODULES" --id ai-assistant >/dev/null
    "$work/tool" run --root "$NETWORK_TEST_MODULES" --id ai-assistant &
    ai_worker=$!
fi
go build -o "$work/koala" ./modules/koala-import
digest=$("$work/tool" pack --id koala-import --version 1.0.0 --executable "$work/koala" --output "$work/koala.rpmodule" | python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])')
"$work/tool" install --root "$NETWORK_TEST_MODULES" --artifact "$work/koala.rpmodule" --expect "$digest" >/dev/null
"$work/tool" enable --root "$NETWORK_TEST_MODULES" --id koala-import >/dev/null
"$work/tool" run --root "$NETWORK_TEST_MODULES" --id koala-import &
worker=$!
for i in {1..60}; do
    if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
    sleep 0.5
done
port=$(docker port "$container" 5432/tcp | cut -d: -f2)
export NETWORK_TEST_URL="postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$port/shop_network_test?sslmode=disable"
if [[ $# == 1 ]]; then
    "$1" -test.run '^TestShopNetwork$' -test.v
else
    go test -count=1 -run '^TestShopNetwork$' -v .
fi
