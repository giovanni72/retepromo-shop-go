#!/usr/bin/env bash
# Build, verify and run an isolated configurator for the three-store exercise.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
work=$(mktemp -d /tmp/rp-saas.XXXXXXXX)
pid=
cleanup() {
    if [[ -n "$pid" ]]; then
        kill "$pid" 2>/dev/null || true
        wait "$pid" || true
    fi
    rm -rf "$work"
}
trap cleanup EXIT
openssl genpkey -algorithm ED25519 -out "$work/signing.pem"
openssl pkey -in "$work/signing.pem" -pubout -out "$work/public.pem"
./scripts/build-configurator.sh 4.0.0 "$work/signing.pem" "$work" >"$work/build.log" || { tail "$work/build.log"; exit 1; }
go build -trimpath -o "$work/shop-module" ./cmd/shop-module
cli="$work/shop-module"
export RP_PLATFORM_TEST_MODULES="$work/modules"
root="$RP_PLATFORM_TEST_MODULES"
"$cli" init --root "$root"
files=("$work"/product-configurator-*.rpmodule)
digest=$("$cli" verify --artifact "${files[0]}" --key "$work/public.pem" | python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])')
"$cli" install --artifact "${files[0]}" --key "$work/public.pem" --expect "$digest" --root "$root"
"$cli" enable --root "$root" --id product-configurator
"$cli" run --root "$root" --id product-configurator &
pid=$!
for i in {1..100}; do
    if [[ -S "$root/product-configurator.sock" ]]; then break; fi
    sleep 0.1
done
test -S "$root/product-configurator.sock"
bash scripts/test-platform.sh
