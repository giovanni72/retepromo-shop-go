#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
[[ $# -le 1 ]] || exit 2
case "${1:-}" in
 ""|--large) ;;
 *) echo "Uso: bash scripts/test-orb-fault.sh [--large]" >&2; exit 2 ;;
esac
work=$(mktemp -d /private/tmp/rp-fault.XXXXXXXX)
target=
cleanup(){
 touch "$work/stop"
 if [[ -n "$target" ]]; then wait "$target" || true; fi
 rm -rf -- "$work"
}
trap cleanup EXIT
export GOOS=linux GOARCH=arm64 CGO_ENABLED=0
go test -c -o "$work/network.test" .
go build -o "$work/shop-node" ./cmd/shop-node
mount="/mnt/mac$work"
orb -m rp-node2 bash -ec 'cd /usr; tar --exclude=bitcode -cf "$1/pg.tar" lib/postgresql/17 share/postgresql/17 lib/aarch64-linux-gnu/libpq.so.5*' sh "$mount"
cat >"$work/node.sh" <<'NODE'
set -euo pipefail
umask 077
export ORB_MODE="$3"
export ORB_FAULT_DIR="$1" ORB_SIDE="$2" NETWORK_TEST_AGENT="$1/shop-node"
tmp=$(mktemp -d)
cd "$tmp"
tar xf "$1/pg.tar"
export PATH="$tmp/lib/postgresql/17/bin:$PATH"
export LD_LIBRARY_PATH="$tmp/lib/aarch64-linux-gnu:$tmp/lib/postgresql/17/lib"
export TMPDIR="$tmp"
cleanup(){
 pg_ctl -D db -m immediate stop >/dev/null 2>&1 || true
 cd /
 rm -rf -- "$tmp"
}
trap cleanup EXIT
password=$(openssl rand -hex 24)
printf '%s\n' "$password" >pw
initdb -D db -U postgres --pwfile=pw --auth-host=scram-sha-256 --auth-local=trust --locale=C -E UTF8 >/dev/null
port=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])')
export PGHOST="$tmp" PGUSER=postgres PGPORT="$port"
pg_ctl -D db -l pg.log -o "-p $port -k $tmp -h 127.0.0.1 -c jit=off" start
createdb shop_network_test
psql -d shop_network_test -v ON_ERROR_STOP=1 -v pw="$password" <<'SQL'
CREATE ROLE move_provision LOGIN CREATEDB CREATEROLE PASSWORD :'pw';
GRANT CREATE ON SCHEMA public TO move_provision;
SQL
export ORB_URL="postgres://postgres:$password@127.0.0.1:$port/shop_network_test?sslmode=disable"
export ORB_PROVISION="postgres://move_provision:$password@127.0.0.1:$port/shop_network_test?sslmode=disable"
export ORB_FAULT_IP=$(hostname -I | awk '{print $1}')
"$1/network.test" -test.run '^TestOrbFault$' -test.v
NODE
orb -m rp-node2 bash "$mount/node.sh" "$mount" target "${1:-fault}" &
target=$!
for i in {1..120}; do
 if [[ -f "$work/ready" ]]; then break; fi
 kill -0 "$target"
 sleep 0.25
done
test -f "$work/ready"
orb -m ubuntu bash "$mount/node.sh" "$mount" source "${1:-fault}"
touch "$work/stop"
wait "$target"
target=
