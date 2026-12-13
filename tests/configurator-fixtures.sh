#!/bin/bash
# Keep the test-only pricing rule and startup failure outside the real package.
set -euo pipefail
cd "$(dirname "$0")/.."
w=${1:?Use a private empty directory}
target=${2:-$(go env GOOS)}
arch=${3:-$(go env GOARCH)}
umask 077
mkdir "$w/publishers"
openssl genpkey -algorithm ED25519 -out "$w/signing.pem"
openssl pkey -in "$w/signing.pem" -pubout -out "$w/publishers/pilot.pem"
mkdir -p "$w/src/modules"
cp -R modules/product-configurator "$w/src/modules/"
cp -R scripts "$w/src/"
for f in cmd internal models support resources node_modules package.json go.mod go.sum tsconfig.json; do
    ln -s "$PWD/$f" "$w/src/$f"
done
cd "$w/src"
build() {
    ./scripts/build-configurator.sh "$1" "$w/signing.pem" "$w" "$target" "$arch"
}
for v in 1.0.0 1.1.0; do
    PILOT_ONLY=true build "$v"
done
# Only this candidate has an incompatible contract.
main=modules/product-configurator/main.go
cp "$main" "$w/good.go"
sed 's/contract.UI = 3/contract.UI = 99/' "$w/good.go" > "$main"
grep -q 'contract.UI = 99' "$main"
GOOS="$target" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -ldflags '-X main.version=1.2.0' -o "$w/bad" ./modules/product-configurator
cp "$w/good.go" "$main"
go run ./cmd/shop-module pack --id product-configurator --version 1.2.0 --executable "$w/bad" \
    --key "$w/signing.pem" --output "$w/product-configurator-1.2.0-$target-$arch.rpmodule"
build 3.0.0
python3 - <<'PY'
from pathlib import Path
for name, old, new in [
    ('ui/QuoteLink.vue','Calcola preventivo','Preventivo di prova B'),
    ('rules/prices.go','o.TotalCents = o.PrintCents + o.SetupCents','o.SetupCents += 100; o.TotalCents = o.PrintCents + o.SetupCents'),
]:
    path=Path('modules/product-configurator')/name
    data=path.read_text()
    assert data.count(old)==1
    path.write_text(data.replace(old,new))
PY
build 3.1.0
python3 - <<'PY'
from pathlib import Path
path=Path('modules/product-configurator/main.go')
data=path.read_text()
assert data.count('case "serve":')==1
path.write_text(data.replace('case "serve":','case "serve": return errors.New("startup failure fixture")'))
PY
build 3.2.0
