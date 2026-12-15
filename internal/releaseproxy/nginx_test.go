package releaseproxy

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNetworkTLSProxy(t *testing.T) {
	if testing.Short() {
		t.Skip("nginx in Docker")
	}
	dir := t.TempDir()
	cfg := Config{Network: true, origin: &url.URL{Scheme: "https", Host: "central.test:8443"}, upstream: &url.URL{Scheme: "http", Host: "127.0.0.1:8000"}, settings: Settings{GateDirectory: "/fixture"}, namespace: "test", token: strings.Repeat("a", 64)}
	fragments, err := cfg.Nginx("/output")
	if err != nil {
		t.Fatal(err)
	}
	conf := `events {}
 http {
 ` + fragments.HTTP + `
 server {
 listen 127.0.0.1:8000;
 return 200 "$http_host|$http_x_forwarded_host|$http_x_forwarded_proto|$http_x_forwarded_for";
 }
 server {
 listen 127.0.0.1:8443 ssl;
 ssl_certificate /fixture/cert.pem;
 ssl_certificate_key /fixture/key.pem;
 ` + fragments.Server + `
 }
 }`
	if err = os.WriteFile(filepath.Join(dir, "nginx.conf"), []byte(conf), 0644); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, readyName), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=central.test", "-keyout", filepath.Join(dir, "key.pem"), "-out", filepath.Join(dir, "cert.pem")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	cmd := exec.CommandContext(t.Context(), "docker", "run", "--rm", "--network", "none", "-v", dir+":/fixture:ro", "nginx:stable-alpine", "sh", "-ec", `
 nginx -c /fixture/nginx.conf
 for host in central.test:8443 first.test:8443 second.test:8443; do
 response=$(wget -qO- --no-check-certificate --header "Host: $host" --header 'X-Forwarded-For: 192.0.2.1' --header 'X-Forwarded-Host: wrong.test' https://127.0.0.1:8443/)
 echo "$response"
 test "$response" = "$host|$host|https|127.0.0.1"
 done`)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
}
