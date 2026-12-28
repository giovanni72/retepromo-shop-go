#!/usr/bin/env bash
set -euo pipefail
test "$(hostname)" = rp-staging
test "$USER" = retepromo
test "$PWD" = /home/retepromo/.local/share/rp-shop
grep -qx 'APP_URL=http://staging.localhost:9000' store.env
grep -qx 'RELEASE_CHANNEL=stable' store.env
exec 8>stage.lock
flock -n 8
action=$1
seq=$2
[[ $seq =~ ^[1-9][0-9]*$ && $3 =~ ^[a-f0-9]{64}$ ]] || exit 2
dir="$PWD/candidates/$seq"
root=$PWD
cd "$dir"
echo "$3  SHA256SUMS" | sha256sum -c
openssl pkeyutl -verify -pubin -inkey "$root/trust/matrix.pem" -rawin -in SHA256SUMS -sigfile SHA256SUMS.sig
sha256sum --strict -c SHA256SUMS --quiet
cd "$root"
feed=$dir/distribution.json
key=$PWD/trust/release.pem
if [[ $action == install ]]; then
    test ! -e control
    for tool in shop-release shop-supervisor shop-module; do
        install -m700 "$dir/bin/$tool" "bin/$tool"
    done
fi
bin/shop-release verify-feed --channel stable --key "$key" --feed "$feed" | cmp - "$dir/verified.json"
jq -e --argjson n "$seq" '.sequence == $n and (.artifacts|length)==1 and .artifacts[0].platform=="linux/arm64"' "$dir/verified.json" >/dev/null
asset=$(jq -r '.artifacts[0].asset' "$dir/verified.json")
digest=$(jq -r '.sha256' "$dir/verified.json")
version=$(jq -r '.version' "$dir/verified.json")
proposal=$(jq -c '{version,sequence,digest:.sha256}' "$dir/verified.json")
publish(){
    local www=/srv/rp-candidates
    install -m640 "$dir/$asset" "$www/$asset.tmp"
    mv "$www/$asset.tmp" "$www/$asset"
    install -m640 "$feed" "$www/distribution.next"
    mv "$www/distribution.next" "$www/distribution.json"
    curl -fsS https://127.0.0.1:18449/distribution.json | cmp - "$feed"
}
status(){ bin/shop-release deployment-status --root "$PWD/control"; }
supervisor(){ curl --max-time 60 --unix-socket "$PWD/control/control.sock" -fsS "$@"; }
case "$action" in
    engine)
        bin/shop-supervisor verify --artifact "$dir/engine.rpsup" --key "$PWD/trust/engine.pem" | cmp - "$dir/engine.json"
        supervisor http://supervisor/status | jq -e '.accepting' >/dev/null
        systemctl --user stop retepromo-supervisor
        trap 'systemctl --user start retepromo-supervisor' EXIT
        bin/shop-supervisor install --root "$PWD/supervisor" --config "$PWD/supervisor/launcher.json" \
            --key "$PWD/trust/engine.pem" --artifact "$dir/engine.rpsup" --expect "$(jq -r .manifest_sha256 "$dir/engine.json")"
        install -m700 "$dir/bin/shop-release" bin/shop-release.next
        mv bin/shop-release.next bin/shop-release
        systemctl --user start retepromo-supervisor
        trap - EXIT
        for attempt in {1..20}; do
            if supervisor http://supervisor/status 2>/dev/null | jq -e '.accepting' >/dev/null; then break; fi
            sleep 1
        done
        supervisor http://supervisor/status | jq -e '.accepting'
        ;;
    install)
        publish
        bin/shop-supervisor verify --artifact "$dir/engine.rpsup" --key "$PWD/trust/engine.pem" | cmp - "$dir/engine.json"
        opts=(--root "$PWD/control" --supervisor-root "$PWD/supervisor" --env "$PWD/store.env"
              --archive "$dir/$asset" --feed "$feed" --expect "$digest" --key "$key"
              --engine "$dir/engine.rpsup" --engine-expect "$(jq -r .manifest_sha256 "$dir/engine.json")"
              --engine-key "$PWD/trust/engine.pem" --launcher "$PWD/bin/shop-supervisor")
        bin/shop-release first-install "${opts[@]}"
        bin/shop-release first-install "${opts[@]}" --apply
        ;;
esac
wait_job(){
    local endpoint=$1 request=$2 expected=$3 result phase
    for ((attempt=0;attempt<360;attempt++)); do
        result=$(supervisor "http://supervisor/$endpoint")
        jq -e --argjson p "$request" '.job.proposal==$p' <<<"$result" >/dev/null
        phase=$(jq -r '.job.phase' <<<"$result")
        case "$phase" in
            succeeded|failed|recovery) echo "$endpoint $phase"; test "$phase" = "$expected"; return ;;
        esac
        sleep 1
    done
    echo "Tempo esaurito, controllare il supervisore" >&2
    return 1
}
verify_active(){
    local pid expected
    status | jq -e --arg d "$1" '.active.feed_sha256==$d and .active.channel=="stable" and .fenced==false' >/dev/null
    pid=$(systemctl --user show -p MainPID --value retepromo-web)
    test "$(readlink "/proc/$pid/exe")" = "$(realpath control/current/bin/retepromo)"
    expected=$(status | jq -r .active.binary_sha256)
    echo "$expected  /proc/$pid/exe" | sha256sum -c
    for unit in web queue schedule ssr supervisor; do systemctl --user is-active --quiet "retepromo-$unit"; done
    curl -fsS --max-time 10 -H 'Host: staging.localhost:9000' http://127.0.0.1:9000/health/ready | grep -qx ready
    curl -fsS --max-time 10 http://127.0.0.1:13714/health | jq -e '.status=="OK"' >/dev/null
}
bin/shop-supervisor status --root "$PWD/supervisor" --key "$PWD/trust/engine.pem" |
    jq -e --arg h "$(jq -r .manifest_sha256 "$dir/engine.json")" '.active.manifest_sha256==$h' >/dev/null
if [[ $action == engine ]]; then exit 0; fi
if [[ $action == update || $action == fault || $action == preflight ]]; then
    before=$(status)
    jq -e --argjson n "$seq" --arg v "$version" '
      .active.sequence < $n and .fenced==false and
      ((.active.version|split(".")|map(tonumber)) < ($v|split(".")|map(tonumber)))
    ' <<<"$before" >/dev/null || { echo "Candidata non successiva o attivazione sospesa" >&2; exit 1; }
    old=$(jq -r .active.feed_sha256 <<<"$before")
    verify_active "$old"
    publish
    previous=$(systemctl --user show -p InvocationID --value retepromo-web)
    if [[ $action == preflight ]]; then
        test "$(stat -c %a control/backups)" = 700
        trap 'chmod 700 control/backups' EXIT
        chmod 500 control/backups
    elif [[ $action == fault ]]; then
        # A file unreadable by the application fails the actual backup after stop.
        test ! -e vault/settings
        ! grep -q '^SHOPS_RESTIC_REPOSITORY=.' store.env || exit 1
        marker=$(mktemp "$PWD/media/staging-fault.XXXXXXXX")
        trap 'unlink "$marker"' EXIT
        chmod 000 "$marker"
    fi
    supervisor -H 'Content-Type: application/json' --data "$proposal" http://supervisor/requests
    if [[ $action != update ]]; then
        wait_job status "$proposal" failed
        current=$(systemctl --user show -p InvocationID --value retepromo-web)
        if [[ $action == fault ]]; then
            test "$previous" != "$current"
        else
            test "$previous" = "$current"
        fi
        verify_active "$old"
        echo "Rientro verificato su $old"
        exit 0
    fi
    wait_job status "$proposal" succeeded
fi
verify_active "$digest"
echo "Attiva $version, sequenza $seq"
# Each approved package and enablement restarts the stack. Preserve systemd's
# default burst protection (five starts in ten seconds), including a retry.
submit_module(){
    sleep 3
    supervisor -H 'Content-Type: application/json' --data "$1" "http://supervisor/$2"
    wait_job module-operations "$3" succeeded
}
if [[ $action == modules || $action == check ]]; then
    bin/shop-release verify --directory "$(realpath control/current)" --key "$key" |
        jq -e --slurpfile approved "$dir/verified.json" '
          .manifest_sha256==$approved[0].artifacts[0].manifest_sha256 and
          .binary_sha256==$approved[0].artifacts[0].binary_sha256 and
          .build.revision==$approved[0].revision and .build.source_dirty==false' >/dev/null
    while read -r id modver enabled source; do
        [[ $id =~ ^[a-z][a-z-]+$ && $enabled =~ ^(on|off)$ ]] || exit 2
        info="$dir/modules/$id.json"
        archive="$dir/modules/$id.rpmodule"
        bin/shop-module verify --artifact "$archive" --key "$PWD/trust/modules.pem" | cmp - "$info"
        jq -e --arg id "$id" --arg v "$modver" '.id==$id and .version==$v and .os=="linux" and .arch=="arm64"' "$info" >/dev/null
        hash=$(jq -r .manifest_sha256 "$info")
        entry(){ bin/shop-module status --root "$PWD/modules" | jq -c --arg id "$id" '.[]|select(.id==$id)'; }
        if [[ $action == modules && $(entry | jq -r .manifest_sha256) != "$hash" ]]; then
            owner=$(openssl rand -hex 32)
            preview=$(supervisor -H "X-RetePromo-Preview-Owner: $owner" -H 'Content-Type: application/octet-stream' \
                --data-binary "@$archive" http://supervisor/module-packages/preview)
            request=$(jq -ce --arg id "$id" --arg d "$hash" '.proposal|select(.id==$id and .digest==$d)' <<<"$preview")
            approval=$(jq -c --arg owner "$owner" '{token,owner:$owner}' <<<"$preview")
            submit_module "$approval" module-packages/approval "$request"
        fi
        if [[ $action == modules && $enabled == on && $(entry | jq -r .enabled) == false ]]; then
            request=$(jq -cn --arg id "$id" --arg hash "$hash" '{id:$id,digest:$hash,action:"enable",enabled:false}')
            submit_module "$request" module-operations "$request"
        fi
        entry | jq -e --arg h "$hash" --arg v "$modver" --arg e "$enabled" \
            '.manifest_sha256==$h and .version==$v and .enabled==($e=="on")' >/dev/null
        active=$(systemctl --user show "retepromo-module-$id" -p ActiveState --value)
        [[ $enabled == on && $active == active || $enabled == off && $active == inactive ]] || exit 2
        echo "$id $modver $active"
    done <"$dir/modules.tsv"
    test "$(bin/shop-module status --root "$PWD/modules" | jq length)" = "$(wc -l <"$dir/modules.tsv")"
    verify_active "$digest"
    for module in koala-import suppliers; do
        if bin/shop-module check-enabled --root "$PWD/modules" --id "$module" 2>/dev/null; then
            systemctl --user is-active --quiet "retepromo-${module%-import}-queue"
        fi
    done
    supervisor http://supervisor/status | jq -e '.accepting' >/dev/null
    python3 - <<'PY'
import json, socket, time
for attempt in range(60):
    with socket.socket(socket.AF_UNIX) as agent:
        agent.settimeout(15)
        agent.connect("shops/control.sock")
        agent.sendall(b'{"Action":"status"}\n')
        reply = json.loads(agent.makefile().readline())
    stores = reply.get("Stores") or []
    if reply.get("OK") and all(s["status"] in ("active", "setup") and
                               s["database"]["applied"] > 0 and not s["database"].get("failure") and
                               not s["database"].get("next") for s in stores):
        print("Database negozi verificati:", len(stores))
        break
    time.sleep(1)
else:
    raise SystemExit("Negozi non pronti o migrazioni incomplete")
PY
fi
