# Private tmpfs for Restic. Leave application and PostgreSQL temporary paths alone.
umask 077
unit=/etc/systemd/system/run-rpbackup.mount
scratch=/run/rpbackup
uid=$(id -u "${service_user:-retepromo}")
gid=$(id -g "${service_user:-retepromo}")
tmp=$(mktemp /etc/systemd/system/.rpbackup.XXXXXXXX)
trap 'rm -f -- "$tmp"' EXIT
cat >"$tmp" <<UNIT
[Unit]
Description=RetePromo Restic tmpfs
[Mount]
What=tmpfs
Where=$scratch
Type=tmpfs
DirectoryMode=0700
Options=size=${size}M,mode=0700,uid=$uid,gid=$gid,$options
[Install]
WantedBy=local-fs.target
UNIT
created=false
if [[ -e "$unit" || -L "$unit" ]]; then
    [[ -f "$unit" && ! -L "$unit" ]] && cmp -s "$tmp" "$unit" || exit 1
else
    if [[ -e "$scratch" || -L "$scratch" ]]; then
        [[ -d "$scratch" && ! -L "$scratch" && $(stat -c '%u:%a' "$scratch") == 0:700 ]]
        ! mountpoint -q "$scratch" || exit 1
        test -z "$(ls -A "$scratch")"
    fi
    chmod 644 "$tmp"
    ln "$tmp" "$unit"
    created=true
fi
systemctl daemon-reload
if ! systemctl start run-rpbackup.mount; then
    if $created; then
        unlink "$unit"
        systemctl daemon-reload
    fi
    exit 1
fi
findmnt -rn -M "$scratch" -t tmpfs -O "$options" >/dev/null
test "$(stat -c '%u:%a' "$scratch")" = "$uid:700"
test "$(df -B1 --output=size "$scratch" | tail -1)" -eq "$((size*1024*1024))"
systemctl enable run-rpbackup.mount

if [[ ${scratch_only:-false} == true ]]; then exit 0; fi

# Only the validated public host keys arrive on stdin. Never replace a custom profile.
runuser -u postgres -- bash -euo pipefail -c '
umask 077
dir=/var/lib/postgresql/rp-box
mkdir -p "$dir"
test ! -L "$dir"
chmod 700 "$dir"
cd "$dir"
tmp=$(mktemp .known_hosts.XXXXXXXX)
trap "rm -f -- $tmp" EXIT
cat >"$tmp"
test -s "$tmp"
if [[ -e known_hosts || -L known_hosts ]]; then
    [[ -f known_hosts && ! -L known_hosts ]] && cmp -s "$tmp" known_hosts || exit 1
else
    ln "$tmp" known_hosts
fi
'
