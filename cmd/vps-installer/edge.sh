cd edge
cat >node.next
openssl x509 -in node.next -noout -checkend 3600
mv node.next node.pem
mkdir -p tmp
cat >nginx.conf <<NGINX
worker_processes 2;
pid $PWD/master.pid;
error_log $PWD/error.log warn;
events { worker_connections 1024; }
http {
 access_log off;
 client_max_body_size 200m;
 client_body_temp_path $PWD/tmp/body;
 proxy_temp_path $PWD/tmp/proxy;
 fastcgi_temp_path $PWD/tmp/fastcgi;
 uwsgi_temp_path $PWD/tmp/uwsgi;
 scgi_temp_path $PWD/tmp/scgi;
 server {
  listen $address:18444 ssl proxy_protocol;
  ssl_certificate $PWD/node.pem;
  ssl_certificate_key $PWD/node.key;
  ssl_protocols TLSv1.2 TLSv1.3;
  allow $hub;
  deny all;
  set \$ok 0;
  if (\$host = \$ssl_server_name) { set \$ok 1; }
  if (\$ssl_server_name = "\${host}.gw.localhost") { set \$ok 1; }
  if (\$ok = 0) { return 421; }
  add_header X-RetePromo-Node $node always;
  location / {
   proxy_http_version 1.1;
   proxy_set_header Connection "";
   proxy_set_header Host \$http_host;
   proxy_set_header X-Forwarded-Host "";
   proxy_set_header X-Forwarded-For "";
   proxy_set_header X-Real-IP "";
   proxy_set_header Forwarded "";
   proxy_set_header X-Forwarded-Proto "";
   proxy_read_timeout 2100s;
   proxy_pass http://127.0.0.1:18081;
  }
 }
}
NGINX
/usr/sbin/nginx -t -q -p "$PWD/" -c nginx.conf
cat >"$HOME/.config/systemd/user/rp-shop-edge.service" <<UNIT
[Unit]
Description=RetePromo TLS
StartLimitIntervalSec=0
[Service]
ExecStart=/usr/sbin/nginx -p $PWD/ -c nginx.conf -g "daemon off;"
Restart=on-failure
RestartSec=5
[Install]
WantedBy=default.target
UNIT
systemctl --user daemon-reload
systemctl --user enable rp-shop-edge
systemctl --user restart rp-shop-edge
