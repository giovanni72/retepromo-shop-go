#!/usr/bin/env bash
# Run after npm run build with Playwright available on NODE_PATH.
set -euo pipefail
cd "$(dirname "$0")/.."
project=$PWD
work=$(mktemp -d)
container=
server=
cleanup() {
    if [[ -n $server ]]; then
        kill "$server" 2>/dev/null || true
        wait "$server" || true
    fi
    if [[ -n $container ]]; then docker stop -t 2 "$container" >/dev/null; fi
    rm -rf -- "$work"
}
trap cleanup EXIT
go build -o "$work/shop" .
cp go.mod "$work/"
ln -s "$project/public" "$work/public"
cd "$work"
export POSTGRES_PASSWORD APP_KEY APP_URL DATABASE_URL HOME_EDITOR_PASSWORD
POSTGRES_PASSWORD=$(openssl rand -hex 24)
APP_KEY="base64:$(openssl rand -base64 32)"
HOME_EDITOR_PASSWORD=$(openssl rand -hex 20)
container=$(docker run --rm -d -e POSTGRES_PASSWORD -e POSTGRES_DB=home_editor_test -p 127.0.0.1::5432 postgres:17-alpine)
address=$(docker port "$container" 5432/tcp)
[[ $address =~ ^127\.0\.0\.1:[0-9]+$ ]]
for i in {1..60}; do
    if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
    sleep 0.3
done
DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@$address/home_editor_test?sslmode=disable"
export DB_WRITE_URL="$DATABASE_URL" DB_READ_HOSTS='' DB_READ_URL='' APP_ENV=testing SHOPS_ENABLED=false
export CATALOG_MEDIA_ROOT="$work/media"
export CACHE_STORE=memory INERTIA_SSR=false MAIL_MAILER=log QUEUE_CONNECTION=sync OTEL_SDK_DISABLED=true BCRYPT_ROUNDS=4
port=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])')
APP_URL="http://127.0.0.1:$port"
./shop migrate --force >migration.log 2>&1 || { tail migration.log; exit 1; }
export HOME_EDITOR_SETUP
HOME_EDITOR_SETUP=$(./shop admin:setup-code | grep -Eo '[a-zA-Z0-9_-]{43}' | head -1)
./shop serve --host 127.0.0.1 --port "$port" >web.log 2>&1 &
server=$!
for i in {1..80}; do
    if curl -fs "$APP_URL/health/ready" | grep -qx ready; then break; fi
    sleep 0.1
done
curl -fsS "$APP_URL/health/ready" | grep -qx ready || { tail web.log; exit 1; }
node "$project/tests/home-editor.mjs" || { tail web.log; exit 1; }
