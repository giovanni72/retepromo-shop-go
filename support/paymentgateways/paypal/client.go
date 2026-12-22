package paypal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	pg "app/support/paymentgateways"
)

var (
	invalid     = errors.New("risposta PayPal non valida")
	unavailable = errors.New("servizio PayPal non disponibile")
	identifier  = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")
)

type Gateway struct {
	merchant, client, secret, webhook, mode, base, host string
	http                                                *http.Client
	mu                                                  sync.Mutex
	token                                               string
	until                                               time.Time
}

func New(mode, merchant, client, secret, webhook string) *Gateway {
	if !identifier.MatchString(merchant) || len(merchant) > 64 || !identifier.MatchString(webhook) || !identifier.MatchString(client) || secret == "" || strings.ContainsAny(secret, " \t\r\n") {
		return nil
	}
	g := &Gateway{merchant: merchant, client: client, secret: secret, webhook: webhook, mode: mode, http: &http.Client{Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	switch mode {
	case "sandbox":
		g.base = "https://api-m.sandbox.paypal.com"
		g.host = "www.sandbox.paypal.com"
	case "live":
		g.base = "https://api-m.paypal.com"
		g.host = "www.paypal.com"
	default:
		return nil
	}
	return g
}
func (g *Gateway) Scope() string                 { return g.merchant + ":" + g.mode }
func (g *Gateway) SupportsExtendedLocales() bool { return true }
func (g *Gateway) SupportsCheckoutLocale() bool  { return true }
func AmountLimits() map[string]pg.AmountRange {
	m := map[string]pg.AmountRange{}
	for _, c := range strings.Fields("AUD CAD CHF CZK DKK EUR GBP NOK NZD PLN SEK USD") {
		m[c] = pg.AmountRange{Minimum: 1, Maximum: 99999999}
	}
	return m
}
func (g *Gateway) SupportsCurrency(c string) bool { return AmountLimits()[c].Valid() }
func (g *Gateway) Allows(c string, n int64) bool  { return AmountLimits()[c].Allows(n) }
func (g *Gateway) AllowsReturnURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "https" || g.mode == "sandbox" && u.Scheme == "http")
}
func (g *Gateway) send(req *http.Request, out any) error {
	res, err := g.http.Do(req)
	if err != nil {
		return unavailable
	}
	defer res.Body.Close()
	if res.StatusCode == 401 {
		return errAuth
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return unavailable
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out) != nil {
		return invalid
	}
	return nil
}

var errAuth = errors.New("autenticazione PayPal fallita")

func (g *Gateway) access(ctx context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if time.Now().Before(g.until) {
		return g.token, nil
	}
	req, err := http.NewRequestWithContext(ctx, "POST", g.base+"/v1/oauth2/token", strings.NewReader("grant_type=client_credentials"))
	if err != nil {
		return "", invalid
	}
	req.SetBasicAuth(g.client, g.secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var out struct {
		Token   string `json:"access_token"`
		Expires int    `json:"expires_in"`
	}
	if err = g.send(req, &out); err != nil {
		return "", err
	}
	if out.Token == "" || out.Expires <= 0 {
		return "", invalid
	}
	g.token = out.Token
	g.until = time.Now().Add(time.Duration(out.Expires-60) * time.Second)
	return out.Token, nil
}

func (g *Gateway) call(ctx context.Context, path, key string, body, out any) error {
	token, err := g.access(ctx)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	method := "GET"
	if body != nil {
		method = "POST"
		if json.NewEncoder(&buf).Encode(body) != nil {
			return invalid
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, g.base+path, &buf)
	if err != nil {
		return invalid
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Prefer", "return=representation")
	if key != "" {
		sum := sha256.Sum256([]byte(g.Scope() + ":" + path + ":" + key))
		req.Header.Set("PayPal-Request-Id", fmt.Sprintf("%x", sum[:16]))
	}
	err = g.send(req, out)
	if errors.Is(err, errAuth) {
		g.mu.Lock()
		if token == g.token {
			g.until = time.Time{}
		}
		g.mu.Unlock()
	}
	return err
}
