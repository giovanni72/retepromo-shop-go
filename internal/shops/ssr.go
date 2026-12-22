package shops

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.laravel.com/config"
)

type renderTransport struct {
	fallbacks      atomic.Uint64
	totalFallbacks atomic.Uint64
	renders        atomic.Uint64
	elapsed        atomic.Uint64
	degraded       atomic.Bool
	next           http.RoundTripper
	endpoint       string
	timeout        time.Duration
	mu             sync.Mutex
	failures       int
	until          time.Time
	probing        bool
	generation     uint64
}

// Each site uses its own loopback endpoint and circuit without changing process globals.
type Renderer struct {
	server    *http.Server
	transport *renderTransport
}

func (r *Renderer) Close() {
	if r != nil {
		_ = r.server.Close()
	}
}
func (r *Renderer) TakeFallbacks() uint64 {
	if r == nil {
		return 0
	}
	return r.transport.fallbacks.Swap(0)
}

func OpenRenderer(env *config.Env) (*config.Env, *Renderer, error) {
	ms, err := strconv.Atoi(env.String("SHOPS_SSR_TIMEOUT_MS", "1200"))
	if err != nil || ms < 50 || ms > 5000 {
		return nil, nil, errors.New("SHOPS_SSR_TIMEOUT_MS deve essere fra 50 e 5000")
	}
	if !env.Bool("INERTIA_SSR") {
		return env, nil, env.Err()
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	g := &renderTransport{next: http.DefaultTransport, endpoint: strings.TrimRight(env.String("INERTIA_SSR_URL", "http://127.0.0.1:13714"), "/") + "/render", timeout: time.Duration(ms) * time.Millisecond}
	path := "/" + rand.Text()
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+path+"/render", func(w http.ResponseWriter, r *http.Request) {
		req, err := http.NewRequestWithContext(r.Context(), "POST", g.endpoint, http.MaxBytesReader(w, r.Body, 32<<20))
		if err != nil {
			w.WriteHeader(503)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.ContentLength = r.ContentLength
		resp, err := g.RoundTrip(req)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.Copy(w, resp.Body)
	})
	srv := &http.Server{Handler: mux, ReadTimeout: 5 * time.Second, WriteTimeout: 6 * time.Second, IdleTimeout: 30 * time.Second}
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Server SSR locale interrotto")
		}
	}()
	return env.With(map[string]string{"INERTIA_SSR_URL": "http://" + listener.Addr().String() + path}), &Renderer{srv, g}, nil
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
	fallback := func() (*http.Response, error) {
		g.degraded.Store(true)
		g.totalFallbacks.Add(1)
		g.fallbacks.Add(1)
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
	start := time.Now()
	resp, err := g.next.RoundTrip(req.WithContext(ctx))
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			const limit = 32 << 20
			data, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
			var page struct {
				Body string
				Head []string
			}
			if readErr == nil && len(data) <= limit && json.Unmarshal(data, &page) == nil && strings.TrimSpace(page.Body) != "" {
				g.finish(gen, true)
				g.degraded.Store(false)
				g.elapsed.Add(uint64(time.Since(start)))
				g.renders.Add(1)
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
