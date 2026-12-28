#!/usr/bin/env bash
# The VM name, architecture and root are deliberately fixed.
set -euo pipefail
cd "$(dirname "$0")/../.."
home="$HOME/.local/share/rp-staging"
export COPYFILE_DISABLE=1
case "${1:-}" in
    create|fixture|trust) test "$#" -eq 1 || exit 2 ;;
    access|data|send|install|engine|update|check|modules|preflight|fault) test "$#" -eq 2 || exit 2 ;;
esac
guest() {
    orb -m rp-staging sudo -nHu retepromo bash -euo pipefail -c '
        test "$(hostname)" = rp-staging
        test ! -d /mnt/mac/Users
        test "$(uname -m)" = aarch64
        cd ~/.local/share/rp-shop
        umask 077
        export XDG_RUNTIME_DIR=/run/user/$(id -u)
        exec "$@"
    ' -- "$@"
}
case "${1:-}" in
    create)
        for port in 9000 19025 19026; do
            if nc -z 127.0.0.1 "$port"; then
                echo "Porta $port già occupata" >&2
                exit 1
            fi
        done
        orb create --isolated --memory 8192 --cpus 4 -a arm64 ubuntu:noble rp-staging
        orb -m rp-staging sudo -n bash -euo pipefail -c '
            cd /
            test "$(hostname)" = rp-staging
            test ! -d /mnt/mac/Users
            test ! -e /opt/retepromo
            systemctl mask nginx.service
            node=rp-staging
            source /dev/stdin
        ' <cmd/vps-installer/system.sh
        orb -m rp-staging sudo -n install -m600 /dev/stdin /opt/retepromo/database.sh <cmd/vps-installer/database.sh
        orb -m rp-staging sudo -n bash -es <scripts/staging/provision.sh
        ;;
    fixture)
        guest bash -ec '
            if [[ ! -e centrale.login && ! -s centrale.setup ]]; then
                set -o pipefail
                (set -a; source store.env; set +a; cd control/current; bin/retepromo admin:setup-code) | tail -1 >centrale.setup
            fi'
        guest python3 - <scripts/staging/fixture.py
        ;;
    access)
        [[ $2 == centrale || $2 == pilota ]] || exit 2
        guest cat "$2.login"
        ;;
    data)
        [[ $2 == seed || $2 == restore || $2 =~ ^[0-9]+$ ]] || exit 2
        if [[ $2 == restore ]]; then
            orb -m rp-staging sudo -n bash -ec 'test "$(hostname)" = rp-staging; test "$(cat /opt/retepromo/owner)" = rp-staging; install -m600 /dev/stdin /opt/retepromo/staging-restore.sh' <scripts/staging/restore.sh
        fi
        orb -m rp-staging sudo -n bash -es -- "$2" <scripts/staging/test-data.sh
        ;;
    trust)
        tar --no-xattrs -C "$home/public" -cf - release.pem engine.pem matrix.pem modules.pem |
            guest bash -ec 'test -z "$(ls -A trust)"; tar -C trust -xf -; cp trust/modules.pem module-publishers/'
        ;;
    send)
        [[ $2 =~ ^[1-9][0-9]*$ ]] || exit 2
        path="$home/arm64/$2"
        (cd "$path"; openssl pkeyutl -verify -pubin -inkey "$home/public/matrix.pem" -rawin -in SHA256SUMS -sigfile SHA256SUMS.sig; shasum -c SHA256SUMS)
        tar --no-xattrs -C "$path" -cf - bin modules modules.tsv tools.commit engine.json engine.rpsup distribution.json verified.json SHA256SUMS SHA256SUMS.sig "$(basename "$path"/*.tar.gz)" |
            guest bash -ec '
                test ! -e "candidates/$1"
                incoming=$(mktemp -d candidates/.send.XXXXXXXX)
                tar -C "$incoming" -xf -
                mv -T "$incoming" "candidates/$1"
            ' -- "$2"
        ;;
    install|engine|update|check|modules|preflight|fault)
        [[ $2 =~ ^[1-9][0-9]*$ ]] || exit 2
        expected=$(shasum -a 256 "$home/arm64/$2/SHA256SUMS" | cut -d' ' -f1)
        guest bash -es -- "$1" "$2" "$expected" <scripts/staging/activate.sh
        ;;
    *) echo "Uso: $0 create|trust|fixture | data seed|restore|MIGRAZIONE | access centrale|pilota | send|install|engine|update|modules|check|preflight|fault SEQUENZA" >&2; exit 2 ;;
esac
