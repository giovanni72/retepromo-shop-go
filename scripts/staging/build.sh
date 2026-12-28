#!/usr/bin/env bash
# Build from committed inputs only. The lab has its own trust roots.
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
home="$HOME/.local/share/rp-staging"
arch=${RP_ARCH:-arm64}
case "$arch" in arm64|amd64) ;; *) exit 2 ;; esac
[[ $# == 3 || $# == 4 ]] || { echo "Uso: $0 VERSIONE SEQUENZA COMMIT [full|catalog]" >&2; exit 2; }
version=${1:?versione stabile}
sequence=${2:?sequenza}
ref=${3:?commit Git}
profile=${4:-full}
[[ $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ && $sequence =~ ^[1-9][0-9]*$ ]] || exit 2
[[ $profile == full || $profile == catalog ]] || exit 2
revision=$(git rev-parse --verify --end-of-options "$ref^{commit}")
# The engine has its own update history, separate from the application.
tools=5d543dce94ccc370003c875d2d65562adbb40364
engine=1.0.1
mkdir -p "$home"/{keys,public,"$arch"}
out="$home/$arch/$sequence"
test ! -e "$out" || { echo "Sequenza già preparata" >&2; exit 1; }
mkdir "$home/.building"
work=$(mktemp -d "$home/.build.XXXXXXXX")
trap 'rm -rf "$work"; rmdir "$home/.building"' EXIT
for purpose in release engine modules matrix; do
    key="$home/keys/$purpose.pem"
    pub="$home/public/$purpose.pem"
    if [[ ! -e $key && ! -e $pub ]]; then
        openssl genpkey -algorithm ED25519 -out "$key"
        openssl pkey -in "$key" -pubout -out "$pub"
    fi
    openssl pkey -in "$key" -pubout | cmp - "$pub"
done
awk 'NF!=4 || seen[$1]++ { exit 1 } END { if(NR!=7) exit 1 }' scripts/staging/modules.tsv
cp scripts/staging/modules.tsv "$work/modules.tsv"
git clone -q --no-local --no-checkout . "$work/src"
cd "$work/src"
git checkout -q --detach "$tools"
mkdir "$work/dist" "$work/host" "$work/dist/bin" "$work/dist/modules"
dist="$work/dist"
linux_build() { GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -buildvcs=true -trimpath "$@"; }
go build -trimpath -o "$work/host/" ./cmd/shop-{release,module,supervisor}
export PATH="$work/host:$PATH"
unset PILOT_ONLY PILOT_VERSION
test -z "$(git status --porcelain --untracked-files=all)"
linux_build -o "$dist/bin/" ./cmd/shop-{release,module,supervisor}
shop-supervisor pack --version "$engine" --engine "$dist/bin/shop-release" --key "$home/keys/engine.pem" --output "$dist/engine.rpsup"
shop-supervisor verify --artifact "$dist/engine.rpsup" --key "$home/public/engine.pem" >"$dist/engine.json"

git checkout -q --detach "$revision"
npm ci --no-audit --no-fund
npm run build:ssr
go mod verify
test -z "$(git status --porcelain --untracked-files=all)" || { git status --short; exit 1; }
linux_build -ldflags "-X app/internal/buildidentity.version=$version" -o "$work/" . ./cmd/shop-recovery
bundle="$dist/retepromo-$version-linux-$arch.tar.gz"
shop-release pack --app "$work/app" --recovery "$work/shop-recovery" --version "$version" --output "$bundle" --key "$home/keys/release.pem"
shop-release verify --archive "$bundle" --key "$home/public/release.pem"
shop-release feed --channel stable --sequence "$sequence" --bundle "$bundle" --key "$home/keys/release.pem" --output "$dist/distribution.json"
shop-release verify-feed --channel stable --feed "$dist/distribution.json" --key "$home/public/release.pem" >"$dist/verified.json"

# Modules are independently versioned. Pin their source, even when the base moves.
while read -r id modver enabled source; do
    [[ $profile == full || $id == central-catalog ]] || continue
    [[ $id =~ ^[a-z][a-z-]+$ && $modver =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && $enabled =~ ^(on|off)$ && $source =~ ^[a-f0-9]{40}$ ]] || exit 2
    git checkout -q --detach "$source"
    if [[ $id == product-configurator ]]; then
        npm ci --no-audit --no-fund
        PILOT_VERSION="$modver" npm run build:configurator
    fi
    test -z "$(git status --porcelain --untracked-files=all)"
    linux_build -ldflags "-s -w -X main.version=$modver" -o "$work/module" "./modules/$id"
    artifact="$dist/modules/$id.rpmodule"
    shop-module pack --id "$id" --version "$modver" --executable "$work/module" --key "$home/keys/modules.pem" --output "$artifact"
    shop-module verify --artifact "$artifact" --key "$home/public/modules.pem" >"$dist/modules/$id.json"
    printf '%s\t%s\t%s\t%s\n' "$id" "$modver" "$enabled" "$source" >>"$dist/modules.tsv"
done <"$work/modules.tsv"
test -s "$dist/modules/central-catalog.json"
cd "$dist"
python3 - "$revision" "$version" "$sequence" "$arch" <<'PYTHON'
import json, sys
revision, version, sequence, arch = sys.argv[1:]
with open("verified.json") as f:
    feed = json.load(f)
if (feed["revision"], feed["version"], feed["sequence"], feed["artifacts"][0]["platform"]) != (
    revision, version, int(sequence), "linux/" + arch
):
    raise SystemExit("Il feed non corrisponde alla revisione richiesta")
PYTHON
printf '%s\n' "$tools" >tools.commit
shasum -a 256 bin/* engine.* modules/* modules.tsv tools.commit distribution.json verified.json *.tar.gz >SHA256SUMS
openssl pkeyutl -sign -inkey "$home/keys/matrix.pem" -rawin -in SHA256SUMS -out SHA256SUMS.sig
openssl pkeyutl -verify -pubin -inkey "$home/public/matrix.pem" -rawin -in SHA256SUMS -sigfile SHA256SUMS.sig
shasum -a 256 -c SHA256SUMS
mv "$dist" "$out"
cat "$out/verified.json"
