#!/bin/bash
set -euo pipefail
umask 077
cd "$HOME/.local/share/rp-shop/edge"
exec 9>renew.lock
flock -n 9
case "${SSH_ORIGINAL_COMMAND:-}" in
csr) exec openssl req -new -key node.key -subj /CN=retepromo-node;;
install) ;;
*) exit 2;;
esac
tmp=$(mktemp .cert.XXXXXXXX)
trap 'rm -f "$tmp"' EXIT
head -c 8192 >"$tmp"
openssl x509 -in "$tmp" -checkend 86400 -noout
cmp <(openssl x509 -in "$tmp" -noout -pubkey) <(openssl pkey -in node.key -pubout)
cp node.pem node.previous
mv "$tmp" node.pem
if ! /usr/sbin/nginx -t -q -p "$PWD/" -c nginx.conf || ! /usr/sbin/nginx -p "$PWD/" -c nginx.conf -s reload;then
    mv node.previous node.pem
    exit 1
fi
