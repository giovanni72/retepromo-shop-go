#!/usr/bin/env bash
# Run only against the private PostgreSQL instance created here.
set -euo pipefail
cd "$(dirname "$0")/.."
unset DB_WRITE_URL DB_READ_URL DB_READ_HOSTS
export POSTGRES_PASSWORD APP_KEY
POSTGRES_PASSWORD=$(openssl rand -hex 24)
APP_KEY="base64:$(openssl rand -base64 32)"
id=$(docker run --rm -d -e POSTGRES_PASSWORD -e POSTGRES_DB=retepromo_test -p 127.0.0.1::5432 postgres:17-alpine)
trap 'docker stop -t 2 "$id" >/dev/null' EXIT
addr=$(docker port "$id" 5432/tcp)
[[ "$addr" =~ ^127\.0\.0\.1:[0-9]+$ ]]
for i in {1..60}; do
    if docker exec "$id" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
    sleep 0.5
done
docker exec "$id" pg_isready -h 127.0.0.1 -U postgres
export DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@$addr/retepromo_test?sslmode=disable"
go test -count=1 -v ./tests/feature -run 'LostCommit|LostReply|DatabaseRetryEffects|ConcurrentRetryReceipt|QueueRetryPublication|CheckoutOrderRechecks|EnglishCheckoutKeeps|AdminOrderDraftsConfirm|KoalaQueuePauseAndRecovery'
PLAN_TEST_POSTGRES="$DATABASE_URL" go test -count=1 -v ./internal/shops -run '^TestPlanRegistry$'
