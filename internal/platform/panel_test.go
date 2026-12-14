package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"go.laravel.com/config"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const panelDomain = "ops.retepromo.test"

func panelRequest(p panel, host, origin string, verified bool, form url.Values) *httptest.ResponseRecorder {
	method := "GET"
	if form != nil {
		method = "POST"
	}
	req := httptest.NewRequest(method, "https://"+host+"/", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", origin)
	if verified {
		cert := &x509.Certificate{Raw: []byte("operator")}
		req.TLS = &tls.ConnectionState{ServerName: host, PeerCertificates: []*x509.Certificate{cert}, VerifiedChains: [][]*x509.Certificate{{cert}}}
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	return w
}
func TestPanelBoundary(t *testing.T) {
	p := panel{panelDomain, func(context.Context, action) (report, error) {
		t.Fatal("untrusted operator accepted")
		return report{}, nil
	}}
	if panelRequest(p, panelDomain, "", false, nil).Code != 404 || panelRequest(p, "shop.test", "", true, nil).Code != 404 {
		t.Fatal("operator identity")
	}
	if panelRequest(p, panelDomain, "https://shop.test", true, url.Values{"confirm": {"yes"}}).Code != 403 {
		t.Fatal("cross-origin operation")
	}
	if panelRequest(p, panelDomain, "https://"+panelDomain, true, url.Values{}).Code != 403 {
		t.Fatal("no confirmation")
	}
}
func exercisePanel(t *testing.T, r *Registry, dsn, root string) {
	t.Helper()
	op := operator{registry: r, host: panelDomain, provision: dsn, backups: root}
	p := panel{panelDomain, op.handle}
	exerciseSocket(t, r, dsn)
	host := "shop1.retepromo.test"
	post := func(operation string, version int64, status int, change func(url.Values)) string {
		t.Helper()
		var nonce [16]byte
		rand.Read(nonce[:])
		f := url.Values{"domain": {host}, "operation": {operation}, "revision": {fmt.Sprint(version)}, "request": {fmt.Sprintf("%x", nonce)}, "confirm": {"yes"}}
		if change != nil {
			change(f)
		}
		response := panelRequest(p, panelDomain, "https://"+panelDomain, true, f)
		body := response.Body.String()
		if response.Code != status || !strings.Contains(body, "</html>") || strings.Contains(body, "postgres://") || strings.Contains(body, "sealed") {
			t.Fatalf("panel %s %d", operation, response.Code)
		}
		if panelRequest(p, panelDomain, "https://"+panelDomain, true, f).Code != http.StatusServiceUnavailable {
			t.Fatal("duplicate action")
		}
		return body
	}
	if !strings.Contains(post("create", 0, 200, nil), "_retepromo."+host) {
		t.Fatal("no TXT record")
	}
	first, err := r.lookup(t.Context(), host)
	if err != nil {
		t.Fatal(err)
	}
	post("create", 0, 200, nil)
	again, err := r.lookup(t.Context(), host)
	if err != nil || first != again {
		t.Fatal("provisioning repeated")
	}
	plan := func(f url.Values) { f.Set("plan_revision", "0"); f.Set("plan", "Base"); f.Set("until", "2027-01-31") }
	post("plan", 1, 409, func(f url.Values) { plan(f); f.Set("configurator", "yes") })
	if !strings.Contains(post("plan", 1, 200, plan), "2027-01-31") {
		t.Fatal("subscription")
	}
	post("plan", 1, 409, plan)
	post("activate", 1, 200, nil)
	if !strings.Contains(post("inspect", 2, 200, nil), "connessioni") {
		t.Fatal("resources")
	}
	if !strings.Contains(post("invite", 2, 200, nil), "Codice monouso") {
		t.Fatal("owner invitation")
	}
	if strings.Contains(panelRequest(p, panelDomain, "", true, nil).Body.String(), "Codice monouso") {
		t.Fatal("invitation exposed")
	}
	post("maintenance", 2, 200, nil)
	op.recovery = os.Getenv("RP_RECOVERY_BIN")
	p.call = op.handle
	if !strings.Contains(post("backup", 3, 200, nil), "Backup registrati 1") {
		t.Fatal("panel backup")
	}
}

func exerciseSocket(t *testing.T, r *Registry, dsn string) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "rpop-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(dir)
	socket := filepath.Join(dir, "panel.sock")
	env := config.NewEnv(map[string]string{"PLATFORM_OPERATOR_SOCKET": socket, "PLATFORM_PANEL_DOMAIN": panelDomain, "PLATFORM_PROVISION_URL": dsn})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- r.serveOperator(ctx, env) }()
	defer func() { cancel(); <-done }()
	for range 100 {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	roots := x509.NewCertPool()
	pair := func(usage x509.ExtKeyUsage) tls.Certificate {
		pub, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		cert := &x509.Certificate{SerialNumber: big.NewInt(int64(usage)), DNSNames: []string{panelDomain}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{usage}}
		der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
		if err != nil {
			t.Fatal(err)
		}
		leaf, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		roots.AddCert(leaf)
		return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
	}
	cert := pair(x509.ExtKeyUsageServerAuth)
	actor := pair(x509.ExtKeyUsageClientAuth)
	server := httptest.NewUnstartedServer(socketPanel(panelDomain, socket))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, ClientCAs: roots, ClientAuth: tls.RequireAndVerifyClientCert, MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()
	for _, verified := range []bool{false, true} {
		cfg := &tls.Config{RootCAs: roots, ServerName: panelDomain, MinVersion: tls.VersionTLS13}
		if verified {
			cfg.Certificates = []tls.Certificate{actor}
		}
		client := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 5 * time.Second}
		req, err := http.NewRequest("GET", server.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = panelDomain
		res, err := client.Do(req)
		if !verified && err != nil {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		client.CloseIdleConnections()
		if !verified || err != nil || res.StatusCode != 200 || !strings.Contains(string(data), "Prepara negozio") {
			t.Fatal("mTLS panel")
		}
	}
}
