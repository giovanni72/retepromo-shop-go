#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d /private/tmp/rp-bench.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
arch=$(orb -m ubuntu uname -m)
case "$arch" in
 aarch64) export GOARCH=arm64 ;;
 x86_64) export GOARCH=amd64 ;;
 *) exit 2 ;;
esac
export CGO_ENABLED=0 GOOS=linux
go version
go test -c -o "$work/shops" ./internal/shops
go test -c -o "$work/box" ./internal/tenantbox
orb -m ubuntu bash -ec '
 dir=$(mktemp -d)
 trap "rm -rf -- $dir" EXIT
 cp "$1/shops" "$1/box" "$dir/"
 cd "$dir"
 uname -sm
 nproc
 free -h
 TEST_LINUX_ISOLATION=1 "$dir/box" -test.run "^TestShopSandbox$" -test.v
 ./shops -test.run "^Test(PanelReads|HealthSweep|RoutingAndSeparation|StorefrontAccess)" -test.bench "^Benchmark(DomainRouting|NetworkPanel)$" -test.benchmem -test.benchtime=1s -test.count=3
' bash "/mnt/mac$work"
