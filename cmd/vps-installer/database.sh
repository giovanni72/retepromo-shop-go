base=/opt/retepromo
test "$(cat "$base/owner")" = "$node"
exec 8>"$base/setup.lock"
flock -n 8
umask 077
cd "$base"
if [ ! -e secrets ]; then
    printf 'web=%s\nprov=%s\nappkey=%s\nshopskey=%s\n' "$(openssl rand -hex 32)" "$(openssl rand -hex 32)" "$(openssl rand -base64 32)" "$(openssl rand -base64 32)" >secrets.tmp
    mv secrets.tmp secrets
fi
. ./secrets
runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -p 5432 <<SQL
SELECT 'CREATE ROLE rpweb LOGIN' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname='rpweb') \gexec
SELECT 'CREATE ROLE rpprov LOGIN CREATEDB CREATEROLE' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname='rpprov') \gexec
ALTER ROLE rpweb PASSWORD '$web';
ALTER ROLE rpprov PASSWORD '$prov';
SELECT 'CREATE DATABASE rpnode OWNER rpweb' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname='rpnode') \gexec
\connect rpnode
GRANT CREATE ON SCHEMA public TO rpprov;
SQL
dir=/home/retepromo/.local/share/rp-shop
cat >store.env <<ENV
APP_ENV=$environment
APP_DEBUG=false
APP_NAME="Retepromo Go"
APP_URL=$origin
APP_KEY=base64:$appkey
SERVER_HOST=127.0.0.1
SERVER_PORT=18081
DATABASE_URL=postgres://rpweb:$web@127.0.0.1:5432/rpnode?sslmode=disable
CATALOG_MEDIA_ROOT=$dir/media
SESSION_DRIVER=database
CACHE_STORE=database
QUEUE_CONNECTION=database
MAIL_MAILER=log
MAIL_FROM_ADDRESS=staging@localhost.test
INERTIA_SSR=false
OTEL_SDK_DISABLED=true
SHOP_MODULE_ROOT=$dir/modules
SHOP_MODULE_PUBLISHERS_DIR=$dir/module-publishers
RELEASE_CONTROL_ROOT=$dir/control
ENV
cat >shops.env <<ENV
SHOPS_ENABLED=true
SHOPS_ROOT=$dir/shops
SHOPS_KEY=base64:$shopskey
SHOPS_PROVISION_URL=postgres://rpprov:$prov@127.0.0.1:5432/rpnode?sslmode=disable
SHOPS_ISOLATION=linux
SHOPS_DB_BUDGET=auto
SHOPS_ADMIN_POOL=6
SHOPS_RUNTIME='{"*":{"pool":6,"background_pool":2,"concurrency":24,"ssr":true}}'
SHOPS_NODE_AGENT=true
ENV
cat store.env | runuser -u retepromo -- bash -ec 'umask 077; mkdir -p "$1";cd "$1"; mkdir -p shops media modules module-publishers control/releases bin; cat >store.env' bash "$dir"
runuser -u retepromo -- bash -ec 'cat >"$1/shops.env"' bash "$dir" <shops.env
