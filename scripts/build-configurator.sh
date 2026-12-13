#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?Indicare la versione del modulo}
key=${2:?Indicare una chiave privata Ed25519}
output=${3:?Indicare una directory di destinazione}
target=${4:-$(go env GOOS)}
arch=${5:-$(go env GOARCH)}
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
mkdir -p "$output"
work=$(mktemp -d)
trap 'rm -f "$work/module" "$work/shop-module"; rmdir "$work"' EXIT
PILOT_VERSION="$version" npm run build:configurator
go build -trimpath -o "$work/shop-module" ./cmd/shop-module
GOOS="$target" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$version -X main.pilotOnly=${PILOT_ONLY:-false}" -o "$work/module" ./modules/product-configurator
"$work/shop-module" pack --id product-configurator --version "$version" --executable "$work/module" \
    --key "$key" --output "$output/product-configurator-$version-$target-$arch.rpmodule"
