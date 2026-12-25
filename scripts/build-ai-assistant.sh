#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?Indicare la versione del modulo}
key=${2:?Indicare una chiave privata Ed25519}
output=${3:?Indicare una directory di destinazione}
target=${4:-$(go env GOOS)}
arch=${5:-$(go env GOARCH)}
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
if [[ "$target" == all ]]; then
    platforms=(darwin/arm64 linux/arm64)
else
    platforms=("$target/$arch")
fi
umask 077
mkdir -p "$output"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
openssl pkey -in "$key" -pubout -out "$work/signer.pem"
go build -trimpath -o "$work/shop-module" ./cmd/shop-module
for platform in "${platforms[@]}"; do
    target=${platform%/*}
    arch=${platform#*/}
    name="ai-assistant-$version-$target-$arch.rpmodule"
    GOOS="$target" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath \
        -ldflags "-s -w -X main.version=$version" -o "$work/module" ./modules/ai-assistant
    "$work/shop-module" pack --id ai-assistant --version "$version" --executable "$work/module" \
        --key "$key" --output "$work/$name" >/dev/null
    "$work/shop-module" verify --artifact "$work/$name" --key "$work/signer.pem"
done
# Publish only verified files, never replacing an existing signed package.
for file in "$work"/*.rpmodule; do
    (set -C; cat "$file" > "$output/${file##*/}")
done
