#!/usr/bin/env bash
# Run only through scripts/test-storage-box.sh. Destroy the synthetic source before recovery.
set -euo pipefail
umask 077
: "${RP_LAB_BOX:?}" "${RP_LAB_DIR:?}"
docker build -q -t rp-pitr-lab:local - <<'IMAGE'
FROM postgres:17-alpine
RUN apk add --no-cache pgbackrest
IMAGE
pg=
cleanup() {
  if [[ -n "$pg" ]]; then docker stop -t 1 "$pg" >/dev/null; fi
}
trap cleanup EXIT
home=/var/lib/postgresql/rp-box
data=/var/lib/postgresql/data
dir=$RP_LAB_DIR/pitr
mkdir "$dir"
cp "$RP_LAB_DIR/node2" "$dir/identity"
cp "$RP_LAB_DIR/node2.pub" "$dir/identity.pub"
docker exec "$RP_LAB_BOX" sh -ec 'for f in /etc/ssh/ssh_host_*_key.pub; do printf "[127.0.0.1]:23 "; cat "$f"; done' >"$dir/known_hosts"
python3 scripts/storage-box/configure.py --host 127.0.0.1 --account node2 --directory /repo/pg --pgdata "$data" --socket /tmp --output "$dir/pgbackrest.conf"
cp scripts/storage-box/postgresql.conf "$dir/archive.conf"
new_cluster(){
 pg=$(docker run --rm -d --network "container:$RP_LAB_BOX" --entrypoint sh rp-pitr-lab:local -c 'exec sleep 1800')
 docker cp "$dir" "$pg:$home"
 docker exec "$pg" sh -ec "chmod 700 $home $data; chown -R postgres:postgres $home $data; chmod 600 $home/*"
}
as_pg(){ docker exec -u postgres -w /var/lib/postgresql "$pg" "$@"; }
sql(){ as_pg /usr/local/bin/psql -h /tmp -X -At -v ON_ERROR_STOP=1 -d postgres -c "$1"; }
backrest(){ as_pg pgbackrest --config="$home/pgbackrest.conf" --stanza=rp "$@"; }
start(){
 as_pg /usr/local/bin/pg_ctl -D "$data" -l "$home/server.log" -w start || { as_pg tail -30 "$home/server.log";exit 1; }
}
new_cluster
as_pg /usr/local/bin/initdb -D "$data" -E UTF8 --locale=C --auth-local=trust --auth-host=reject >/dev/null
as_pg sh -ec "cat >>$data/postgresql.conf <<END
listen_addresses=''
unix_socket_directories='/tmp'
include='$home/archive.conf'
END"
start
backrest stanza-create
backrest check
backrest --type=full backup
sql "CREATE TABLE orders_lab(id int primary key); INSERT INTO orders_lab VALUES(1);"
sql "SELECT pg_create_restore_point('rp_before_delete')"
sql "DELETE FROM orders_lab; INSERT INTO orders_lab VALUES(2)"
test "$(sql 'SELECT id FROM orders_lab')" = 2
docker exec "$RP_LAB_BOX" mv /auth/node2 /auth/disabled
sql "SELECT pg_switch_wal()"
for i in {1..30}; do
 if [[ $(sql 'SELECT failed_count FROM pg_stat_archiver') -gt 0 ]];then break;fi
 sleep 1
done
test "$(sql 'SELECT last_failed_time > last_archived_time FROM pg_stat_archiver')" = t
test "$(sql 'SELECT id FROM orders_lab')" = 2
docker exec "$RP_LAB_BOX" mv /auth/disabled /auth/node2
sql "SELECT pg_switch_wal()"
backrest check
test "$(sql 'SELECT last_archived_time > last_failed_time FROM pg_stat_archiver')" = t
echo 'Interruzione SFTP rilevata e archiviazione WAL ripresa'
backrest info
docker stop -t 1 "$pg" >/dev/null
pg=
echo 'Sorgente eliminata. Ripristino su cluster nuovo.'
new_cluster
backrest --type=name --target=rp_before_delete --target-action=promote --archive-mode=off restore
start
for i in {1..60};do
 if [[ $(sql 'SELECT pg_is_in_recovery()') == f ]];then break;fi
 sleep 1
done
test "$(sql 'SELECT pg_is_in_recovery()')" = f
test "$(sql 'SELECT id FROM orders_lab')" = 1
echo 'PITR riuscito: ordine 1 presente, ordine 2 assente'
