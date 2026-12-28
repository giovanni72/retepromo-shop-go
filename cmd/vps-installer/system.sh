# Ubuntu 24.04, run only after the clean-host check.
export DEBIAN_FRONTEND=noninteractive
umask 022
base=/opt/retepromo
if [ ! -e "$base" ]; then
    install -d -m755 "$base"
    printf '%s\n' "$node" >"$base/owner"
fi
test "$(cat "$base/owner")" = "$node"
test "$(stat -c %u "$base")" = 0
exec 8>"$base/setup.lock"
flock -n 8
exec >"$base/install.log" 2>&1
chmod 600 "$base/install.log"
apt-get -o APT::Update::Error-Mode=any update
apt-get install -y --no-install-recommends postgresql-common ca-certificates curl openssl openssh-client util-linux bubblewrap restic age dbus-user-session nginx-core
# Use the PGDG signing key distributed by Ubuntu's postgresql-common.
key=/usr/share/postgresql-common/pgdg/apt.postgresql.org.asc
test -s "$key"
echo "deb [signed-by=$key] https://apt.postgresql.org/pub/repos/apt noble-pgdg main" >/etc/apt/sources.list.d/retepromo-pgdg.list
apt-get -o APT::Update::Error-Mode=any update
apt-get install -y --no-install-recommends postgresql-17 postgresql-client-17
systemctl disable --now nginx.service
systemctl enable --now postgresql@17-main.service
pg_isready -h 127.0.0.1 -p 5432
if ! id retepromo >/dev/null 2>&1; then
    useradd --create-home --shell /bin/bash retepromo
fi
test "$(getent passwd retepromo|cut -d: -f6)" = /home/retepromo
loginctl enable-linger retepromo
systemctl start "user@$(id -u retepromo).service"
runuser -u retepromo -- bwrap --unshare-user --disable-userns --ro-bind / / /usr/bin/true
