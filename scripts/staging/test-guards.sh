#!/usr/bin/env bash
# Reject damaged input before OrbStack receives anything. Only copies are edited.
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
seq=${1:?Indica una sequenza già compilata}
[[ $seq =~ ^[1-9][0-9]*$ ]] || exit 2
source_dir=$HOME/.local/share/rp-staging
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME=$tmp
lab=$HOME/.local/share/rp-staging
mkdir -p "$lab/public" "$lab/arm64"
cp "$source_dir/public/matrix.pem" "$lab/public/"
cp -R "$source_dir/arm64/$seq" "$lab/arm64/"
cat >"$tmp/orb" <<'STUB'
#!/usr/bin/env bash
touch "$HOME/orb-called"
exit 1
STUB
chmod 700 "$tmp/orb"
export PATH="$tmp:$PATH"
reject(){
    if bash scripts/staging/stage.sh send "$seq" >"$tmp/result" 2>&1 || [[ -e "$tmp/orb-called" ]]; then
        echo "Trasferimento non bloccato" >&2
        exit 1
    fi
    grep -F "$1" "$tmp/result"
}
cd "$lab/arm64/$seq"
openssl pkeyutl -verify -pubin -inkey "$lab/public/matrix.pem" -rawin -in SHA256SUMS -sigfile SHA256SUMS.sig
shasum -c SHA256SUMS >/dev/null
echo 'changed' >> modules.tsv
cd - >/dev/null
reject 'modules.tsv: FAILED'
echo 'changed' >> "$lab/arm64/$seq/SHA256SUMS"
reject 'Signature Verification Failure'
invalid(){
    local code=0
    bash "$@" || code=$?
    test "$code" = 2
    test ! -e "$tmp/orb-called"
}
invalid scripts/staging/build.sh 0.1.0-dev.1 999 HEAD
invalid scripts/staging/build.sh 0.1.0 0 HEAD
invalid scripts/staging/build.sh 0.1.0 1 HEAD full extra
invalid scripts/staging/stage.sh send ../1
invalid scripts/staging/stage.sh access unknown
invalid scripts/staging/stage.sh update 5 --dry-run
invalid scripts/staging/stage.sh fixture extra
invalid scripts/staging/stage.sh data
test ! -e "$lab/keys"
if bash scripts/staging/build.sh 0.1.3 "$seq" HEAD; then exit 1; fi
test ! -e "$lab/.building"
echo 'Prove di rifiuto superate'
