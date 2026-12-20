#!/usr/bin/env bash
# Local mailbox only. No relay or forwarding.
set -euo pipefail
umask 077
dir="$HOME/.local/share/rp-orbstack-mail"
mkdir -p "$dir"
cd "$dir"
if [[ ! -e mail.key && ! -e mail.crt ]]; then
    openssl req -x509 -newkey rsa:3072 -nodes -days 365 -subj '/CN=host.orb.internal' \
        -addext 'subjectAltName=DNS:host.orb.internal' -keyout mail.key -out mail.crt 2>/dev/null
fi
openssl x509 -in mail.crt -noout -checkend 86400
docker run -d --name rp-alerts -p 127.0.0.1:18025:8025 -p 127.0.0.1:11025:1025 \
    -v "$dir:/tls:ro" -v rp-alerts-data:/data axllent/mailpit:v1.31.6 \
    --database /data/mail.db --disable-version-check --allowed-hosts localhost,127.0.0.1 --smtp-require-tls \
    --smtp-tls-cert /tls/mail.crt --smtp-tls-key /tls/mail.key
