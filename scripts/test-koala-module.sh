#!/usr/bin/env bash
set -euo pipefail
umask 077
lab=$(mktemp -d /tmp/rpk.XXXXXXXX)
container=
worker=
ftp=
cleanup() {
    for pid in "$worker" "$ftp"; do
        if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" || true; fi
    done
    if [[ -n "$container" ]]; then docker stop -t 2 "$container" >/dev/null; fi
    rm -rf -- "$lab"
}
trap cleanup EXIT
unset DATABASE_URL DB_WRITE_URL DB_READ_URL DB_READ_HOSTS
python3 -m venv "$lab/venv"
"$lab/venv/bin/python" -m pip install -q --disable-pip-version-check pyftpdlib pyopenssl pillow
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=127.0.0.1 \
    -addext subjectAltName=IP:127.0.0.1 -keyout "$lab/key.pem" -out "$lab/cert.pem" 2>"$lab/cert.log"
export KOALA_FTP_TEST_FILE="$lab/ftp.json"
"$lab/venv/bin/python" tests/fixtures/koala-ftps.py "$lab" >"$lab/ftp.log" 2>&1 &
ftp=$!
export MARIADB_ROOT_PASSWORD
MARIADB_ROOT_PASSWORD=$(openssl rand -hex 24)
container=$(docker run --rm -d -e MARIADB_ROOT_PASSWORD -e MARIADB_DATABASE=koala_fixture -p 127.0.0.1::3306 mariadb:11.8.8)
unset MARIADB_ROOT_PASSWORD
for i in {1..90}; do
    if docker exec "$container" healthcheck.sh --connect --innodb_initialized >/dev/null 2>&1; then break; fi
    sleep 0.5
done
reader=$(openssl rand -hex 24)
{
    cat tests/fixtures/koala-catalog.sql
    printf "\nCREATE USER 'koala_reader'@'%%' IDENTIFIED BY '%s';\nGRANT SELECT ON koala_fixture.* TO 'koala_reader'@'%%';\n" "$reader"
} | docker exec -i "$container" sh -c 'MYSQL_PWD="$MARIADB_ROOT_PASSWORD" mariadb -uroot koala_fixture'
port=$(docker port "$container" 3306/tcp | cut -d: -f2)
export KOALA_TEST_FILE="$lab/mysql.json"
printf '{"host":"127.0.0.1","port":%s,"database":"koala_fixture","username":"koala_reader","password":"%s"}\n' "$port" "$reader" >"$KOALA_TEST_FILE"
export KOALA_MODULE_TEST_ROOT="$lab/modules"
go build -o "$lab/tool" ./cmd/shop-module
go build -o "$lab/module" ./modules/koala-import
digest=$("$lab/tool" pack --id koala-import --version 1.0.0 --executable "$lab/module" --output "$lab/koala.rpmodule" | python3 -c 'import json,sys; print(json.load(sys.stdin)["manifest_sha256"])')
"$lab/tool" install --root "$KOALA_MODULE_TEST_ROOT" --artifact "$lab/koala.rpmodule" --expect "$digest" >/dev/null
"$lab/tool" enable --root "$KOALA_MODULE_TEST_ROOT" --id koala-import >/dev/null
CURL_CA_BUNDLE="$lab/cert.pem" "$lab/tool" run --root "$KOALA_MODULE_TEST_ROOT" --id koala-import &
worker=$!
for i in {1..50}; do
    if [[ -S "$KOALA_MODULE_TEST_ROOT/koala-import.sock" && -s "$KOALA_FTP_TEST_FILE" ]]; then break; fi
    sleep 0.1
done
if [[ ! -S "$KOALA_MODULE_TEST_ROOT/koala-import.sock" || ! -s "$KOALA_FTP_TEST_FILE" ]]; then
    echo "Modulo Koala o server FTPS di prova non disponibile" >&2
    exit 1
fi
go test -count=1 -v ./tests/feature -run '^TestKoala'
