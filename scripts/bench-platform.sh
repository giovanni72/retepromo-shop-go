#!/usr/bin/env bash
# All measured processes share the same cgroup. Only generated test data is mounted.
set -euo pipefail
cd "$(dirname "$0")/.."
dest=${1:?Indicare la directory degli esiti}
mkdir -p "$dest"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
npm run build:ssr >"$work/build.log" || { tail "$work/build.log"; exit 1; }
mkdir -p "$work/public" "$work/bootstrap" "$work/resources"
cp -R public/build "$work/public/"
cp -R bootstrap/ssr "$work/bootstrap/"
cp -R resources/views "$work/resources/"
cp go.mod "$work/"
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -trimpath -c -o "$work/bench" ./internal/platform
cat >"$work/start" <<'SH'
set -eu
mkdir -p /tmp/db
initdb -D /tmp/db --auth=trust --encoding=UTF8 --locale=C >/dev/null
pg_ctl -D /tmp/db -o "-h 127.0.0.1 -c max_connections=140 -c shared_buffers=128MB" -l /tmp/pg.log -w start >/dev/null
createdb -h 127.0.0.1 retepromo_platform_test
node bootstrap/ssr/app.js >/tmp/ssr.log 2>&1 &
export RP_PLATFORM_TEST_URL='postgres://postgres:temporary@127.0.0.1:5432/retepromo_platform_test?sslmode=disable'
if ! ./bench -test.run '^TestPlatformCapacity$' -test.v -test.timeout=25m; then
    tail -10 /tmp/ssr.log
    tail -5 /tmp/pg.log
    exit 1
fi
SH
cat >"$work/Dockerfile" <<'DOCKER'
FROM postgres:17-alpine
RUN apk add --no-cache nodejs
WORKDIR /shop
COPY . .
RUN chmod -R a+rX /shop
USER postgres
DOCKER
image=$(docker build -q "$work")
for cpu in ${RP_BENCH_CPUS:-2 4 8 16}; do
    case "$cpu" in 2|4|8|16) ;; *) exit 2;; esac
    ram=$((cpu*2))
    docker run --rm --network none --cpuset-cpus="0-$((cpu-1))" --cpus="$cpu" --memory="${ram}g" --memory-swap="${ram}g" \
      -e GOMAXPROCS="$cpu" -e RP_CAPACITY="${RP_CAPACITY:-100}" -e RP_SECONDS="${RP_SECONDS:-10}" \
      --entrypoint sh "$image" start 2>&1 |grep --line-buffered -v -E "^(GET +|Processing jobs)" |tee "$dest/${cpu}cpu.log"
done
