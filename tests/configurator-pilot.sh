#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
: "${PILOT_TEST_DATABASE_URL:?Indicare un database PostgreSQL di prova usa e getta}"
umask 077
w=$(mktemp -d)
trap 'rm -rf "$w"' EXIT
mkdir "$w/publishers"
openssl genpkey -algorithm ED25519 -out "$w/signing.pem"
openssl pkey -in "$w/signing.pem" -pubout -out "$w/publishers/pilot.pem"
go build -trimpath -o "$w/shop-module" ./cmd/shop-module
npm run build:ssr > "$w/build.log" || { tail -30 "$w/build.log"; exit 1; }
find public/build bootstrap/ssr -type f -exec shasum -a 256 {} + > "$w/host.sha"
for v in 1.0.0 1.1.0; do
    PILOT_ONLY=true ./scripts/build-configurator.sh "$v" "$w/signing.pem" "$w"
done
# Change only the UI contract in the negative fixture, without touching the source file.
sed 's/contract.UI = 2/contract.UI = 99/' modules/product-configurator/main.go > "$w/bad.go"
node -e 'console.log(JSON.stringify({Replace:{[process.cwd()+"/modules/product-configurator/main.go"]:process.argv[1]}}))' "$w/bad.go" > "$w/overlay.json"
go build -overlay "$w/overlay.json" -trimpath -ldflags '-X main.version=1.2.0' -o "$w/bad" ./modules/product-configurator
"$w/shop-module" pack --id product-configurator --version 1.2.0 --executable "$w/bad" \
    --key "$w/signing.pem" --output "$w/product-configurator-1.2.0-$(go env GOOS)-$(go env GOARCH).rpmodule"
./scripts/build-configurator.sh 3.0.0 "$w/signing.pem" "$w"
DATABASE_URL="$PILOT_TEST_DATABASE_URL" DB_WRITE_URL="$PILOT_TEST_DATABASE_URL" DB_READ_HOSTS='' \
    CONFIGURATOR_BROWSER=1 CONFIGURATOR_PILOT_DIR="$w" go test ./cmd/shop-release ./internal/shopmodules -run TestConfigurator -count=1 -v
node tests/configurator-pilot.mjs "$w"
shasum -a 256 -c "$w/host.sha" --quiet
