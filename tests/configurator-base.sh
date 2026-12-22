#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
w=$(mktemp -d)
trap 'rm -rf "$w"' EXIT
dest=$(mktemp -d "$w/base.XXXXXX")

git ls-files -co --exclude-standard -z | python3 -c 'import sys,os,shutil
for b in sys.stdin.buffer.read().split(b"\0"):
 f=os.fsdecode(b)
 if not f or f.startswith(("modules/product-configurator/","packages/")) or not os.path.isfile(f):continue
 path=os.path.join(sys.argv[1],f)
 os.makedirs(os.path.dirname(path),exist_ok=True)
 shutil.copy2(f,path)' "$dest"
ln -s "$PWD/node_modules" "$dest/node_modules"
original=$PWD
cd "$dest"
test ! -e modules/product-configurator
npm run types:check
npm run build:ssr > "$w/clean.log" 2>&1 || { tail -13 "$w/clean.log"; exit 1; }
go build -trimpath -o "$dest/bin/" . ./cmd/shop-release ./cmd/shop-module ./cmd/shop-recovery
go list -deps . > "$w/deps"
if grep '/modules/product-configurator' "$w/deps";then exit 1;fi
if grep -rEl 'Fornitura personalizzata|Aggiungi lavorazione|Seleziona la stampa per|Impianto da |print-positions|print-unit-|print-technique|product-configurator/ui|PrintDirectory.vue|ProductConfigurator.vue|ConfiguredCartButton.vue|Listino per codice stampa|Salva preferenza file grafici' public/build bootstrap/ssr;then exit 1;fi
if [[ -n "${CONFIGURATOR_PILOT_DIR:-}" ]]; then
    : "${PILOT_TEST_DATABASE_URL:?Use a disposable PostgreSQL database}"
    find bin public/build bootstrap/ssr -type f -exec shasum -a 256 {} + > "$w/host.sha"
    cp bin/shop-module "$CONFIGURATOR_PILOT_DIR/shop-module"
    DATABASE_URL="$PILOT_TEST_DATABASE_URL" DB_WRITE_URL="$PILOT_TEST_DATABASE_URL" DB_READ_HOSTS='' \
        CONFIGURATOR_BROWSER=1 go test ./cmd/shop-release ./internal/shopmodules -run TestConfigurator -count=1 -v
    node tests/configurator-pilot.mjs "$CONFIGURATOR_PILOT_DIR"
    shasum -a 256 -c "$w/host.sha" --quiet
fi
# Rolldown creates random asset handles in virtual sources even on identical builds.
asset_fingerprints() {
    python3 - <<'PYTHON'
import hashlib
from pathlib import Path
import re

for root in ('public/build', 'bootstrap/ssr'):
    for path in sorted(Path(root).rglob('*')):
        if not path.is_file():
            continue
        data = path.read_bytes()
        if path.suffix == '.map':
            data = re.sub(rb'"export default import\.meta\.ROLLDOWN_FILE_URL_[A-Za-z0-9_$-]{22}"',
                          b'"export default import.meta.ROLLDOWN_FILE_URL"', data)
        print(hashlib.sha256(data).hexdigest(), path)
PYTHON
}

if [[ -d "$original/modules/product-configurator" ]]; then
    asset_fingerprints > "$w/base.sha"
    mkdir -p modules
    cp -R "$original/modules/product-configurator" modules/
    npm run build:ssr > "$w/comparison.log" 2>&1 || { tail -13 "$w/comparison.log"; exit 1; }
    asset_fingerprints > "$w/comparison.sha"
    diff -q "$w/base.sha" "$w/comparison.sha"
fi
echo 'Base without configurator OK'
