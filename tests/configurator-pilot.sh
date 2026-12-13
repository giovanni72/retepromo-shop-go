#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
: "${PILOT_TEST_DATABASE_URL:?Indicare un database PostgreSQL di prova usa e getta}"
umask 077
w=$(mktemp -d)
trap 'rm -rf "$w"' EXIT
./tests/configurator-fixtures.sh "$w"
CONFIGURATOR_PILOT_DIR="$w" ./tests/configurator-base.sh
