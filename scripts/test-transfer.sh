#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ -d /opt/homebrew/opt/libpq/bin ]]; then export PATH="/opt/homebrew/opt/libpq/bin:$PATH"; fi
export NETWORK_TEST_ISOLATION="${NETWORK_TEST_ISOLATION:-development}"
export POSTGRES_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
work=$(mktemp -d /tmp/move.XXXXXXXX)
workers=()
containers=()
cleanup(){
 for pid in "${workers[@]}"; do kill "$pid" 2>/dev/null || true; wait "$pid" || true; done
 rm -rf -- "$work"; for id in "${containers[@]}"; do docker stop -t 2 "$id" >/dev/null; done; }
trap cleanup EXIT
export NETWORK_TEST_AGENT="$work/shop-node"
go build -o "$NETWORK_TEST_AGENT" ./cmd/shop-node
go build -o "$work/tool" ./cmd/shop-module
PILOT_VERSION=4.0.0 npm run build:configurator >"$work/config-build.log"
for module in product-configurator central-catalog stripe payment-paypal ai-assistant; do
 version=4.0.0
 if [[ "$module" == ai-assistant ]]; then version=1.11.0; fi
 if [[ "$module" == central-catalog ]]; then version=1.1.0; fi
 if [[ "$module" == stripe || "$module" == payment-paypal ]]; then version=1.0.0; fi
 go build -o "$work/$module" "./modules/$module"
 digest=$("$work/tool" pack --id "$module" --version "$version" --executable "$work/$module" --output "$work/$module.rpmodule" | python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])')
 for side in SOURCE TARGET; do
  root="$work/$side"
  export "NETWORK_${side}_MODULES=$root"
  "$work/tool" install --root "$root" --artifact "$work/$module.rpmodule" --expect "$digest" >/dev/null
  if [[ "$module" == stripe || "$module" == payment-paypal ]]; then continue; fi
  "$work/tool" enable --root "$root" --id "$module" >/dev/null
  "$work/tool" run --root "$root" --id "$module" &
  workers+=("$!")
 done
done
for side in SOURCE TARGET; do
 id=$(docker run --rm -d -e POSTGRES_PASSWORD -e POSTGRES_DB=shop_network_test -p 127.0.0.1::5432 postgres:17-alpine)
 containers+=("$id")
 port=$(docker port "$id" 5432/tcp | cut -d: -f2)
 export "NETWORK_${side}_URL=postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$port/shop_network_test?sslmode=disable"
done
for id in "${containers[@]}"; do
 for i in {1..60}; do if docker exec "$id" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi; sleep 0.5; done
done
go test -count=1 -run '^TestTransferNodes$' -v .
PLAN_TEST_POSTGRES="$NETWORK_SOURCE_URL" go test -count=1 -run '^(TestPlanRegistry|TestAlertTransitions|TestRegistryVault|TestLostReservation)$' -v ./internal/shops
