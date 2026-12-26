package shops

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/config"
)

type runtimeOptions struct {
	Pool           int  `json:"pool"`
	Parallelism    int  `json:"parallelism"`
	MemoryMiB      int  `json:"memory_mib"`
	BackgroundPool int  `json:"background_pool"`
	SSR            bool `json:"ssr"`
	Concurrency    int  `json:"concurrency"`
}

func readRuntime(env *config.Env) (map[string]runtimeOptions, error) {
	var raw map[string]json.RawMessage
	invalid := errors.New("SHOPS_RUNTIME: configurazione JSON non valida")
	if json.Unmarshal([]byte(env.String("SHOPS_RUNTIME", "{}")), &raw) != nil || raw == nil {
		return nil, invalid
	}
	defaults := runtimeOptions{SSR: true, Concurrency: 16, Parallelism: 2, MemoryMiB: 256}
	settings := map[string]runtimeOptions{"*": defaults}
	for host, data := range raw {
		domain, err := Domain(host)
		if host != "*" && (err != nil || domain != host) {
			return nil, invalid
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(data, &fields) != nil || fields == nil {
			return nil, invalid
		}
		for _, v := range fields {
			if bytes.Equal(v, []byte("null")) {
				return nil, invalid
			}
		}
		opts := defaults
		if wildcard, ok := raw["*"]; ok && host != "*" {
			if json.Unmarshal(wildcard, &opts) != nil {
				return nil, invalid
			}
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if len(data) == 0 || data[0] != '{' || decoder.Decode(&opts) != nil ||
			opts.Pool < 0 || opts.Pool > 1000 || opts.BackgroundPool < 0 || opts.BackgroundPool > 4 ||
			opts.Concurrency < 0 || opts.Concurrency > 10000 || opts.Parallelism < 1 || opts.Parallelism > 1024 ||
			opts.MemoryMiB < 32 || opts.MemoryMiB > 1048576 {
			return nil, invalid
		}
		settings[host] = opts
	}
	return settings, nil
}

// UsesSSR reports whether any inherited shop profile needs a renderer.
func UsesSSR(env *config.Env) (bool, error) {
	settings, err := readRuntime(env)
	if err != nil {
		return false, err
	}
	for _, profile := range settings {
		if profile.SSR {
			return true, nil
		}
	}
	return false, nil
}

func (n *Network) options(domain string) runtimeOptions {
	opts, ok := n.settings[domain]
	if !ok {
		opts = n.settings["*"]
	}
	if opts.Pool == 0 {
		opts.Pool = 4
	}
	if opts.BackgroundPool == 0 {
		opts.BackgroundPool = min(4, opts.Pool)
	}
	return opts
}

func readPoolLimits(env *config.Env) (poolLimits, error) {
	var limits poolLimits
	for _, setting := range []struct {
		name  string
		value *int
		max   int
	}{
		{"SHOPS_MAX_STORES", &limits.stores, 100000},
		{"SHOPS_MEMORY_BUDGET_MIB", &limits.memory, 100000000},
		{"SHOPS_CPU_BUDGET", &limits.cpu, 1000000},
		{"SHOPS_MIN_FREE_MIB", &limits.disk, 100000000},
		{"SHOPS_ADMIN_POOL", &limits.admin, 1000},
		{"SHOPS_DB_IDLE_SECONDS", &limits.idleSeconds, 86400},
		{"SHOPS_DB_BUDGET", &limits.budget, 100000},
	} {
		fallback := "0"
		if setting.name == "SHOPS_DB_BUDGET" {
			fallback = "auto"
		}
		raw := env.String(setting.name, fallback)
		if setting.name == "SHOPS_DB_BUDGET" && raw == "auto" {
			limits.budget = -1
			continue
		}
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 || v > setting.max {
			return limits, errors.New(setting.name + " non valido")
		}
		*setting.value = v
	}
	return limits, nil
}

type poolLimits struct {
	admin, idleSeconds, budget, stores, memory, cpu, disk int
}

func (n *Network) ConfigureCentralPools(pools Pools) {
	if admin := pools["admin"]; admin != nil && n.limits.admin > 0 {
		admin.SetMaxOpenConns(n.limits.admin)
		admin.SetMaxIdleConns(n.limits.admin)
	}
	n.limits.configureIdle(pools)
	var usage poolUsage
	usage.add(pools)
	if usage.limit > 0 {
		n.mu.Lock()
		n.centralCost = usage.limit
		n.mu.Unlock()
	}
}

func (l poolLimits) configureIdle(pools Pools) {
	if l.idleSeconds == 0 {
		return
	}
	for _, pool := range pools {
		if pool != nil {
			pool.SetConnMaxIdleTime(time.Duration(l.idleSeconds) * time.Second)
		}
	}
}

type poolUsage struct{ limit, open, busy int }

func (u *poolUsage) add(pools Pools) {
	for _, pool := range pools {
		if pool == nil {
			continue
		}
		stats := pool.Stats()
		u.limit += stats.MaxOpenConnections
		u.open += stats.OpenConnections
		u.busy += stats.InUse
	}
}

type Pools map[string]*sql.DB

type traffic struct {
	aiReset                                   time.Time
	aiHits                                    map[string]uint8
	window                                    trafficWindow
	renderer                                  *Renderer
	samples                                   [2048]int64
	slots                                     chan struct{}
	mu                                        sync.Mutex
	active, waiting, peak, requests, rejected int
	elapsed, slowest, queued                  time.Duration
}

func newTraffic(limit int) *traffic {
	t := &traffic{}
	if limit > 0 {
		t.slots = make(chan struct{}, limit)
	}
	return t
}

func (t *traffic) serve(w http.ResponseWriter, r *http.Request, h http.Handler) {
	if t == nil || strings.HasPrefix(r.URL.Path, "/health/") {
		h.ServeHTTP(w, r)
		return
	}
	start := time.Now()
	if t.slots != nil && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		select {
		case t.slots <- struct{}{}:
		default:
			if !t.wait(w, r, start) {
				return
			}
		}
		defer func() { <-t.slots }()
	}
	t.mu.Lock()
	t.active++
	t.peak = max(t.peak, t.active)
	t.mu.Unlock()
	defer func() {
		duration := time.Since(start)
		t.mu.Lock()
		t.active--
		t.samples[t.requests%len(t.samples)] = duration.Microseconds()
		t.requests++
		t.elapsed += duration
		t.slowest = max(t.slowest, duration)
		t.mu.Unlock()
	}()
	h.ServeHTTP(w, r)
}

func (t *traffic) wait(w http.ResponseWriter, r *http.Request, start time.Time) bool {
	t.mu.Lock()
	queued := t.waiting < 4*cap(t.slots)
	if queued {
		t.waiting++
	}
	t.mu.Unlock()
	if queued {
		defer func() {
			t.mu.Lock()
			t.waiting--
			t.queued += time.Since(start)
			t.mu.Unlock()
		}()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case t.slots <- struct{}{}:
			return true
		case <-r.Context().Done():
			return false
		case <-timer.C:
		}
	}
	t.mu.Lock()
	t.rejected++
	t.mu.Unlock()
	w.Header().Set("Retry-After", "1")
	http.Error(w, "Negozio occupato", http.StatusTooManyRequests)
	return false
}

func (t *traffic) report(host string, pools Pools, child map[string]sql.DBStats) {
	t.mu.Lock()
	count := t.requests
	samples := slices.Clone(t.samples[:min(count, len(t.samples))])
	mean := t.elapsed / time.Duration(max(1, count))
	peak, active, waiting, denied, slowest, queued := t.peak, t.active, t.waiting, t.rejected, t.slowest, t.queued
	t.requests, t.peak, t.rejected, t.elapsed, t.slowest, t.queued = 0, active, 0, 0, 0, 0
	t.mu.Unlock()
	slices.Sort(samples)
	fallbacks := t.renderer.TakeFallbacks()
	args := []any{"shop", host, "ssr_fallbacks", fallbacks, "requests", count, "mean_us", mean.Microseconds(), "max_us", slowest.Microseconds(), "active", active, "peak", peak, "waiting", waiting, "queue_ms", queued.Milliseconds(), "rejected", denied}
	var p95 int64
	if size := len(samples); size > 0 {
		p95 = samples[(95*size-1)/100]
		args = append(args, "samples", size, "p95_us", p95, "p99_us", samples[(99*size-1)/100])
	}
	addPool := func(name string, s sql.DBStats) {
		args = append(args, slog.Group(name, "open", s.OpenConnections, "busy", s.InUse, "limit", s.MaxOpenConnections, "waits", s.WaitCount, "wait_ms", s.WaitDuration.Milliseconds()))
	}
	for name, pool := range pools {
		if pool != nil {
			addPool(name, pool.Stats())
		}
	}
	for name, s := range child {
		addPool(name, s)
	}
	t.mu.Lock()
	t.window = trafficWindow{time.Now(), count, denied, p95}
	t.mu.Unlock()
	slog.Log(context.Background(), trafficLevel(denied, fallbacks, len(samples), p95), "SaaS traffic", args...)
}

func trafficLevel(rejected int, fallbacks uint64, samples int, p95Micros int64) slog.Level {
	if rejected > 0 || fallbacks > 0 || (samples >= 100 && p95Micros >= (300*time.Millisecond).Microseconds()) {
		return slog.LevelWarn
	}
	return slog.LevelInfo
}

func (n *Network) LogTraffic(ctx context.Context, central Pools) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			var usage poolUsage
			usage.add(central)
			n.centralTraffic.report(n.central.Hostname(), central, nil)
			n.mu.RLock()
			sites := make(map[string]*Instance, len(n.sites))
			for host, site := range n.sites {
				sites[host] = site
			}
			n.mu.RUnlock()
			for host, site := range sites {
				if site != nil && site.traffic != nil {
					usage.add(site.Pools)
					var child map[string]sql.DBStats
					if site.ChildStats != nil {
						child = site.ChildStats()
						for _, s := range child {
							usage.limit += s.MaxOpenConnections
							usage.open += s.OpenConnections
							usage.busy += s.InUse
						}
					}
					site.traffic.report(host, site.Pools, child)
				}
			}
			if n.registry != nil {
				stats := n.registry.Stat()
				slog.InfoContext(ctx, "SaaS registry pool", "limit", stats.MaxConns(), "open", stats.TotalConns(), "busy", stats.AcquiredConns(), "canceled_total", stats.CanceledAcquireCount(), "waits_total", stats.EmptyAcquireCount())
			}
			if n.limits.budget > 0 {
				level := slog.LevelInfo
				if usage.limit >= n.limits.budget {
					level = slog.LevelWarn
				}
				slog.Log(ctx, level, "SaaS database pools", "budget", n.limits.budget, "configured", usage.limit, "open", usage.open, "busy", usage.busy, "headroom", n.limits.budget-usage.limit)
			}
		}
	}
}
