#!/bin/sh
# Run as postgres. All credentials stay in the private pgBackRest profile.
set -eu
umask 077
home=/var/lib/postgresql/rp-box
conf=$home/pgbackrest.conf
test "$(id -un)" = postgres
test -r "$conf"
pg(){ pgbackrest --config="$conf" --stanza=rp "$@"; }
data=$(sed -n 's/^pg1-path=//p' "$conf")
case "$data" in /*) ;; *) exit 2;; esac
case "${1:-}" in
  prepare)
    test "$#" -eq 2
    test -f "$data/PG_VERSION" && test ! -e "$data/postmaster.pid" || exit 1
    test -f "$2" && test ! -L "$2" && test -w "$2" || exit 1
    for f in identity identity.pub known_hosts archive.conf; do test -s "$home/$f" || exit 1; done
    include="include='$home/archive.conf'"
    if grep -Fqx "$include" "$2"; then exit 0; fi
    test -r "$2" && test -r "$data/postgresql.auto.conf" || exit 1
    if grep -Eq '^[[:space:]]*(archive_mode|archive_command|archive_library)[[:space:]]*=' "$2" "$data/postgresql.auto.conf"; then
      echo "Configurazione di archiviazione già presente" >&2
      exit 1
    fi
    printf '\n%s\n' "$include" >>"$2"
    ;;
  bootstrap)
    pg stanza-create
    pg check
    pg --type=full backup
    pg info
    ;;
  backup)
    pg check
    pg --type=full backup
    ;;
  recover)
    test "$#" -eq 3
    test "$data" != / && test -d "$data" && test ! -L "$data" && contents=$(ls -A "$data") && test -z "$contents" || { echo "Serve un cluster isolato con directory vuota" >&2; exit 1; }
    case "$2" in
      name) printf '%s\n' "$3" | grep -Eq '^[A-Za-z0-9_-]{1,63}$' ;;
      time) printf '%s\n' "$3" | grep -Eq '^[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]+)?[+-][0-9]{2}(:[0-9]{2})?$' ;;
      *) exit 2;;
    esac
    pg --type="$2" --target="$3" --target-action=promote --archive-mode=off restore
    ;;
  *) echo 'pitr.sh prepare CONFIG | bootstrap | backup | recover name POINT | recover time "YYYY-MM-DD HH:MM:SS+00"' >&2; exit 2;;
esac
