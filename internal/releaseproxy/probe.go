package releaseproxy

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

const (
	tokenHeader       = "X-RetePromo-Update-Probe"
	ChallengeHeader   = "X-RetePromo-Release-Challenge"
	ProofHeader       = "X-RetePromo-Release-Proof"
	StoreStateHeader  = "X-RetePromo-Store-State"
	StoreMaintenance  = "manual-maintenance"
	gatewayHeader     = "X-RetePromo-Gateway"
	gatewayVersion    = "v1"
	maintenanceHeader = "X-RetePromo-Proxy-Maintenance"
)

var probeRoutes = []struct{ path, body string }{
	{"/health/live", "alive\n"},
	{"/health/ready", "ready\n"},
	{"/", ""},
}

func Proof(binary, challenge string) string {
	sum := sha256.Sum256([]byte("retepromo-release-v1\x00" + binary + "\x00" + challenge))
	return hex.EncodeToString(sum[:])
}

func AttestsRequest(method, path, peer, challenge string) bool {
	addr, _, err := net.SplitHostPort(peer)
	if err != nil || !loopback(addr) || method != http.MethodGet || !validHex(challenge, 32) {
		return false
	}
	for _, route := range probeRoutes {
		if path == route.path {
			return true
		}
	}
	return false
}

func (c *Config) Verify(ctx context.Context, binary string) error {
	if c == nil {
		return nil
	}
	client := c.client()
	defer client.CloseIdleConnections()
	for _, route := range probeRoutes {
		var bytes [16]byte
		if _, err := rand.Read(bytes[:]); err != nil {
			return err
		}
		challenge := hex.EncodeToString(bytes[:])
		response, err := c.get(ctx, client, route.path, challenge, c.token)
		if err != nil {
			return err
		}
		status := response.code == http.StatusOK || (route.path == "/" && response.code == http.StatusServiceUnavailable &&
			response.header.Get(StoreStateHeader) == StoreMaintenance)
		if !status || response.header.Get(maintenanceHeader) != "" ||
			response.header.Get(ProofHeader) != Proof(binary, challenge) || (route.body != "" && response.body != route.body) {
			return fmt.Errorf("HTTPS %s non conferma la release attiva", route.path)
		}
	}
	return nil
}

func (c *Config) VerifyClosed(ctx context.Context) error {
	if c == nil {
		return nil
	}
	ready, err := c.markerPresent()
	if ready || err != nil {
		return errors.New("il gate del reverse proxy non risulta chiuso")
	}
	client := c.client()
	defer client.CloseIdleConnections()
	for _, path := range []string{"/", "/admin/login", "/health/ready"} {
		response, err := c.get(ctx, client, path, "0123456789abcdef0123456789abcdef", "unauthenticated")
		if err != nil {
			return err
		}
		if response.code != http.StatusServiceUnavailable || response.header.Get(maintenanceHeader) != "1" ||
			response.header.Get("Retry-After") == "" || response.header.Get(ProofHeader) != "" {
			return fmt.Errorf("il reverse proxy non blocca le richieste pubbliche verso %s", path)
		}
	}
	return nil
}

func (c *Config) verifyOpen(ctx context.Context) error {
	client := c.client()
	defer client.CloseIdleConnections()
	response, err := c.get(ctx, client, "/health/ready", "0123456789abcdef0123456789abcdef", "unauthenticated")
	if err != nil {
		return err
	}
	if response.code != http.StatusOK || response.body != "ready\n" || response.header.Get(ProofHeader) != "" ||
		response.header.Get(maintenanceHeader) != "" {
		return errors.New("il reverse proxy non ha riaperto il negozio o inoltra intestazioni riservate")
	}
	return nil
}

type proxyResponse struct {
	code   int
	header http.Header
	body   string
}

func (c *Config) get(ctx context.Context, client *http.Client, path, challenge, token string) (proxyResponse, error) {
	address := c.origin.ResolveReference(&url.URL{Path: path})
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return proxyResponse{}, err
	}
	request.Header.Set(ChallengeHeader, challenge)
	request.Header.Set(tokenHeader, token)
	response, err := client.Do(request)
	if err != nil {
		return proxyResponse{}, fmt.Errorf("sonda del reverse proxy non riuscita: %w", err)
	}
	defer response.Body.Close()
	if response.Header.Get(gatewayHeader) != gatewayVersion {
		return proxyResponse{}, errors.New("la risposta HTTPS non proviene dalla configurazione Nginx del negozio")
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 128))
	return proxyResponse{code: response.StatusCode, header: response.Header, body: string(raw)}, err
}

func (c *Config) client() *http.Client {
	dial := &net.Dialer{Timeout: 3 * time.Second}
	transport := &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig:   &tls.Config{RootCAs: c.roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dial.DialContext(ctx, "tcp", c.settings.TLSAddress)
		},
	}
	return &http.Client{Timeout: 5 * time.Second, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
