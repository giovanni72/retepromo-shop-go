#!/bin/bash
# Rehearse on an isolated database. Never point this script at a running shop.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
root=$PWD
results=${1:-}
forward_only=false
if [[ "$results" == --forward-only ]]; then
    forward_only=true
    results=
fi
w=$(mktemp -d /tmp/rp7.XXXXXXXX)
container=
web=
koala=
configurator=
stop() {
    if [[ -n "$1" ]]; then kill "$1" 2>/dev/null || true; wait "$1" || true; fi
}
cleanup() {
    stop "$web"
    stop "$configurator"
    stop "$koala"
    if [[ -n "$container" ]]; then docker stop -t 2 "$container" >/dev/null; fi
    rm -rf "$w"
}
trap cleanup EXIT
node -e 'require.resolve("playwright")'
mkdir -p "$w/old" "$w/current/public"
npm run build >"$w/build.log" 2>&1 || { tail "$w/build.log"; exit 1; }
cp -R public/build "$w/current/public/"
git archive 819d043 | tar -xf - -C "$w/old"
cp tests/feature/configurator_migration_test.go "$w/old/tests/feature/"
(
    cd "$w/old"
    ln -s "$root/node_modules" node_modules
    npm run build >"$w/old-build.log" 2>&1 || { tail "$w/old-build.log"; exit 1; }
    go test -c -o "$w/legacy.test" ./tests/feature
    go build -trimpath -o "$w/oldbin/" . ./cmd/shop-module
)
if ! "$forward_only"; then
    # Last independently tested rollback with schema 174.
    previous=21372bdb647ce16053f384cd200d86a8355a8676
    if ! git diff --quiet "$previous" -- database/migrations/migrations.go; then
        echo 'Registro migrazioni cambiato. Rivalutare la revisione di rientro del configuratore.' >&2
        exit 1
    fi
    mkdir "$w/previous"
    git archive "$previous" | tar -xf - -C "$w/previous"
    cp tests/feature/configurator_migration_test.go "$w/previous/tests/feature/"
    (
        cd "$w/previous"
        ln -s "$root/node_modules" node_modules
        npm run build >"$w/previous-build.log" 2>&1 || { tail "$w/previous-build.log"; exit 1; }
        go test -c -o "$w/previous.test" ./tests/feature
        go build -trimpath -o "$w/previousbin/" . ./cmd/shop-module
    )
fi
go test -c -o "$w/current.test" ./tests/feature
go build -trimpath -o "$w/newbin/" . ./cmd/shop-module ./cmd/shop-release ./modules/koala-import
openssl genpkey -algorithm ED25519 -out "$w/signing.pem"
openssl pkey -in "$w/signing.pem" -pubout -out "$w/public.pem"
./scripts/build-configurator.sh 4.0.0 "$w/signing.pem" "$w"
cd "$w"
key=$(openssl rand -base64 32)
export APP_ENV=testing APP_KEY="base64:$key" SHOP_MODULE_ROOT="$w/modules" SHOP_CONFIGURATOR=embedded
export CATALOG_MEDIA_ROOT="$w/media" DB_READ_HOSTS='' DB_READ_URL='' CACHE_STORE=memory INERTIA_SSR=false MAIL_MAILER=log QUEUE_CONNECTION=sync OTEL_SDK_DISABLED=true
mkdir media
cp "$root/docs/configuratore-fase-0/it-wizard.png" media/fixture.png
password=$(openssl rand -hex 20)
container=$(docker run --rm -d -p 127.0.0.1::5432 --tmpfs /var/lib/postgresql/data -e POSTGRES_PASSWORD="$password" -e POSTGRES_DB=rp7_legacy postgres:17-alpine)
port=$(docker port "$container" 5432/tcp | cut -d: -f2)
[[ $port =~ ^[0-9]+$ ]]
for i in {1..60};do
    if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres -d rp7_legacy >/dev/null; then break; fi
    sleep 1
done
database() {
    export DATABASE_URL="postgres://postgres:$password@127.0.0.1:$port/rp7_$1?sslmode=disable"
    export DB_WRITE_URL="$DATABASE_URL" RP7_STEP="$1"
}
database legacy
cli=./newbin/shop-module
"$cli" init --root "$SHOP_MODULE_ROOT"
digest() {
    python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])'
}
install_module() {
    local manifest
    manifest=$("$cli" verify --artifact "$2" --key "$w/public.pem" | digest)
    "$cli" install --artifact "$2" --key "$w/public.pem" --expect "$manifest" --root "$SHOP_MODULE_ROOT"
    "$cli" enable --root "$SHOP_MODULE_ROOT" --id "$1"
    export RP7_DIGEST="$manifest"
}
start_module() {
    "$cli" run --root "$SHOP_MODULE_ROOT" --id "$1" &
    pid=$!
    for i in {1..100}; do
        if [[ -S "$SHOP_MODULE_ROOT/$1.sock" ]]; then return; fi
        sleep 0.1
    done
    stop "$pid"
    exit 1
}
"$cli" pack --id koala-import --version 1.0.0 --executable "$w/newbin/koala-import" --output "$w/koala.rpmodule" --key "$w/signing.pem"
install_module koala-import "$w/koala.rpmodule"
./oldbin/app migrate --force >migration.log 2>&1 || { tail migration.log; exit 1; }
run_step() {
    echo "Testing $RP7_STEP"
    local project="$w/current" binary="$w/newbin/app" http_port
    if [[ $1 == legacy ]];then project="$w/old"; binary="$w/oldbin/app";fi
    if [[ $1 == previous ]];then project="$w/previous"; binary="$w/previousbin/app";fi
    (cd "$project"; "$w/$1.test" -test.run '^TestConfiguratorMigration$' -test.v)
    http_port=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])')
    export APP_URL="http://127.0.0.1:$http_port"
    (cd "$project"; exec "$binary" serve --host 127.0.0.1 --port "$http_port") >web.log 2>&1 &
    web=$!
    for i in {1..100}; do
        if curl -fs "$APP_URL/health/ready" | grep -qx ready; then break; fi
        sleep 0.1
    done
    kill -0 "$web"
    curl -fsS "$APP_URL/health/ready" | grep -qx ready
    node "$root/tests/configurator-migration.mjs" "$APP_URL" "$RP7_STEP"
    stop "$web"
    web=
    unset APP_URL
}
start_module koala-import
koala=$pid
run_step legacy
stop "$koala"
koala=
# Before migration 000122 a missing list_id is equivalent to an unassigned list.
snapshot() {
    docker exec "$container" psql -U postgres -XAt -v ON_ERROR_STOP=1 -d "rp7_$1" -c "
    SELECT count(*),sum(gross_cents), (SELECT count(*) FROM print_artworks),
        (SELECT count(*) FROM print_combinations),(SELECT count(*) FROM print_prices),
        (SELECT sum(stock) FROM catalog_variants) FROM shop_orders;
    SELECT 'order',id,sha256(convert_to(row_to_json(o)::text,'UTF8')) FROM shop_orders o ORDER BY id;
    SELECT 'artwork',id,sha256(content) FROM print_artworks ORDER BY id;
    SELECT 'prices',sha256(convert_to(string_agg(row_to_json(p)::text,',' ORDER BY p.combination_id,p.tier_id),'UTF8')) FROM print_prices p;
    SELECT 'combinations',sha256(convert_to(string_agg((jsonb_build_object('list_id',NULL) || to_jsonb(c))::text,',' ORDER BY c.id),'UTF8')) FROM print_combinations c;"
}
clone_db() {
    snapshot "$1" > "$1.before"
    docker exec "$container" pg_dump -U postgres -Fc "rp7_$1" > "$1.dump"
    docker exec "$container" createdb -U postgres "rp7_$2"
    docker exec -i "$container" pg_restore -U postgres -e -d "rp7_$2" < "$1.dump"
    snapshot "$2" > "$2.after"
    cmp "$1.before" "$2.after"
    echo "$1 -> $2: orders|cents|files|combinations|prices|stock"
    head -1 "$1.before"
    database "$2"
}
printf 'SHOP_CONFIGURATOR=%s\nSHOP_MODULE_ROOT=%s\nAPP_KEY=%s\nDATABASE_URL=%s\n' "$SHOP_CONFIGURATOR" "$SHOP_MODULE_ROOT" "$APP_KEY" "$DATABASE_URL" >store.env
tar -cf backup.tar store.env modules media oldbin newbin public.pem old/public/build
mkdir restored
tar -xf backup.tar -C restored
for item in store.env modules media oldbin newbin public.pem old/public/build; do diff -qr "$item" "restored/$item";done
clone_db legacy module
export SHOP_CONFIGURATOR=auto
./newbin/app deployment-check plan
./newbin/app migrate --force
snapshot module > migrated
cmp legacy.before migrated
install_module product-configurator "$w"/product-configurator-4.0.0-*.rpmodule
start_module koala-import
koala=$pid
start_module product-configurator
configurator=$pid
run_step current
snapshot module > current.snapshot
grep -qx '3|178000|2|122|1220|450' current.snapshot
if "$forward_only"; then
    echo 'Forward migration and new purchases verified'
    exit 0
fi
if [[ -n "$results" ]]; then
    (cd "$root"; CONFIGURATOR_BENCH_ROOT="$SHOP_MODULE_ROOT" ./tests/configurator-baseline.sh "$results")
fi
stop "$configurator"
configurator=
stop "$koala"
koala=
cp modules/registry.json active-registry.json
"$cli" disable --root "$SHOP_MODULE_ROOT" --id product-configurator
if ./oldbin/shop-module status --root "$SHOP_MODULE_ROOT" >legacy-status.log 2>&1; then
    echo 'Legacy accepted unknown module'
    exit 1
fi
grep -q 'registro dei moduli non valido' legacy-status.log
# This offline fixture has no other registry writers. Only restore after comparing
# every unrelated entry, including installation IDs, to the verified backup.
python3 - <<'PY'
import json,pathlib
entries=json.loads(pathlib.Path("modules/registry.json").read_text())
saved=json.loads(pathlib.Path("restored/modules/registry.json").read_text())
target=[e for e in entries if e['id']=='product-configurator']
if len(target)!=1 or target[0]['enabled'] or [e for e in entries if e not in target]!=saved:
    raise SystemExit('Unexpected registry change')
PY
cp restored/modules/registry.json modules/registry.next
mv modules/registry.next modules/registry.json
./oldbin/shop-module status --root "$SHOP_MODULE_ROOT"
clone_db module return
export SHOP_CONFIGURATOR=embedded
# Refuse the incompatible historical binary before serving any requests.
if ./oldbin/app deployment-check plan >old-plan.log 2>&1; then
    echo 'Unexpectedly accepted a newer schema'
    exit 1
fi
grep -q 'non sono un prefisso' old-plan.log || { cat old-plan.log; exit 1; }
echo 'Incompatible legacy rollback blocked before startup'
snapshot return > blocked
cmp module.before blocked

# Keep the latest sales and the installed module. Only the shop is rolled back.
cp active-registry.json modules/registry.next
mv modules/registry.next modules/registry.json
export SHOP_CONFIGURATOR=auto
cli=./previousbin/shop-module
./previousbin/app deployment-check plan
start_module koala-import
koala=$pid
start_module product-configurator
configurator=$pid
run_step previous
snapshot return > final
head -1 final
grep -qx '1|62000|1|122|1220|550' legacy.before
grep -qx '3|178000|2|122|1220|450' module.before
grep -qx '4|232000|2|122|1220|400' final
for previous in legacy.before module.before; do
    tail -n +2 "$previous" | while IFS= read -r record; do grep -Fxq "$record" final; done
done
echo 'Order snapshots, artwork, print combinations and prices preserved'
