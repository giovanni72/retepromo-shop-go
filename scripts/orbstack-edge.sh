#!/usr/bin/env bash
# Optional failover exercise for the two-node lab. Never binds the main preview.
set -euo pipefail
cd "$(dirname "$0")"
docker run -d --name rp-edge-test -p 127.0.0.1:18080:8080 \
    --read-only --tmpfs /tmp:rw,noexec,nosuid,size=256m \
    --cap-drop ALL --security-opt no-new-privileges --user nginx \
    -v "$PWD/orbstack-edge.conf:/etc/nginx/nginx.conf:ro" \
    --entrypoint nginx nginx:stable-alpine -g 'daemon off;'
