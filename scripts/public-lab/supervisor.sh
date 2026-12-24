#!/bin/bash
source scripts/public-lab/orb.sh
vm "$node" 'sudo -Hu retepromo bash -es' <<'CLIENT'
set -euo pipefail
umask 077
cd ~/.local/share/rp-shop
export XDG_RUNTIME_DIR=/run/user/$(id -u)
mkdir -p dist/www
if test ! -s dist/cert;then
 openssl req -new -x509 -nodes -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -days 90 -subj /CN=localhost -addext subjectAltName=DNS:localhost -keyout dist/key -out dist/cert
fi
seq=$(python3 -c 'import json;print(json.load(open("control/activation.json"))["active"]["sequence"])')
cp "distribution-$seq.json" dist/www/distribution.json
cp preview.tar.gz dist/www/
cat >dist/server.py <<'PY'
import http.server,ssl,os
ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
ctx.load_cert_chain("cert","key")
os.chdir("www")
srv=http.server.ThreadingHTTPServer(("127.0.0.1",18449),http.server.SimpleHTTPRequestHandler)
srv.socket=ctx.wrap_socket(srv.socket,server_side=True)
srv.serve_forever()
PY
cat >~/.config/systemd/user/rp-dist.service <<UNIT
[Service]
WorkingDirectory=$PWD/dist
ExecStart=/usr/bin/python3 server.py
Restart=on-failure
[Install]
WantedBy=default.target
UNIT
systemctl --user daemon-reload
systemctl --user enable --now rp-dist
curl --retry 5 --retry-connrefused --cacert dist/cert -fsS https://localhost:18449/distribution.json |cmp - "distribution-$seq.json"
sed -i '/^SSL_CERT_FILE=/d' shops.env
echo "SSL_CERT_FILE=$PWD/dist/cert" >>shops.env
CLIENT
{ echo 'set -euo pipefail; umask 077; cd ~/.local/share/rp-shop; export XDG_RUNTIME_DIR=/run/user/$(id -u); feedurl=https://localhost:18449/distribution.json'
 cat cmd/vps-installer/supervisor.sh
 echo 'systemctl --user restart rp-shop-web'
} |vm "$node" 'sudo -Hu retepromo bash -es'
