#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
output=${1:?Indicare la directory per i risultati}
if [[ ! -f public/build/manifest.json || -e public/hot ]]; then
    echo "Serve la build locale di produzione senza Vite dev server" >&2
    exit 1
fi
node -e 'require.resolve("playwright")'
if [[ -z "${CONFIGURATOR_BENCH_ROOT:-}" ]]; then
    PILOT_VERSION=4.0.0 npm run build:configurator
fi
mkdir -p "$output"
scratch=$(mktemp -d)
container=
cleanup() {
    if [[ -n "$container" ]]; then docker stop -t 2 "$container" >/dev/null || true; fi
    rm -f "$scratch"/{it,en}-{product,cart,checkout}.html "$scratch/samples.json"
    rmdir "$scratch"
}
trap cleanup EXIT
password=$(openssl rand -hex 20)
container=$(docker run --rm -d -p 127.0.0.1::5432 --tmpfs /var/lib/postgresql/data \
    -e POSTGRES_PASSWORD="$password" -e POSTGRES_DB=baseline postgres:17-alpine \
    -c shared_preload_libraries=pg_stat_statements)
port=$(docker port "$container" 5432/tcp | cut -d: -f2)
[[ "$port" =~ ^[0-9]+$ ]]
for ((i=0;i<60;i++)); do
    if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres -d baseline >/dev/null; then break; fi
    sleep 1
done
export DATABASE_URL="postgres://postgres:$password@127.0.0.1:$port/baseline?sslmode=disable"
export DB_READ_HOSTS='' DB_WRITE_URL="$DATABASE_URL"
unset CONFIGURATOR_BASELINE_DIR
go test ./tests/feature -run '^(TestPrintCatalogManagement|TestPrintOffersFollowProductCodeTiersAndExclusions|TestAdminOrderDistinguishesIdenticallyNamedArtworkAfterRevision|TestConfiguratorPrintRuns)$' -count=2
node --test tests/cart-groups.test.mjs
docker exec "$container" psql -U postgres -d baseline_test_1 -v ON_ERROR_STOP=1 -c 'CREATE EXTENSION pg_stat_statements'
CONFIGURATOR_BASELINE_DIR="$scratch" go test ./tests/feature -run '^TestConfiguratorPrintRuns$/one-run' -count=1
node tests/configurator-screenshots.mjs "$scratch" "$output"
cp "$scratch/samples.json" "$output/samples.json"
node_modules/.bin/vp fmt "$output/samples.json" "$output/assets.json"
node --input-type=module - "$output/samples.json" <<'JS'
import { readFileSync } from 'node:fs';
const samples = JSON.parse(readFileSync(process.argv[2]));
for (const step of ['product', 'quote', 'add', 'checkout']) {
    const rows = samples.filter(row => row.Step === step);
    if (rows.length !== 30) throw Error(step);
    const times = rows.map(row => row.Microseconds).sort((a,b) => a-b);
    const range = key => [Math.min(...rows.map(row => row[key])), Math.max(...rows.map(row => row[key]))];
    console.log(step, { medianMs: (times[14]+times[15])/2000, p95Ms: times[28]/1000,
        queries: range('Queries'), bytes: range('Bytes') });
}
JS
