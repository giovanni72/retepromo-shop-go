#!/usr/bin/env bash
set -euo pipefail
probe() {
    local host=$1 port=$2 expected=$3 result
    result=$(curl --max-time 8 -sS -H "Host: $host:8000" "http://127.0.0.1:$port/health/ready" -o /dev/null -w '%{http_code}')
    printf '%s %s %s\n' "$port" "$host" "$result"
    [[ "$result" == "$expected" ]]
}
probe localhost 8000 200
probe negozio1.localhost 8000 200
case ${1:-single} in
    single) exit 0 ;;
    dual) probe localhost 18080 200; probe negozio1.localhost 18080 200 ;;
    outage) probe localhost 18080 502; probe negozio1.localhost 18080 421 ;;
    *) exit 2 ;;
esac
probe collaudo-vps.localhost 18080 200
probe rp-node2.localhost 18080 421
