package shops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/config"
)

type renderTraffic struct{}
type renderTransport struct {
	next       http.RoundTripper
	endpoint   string
	timeout    time.Duration
	mu         sync.Mutex
	failures   int
	until      time.Time
	probing    bool
	generation uint64
}

// Laravel Go v0.3.0 uses http.DefaultClient for Inertia SSR. Install once
// before starting services, and intercept only marked renderer requests.
func InstallRenderer(env *config.Env) error {
	ms, err := strconv.Atoi(env.String("SHOPS_SSR_TIMEOUT_MS", "1200"))
	if err != nil || ms < 50 || ms > 5000 {
		return errors.New("SHOPS_SSR_TIMEOUT_MS deve essere fra 50 e 5000")
	}
	client := *http.DefaultClient
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	client.Transport = &renderTransport{next: base, endpoint: strings.TrimRight(env.String("INERTIA_SSR_URL", "http://127.0.0.1:13714"), "/") + "/render", timeout: time.Duration(ms) * time.Millisecond}
	http.DefaultClient = &client
	return nil
}

func (g *renderTransport) allow() (uint64, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.until.IsZero() {
		return g.generation, true
	}
	if g.probing || time.Now().Before(g.until) {
		return 0, false
	}
	g.probing = true
	return g.generation, true
}
func (g *renderTransport) finish(gen uint64, ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if gen != g.generation {
		return
	}
	g.probing = false
	if ok {
		if !g.until.IsZero() {
			slog.Info("Renderer SSR ripristinato")
			g.generation++
		}
		g.failures = 0
		g.until = time.Time{}
		return
	}
	g.failures++
	if g.failures >= 3 {
		g.until = time.Now().Add(10 * time.Second)
		g.generation++
		slog.Warn("SSR sospeso per 10 secondi")
	}
}
func (g *renderTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t, _ := req.Context().Value(renderTraffic{}).(*traffic)
	if t == nil || req.Method != "POST" || req.URL.String() != g.endpoint {
		return g.next.RoundTrip(req)
	}
	fallback := func() (*http.Response, error) {
		t.fallbacks.Add(1)
		// Inertia treats JSON null as a client render, including during Vite warmup.
		return &http.Response{Request: req, StatusCode: 200, Status: "200 OK", Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader("null")), ContentLength: 4}, nil
	}
	gen, allowed := g.allow()
	if !allowed {
		if req.Body != nil {
			req.Body.Close()
		}
		return fallback()
	}
	ctx, cancel := context.WithTimeout(req.Context(), g.timeout)
	defer cancel()
	resp, err := g.next.RoundTrip(req.WithContext(ctx))
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			data, readErr := io.ReadAll(resp.Body)
			var page struct {
				Body string
				Head []string
			}
			if readErr == nil && json.Unmarshal(data, &page) == nil && page.Body != "" {
				g.finish(gen, true)
				resp.Body = io.NopCloser(bytes.NewReader(data))
				return resp, nil
			}
		}
	}
	if req.Context().Err() != nil {
		g.mu.Lock()
		if gen == g.generation {
			g.probing = false
		}
		g.mu.Unlock()
		return nil, req.Context().Err()
	}
	g.finish(gen, false)
	return fallback()
}
