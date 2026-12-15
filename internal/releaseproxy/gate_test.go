package releaseproxy

import (
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"app/internal/maintenance"
)

func TestGateReopensOnlyAfterTheHTTPSUpstreamAttests(t *testing.T) {
	cfg := Config{settings: Settings{GateDirectory: t.TempDir()}, token: strings.Repeat("a", 64)}
	active := strings.Repeat("b", 64)
	var claim atomic.Pointer[string]
	claim.Store(&active)
	var leakChallenge atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(gatewayHeader, gatewayVersion)
		private := r.Header.Get(tokenHeader) == cfg.token
		open, err := cfg.markerPresent()
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if !open && !private {
			w.Header().Set(maintenanceHeader, "1")
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if private || leakChallenge.Load() {
			w.Header().Set(ProofHeader, Proof(*claim.Load(), r.Header.Get(ChallengeHeader)))
		}
		for _, route := range probeRoutes {
			if r.URL.Path != route.path {
				continue
			}
			if route.path == "/" {
				w.Header().Set(StoreStateHeader, StoreMaintenance)
				w.WriteHeader(http.StatusServiceUnavailable)
			}
			_, _ = w.Write([]byte(route.body))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	cfg.settings.TLSAddress = server.Listener.Addr().String()
	cfg.origin = &url.URL{Scheme: "https", Host: server.Certificate().DNSNames[0]}
	cfg.roots = x509.NewCertPool()
	cfg.roots.AddCert(server.Certificate())

	if err := cfg.VerifyClosed(t.Context()); err != nil {
		t.Fatal(err)
	}
	claim.Store(new(strings.Repeat("c", 64)))
	if err := cfg.Open(t.Context(), active); err == nil {
		t.Fatal("opened the gate for the wrong release")
	}
	if err := cfg.VerifyClosed(t.Context()); err != nil {
		t.Fatal(err)
	}
	claim.Store(&active)
	if err := cfg.Open(t.Context(), active); err != nil {
		t.Fatal(err)
	}
	leakChallenge.Store(true)
	if err := cfg.Open(t.Context(), active); err == nil {
		t.Fatal("left the gate open with an unsanitized public probe header")
	}
	if err := cfg.VerifyClosed(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestAttestationAcceptsOnlyLocalReadsOfProbeRoutes(t *testing.T) {
	challenge := strings.Repeat("a", 32)
	if !AttestsRequest("GET", "/health/ready", "127.0.0.1:8000", challenge) ||
		!AttestsRequest("GET", "/", "[::1]:8000", challenge) {
		t.Fatal("loopback read probes were rejected")
	}
	if AttestsRequest("GET", "/health/ready", "192.0.2.1:8000", challenge) ||
		AttestsRequest("POST", "/", "127.0.0.1:8000", challenge) ||
		AttestsRequest("GET", "/admin/login", "127.0.0.1:8000", challenge) ||
		AttestsRequest("GET", maintenance.StatusPath, "127.0.0.1:8000", challenge) ||
		AttestsRequest("GET", "/", "127.0.0.1:8000", challenge+"/") {
		t.Fatal("a request outside the probe contract received an attestation")
	}
}

func TestNetworkNginxPreservesPublicAuthorityOnlyInNetworkMode(t *testing.T) {
	cfg := Config{origin: &url.URL{Scheme: "https", Host: "central.test:8443"}, upstream: &url.URL{Scheme: "http", Host: "127.0.0.1:8000"}, settings: Settings{GateDirectory: "/gate"}, namespace: "test"}
	for _, network := range []bool{false, true} {
		cfg.Network = network
		fragments, err := cfg.Nginx("/output")
		if err != nil {
			t.Fatal(err)
		}
		authority := "central.test:8443"
		if network {
			authority = "$http_host"
		}
		for _, line := range []string{"proxy_set_header Host " + authority + ";", "proxy_set_header X-Forwarded-Host " + authority + ";", "proxy_set_header X-Forwarded-Proto https;", "proxy_set_header X-Forwarded-For $remote_addr;", "proxy_set_header X-Forwarded-Port 8443;"} {
			if !strings.Contains(fragments.Server, line) {
				t.Fatal(line)
			}
		}
		if !strings.Contains(fragments.HTTP, "https://"+authority+"$request_uri") {
			t.Fatal("origine Inertia errata")
		}
	}
}
