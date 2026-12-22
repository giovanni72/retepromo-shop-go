package shops

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go.laravel.com/config"
)

func TestShopRuntime(t *testing.T) {
	read := func(s string) (map[string]runtimeOptions, error) {
		return readRuntime(config.NewEnv(map[string]string{"SHOPS_RUNTIME": s}))
	}
	for _, bad := range []string{`{"*":{"parallelism":0}}`, `{"*":{"memory_mib":-1}}`, "{", "{}{}", "[]", `{"invalid":{}}`, `{"*":{"pool":-1}}`, `{"*":{"background_pool":5}}`, `{"*":{"concurrency":10001}}`, `{"*":{"srr":true}}`, `{"*":{"ssr":null}}`} {
		if _, err := read(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	opts, err := read(`{"*":{"ssr":false,"concurrency":12},"one.test":{"pool":8,"ssr":true,"concurrency":24}}`)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse("postgres://manager@localhost/db")
	n := Network{central: u, provision: u, settings: opts, ssrURL: "http://127.0.0.1:13715"}
	a := n.environment(Store{Domain: "one.test", ID: "one"})
	b := n.environment(Store{Domain: "two.test", ID: "two"})
	if a.Int("DB_MAX_CONNECTIONS") != 8 || !a.Bool("INERTIA_SSR") || a.String("INERTIA_SSR_URL") != n.ssrURL || b.Int("DB_MAX_CONNECTIONS") != 4 || b.Bool("INERTIA_SSR", true) || b.String("INERTIA_SSR_URL") != "" || n.options("two.test").Concurrency != 12 {
		t.Fatal("wrong shop settings")
	}
}

func TestShopDefaultSSR(t *testing.T) {
	for _, values := range []map[string]string{
		{},
		{"SHOPS_RUNTIME": `{}`},
		{"SHOPS_RUNTIME": `{"*":{"pool":6},"one.test":{"pool":8},"two.test":{"ssr":false}}`},
	} {
		opts, err := readRuntime(config.NewEnv(values))
		if err != nil {
			t.Fatal(err)
		}
		n := Network{settings: opts}
		if !n.renderEnabled(Store{Domain: "one.test"}) || !n.renderEnabled(Store{Domain: "new.test"}) || n.renderEnabled(Store{Domain: "one.test", SSRMode: "off"}) {
			t.Fatalf("unexpected SSR defaults: %v", opts)
		}
		if _, ok := opts["two.test"]; ok && (n.renderEnabled(Store{Domain: "two.test"}) || !n.renderEnabled(Store{Domain: "two.test", SSRMode: "on"})) {
			t.Fatal("unexpected SSR override")
		}
	}
}

func TestShopPressureIsolation(t *testing.T) {
	u, _ := url.Parse("http://central.test")
	full := newTraffic(1)
	full.slots <- struct{}{}
	full.waiting = 4
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	n := Network{central: u, centralTraffic: full, stores: map[string]Store{"one.test": {}}, sites: map[string]*Instance{"one.test": {traffic: newTraffic(1), Handler: ok}}}
	h := n.Handler(ok)
	for _, tc := range []struct {
		method, path string
		code         int
	}{{"GET", "http://central.test/products", 429}, {"GET", "http://one.test/products", 204}, {"GET", "http://central.test/health/ready", 204}, {"POST", "http://central.test/cart", 204}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.code || (tc.code == 429 && w.Header().Get("Retry-After") != "1") {
			t.Fatal(tc, w.Code)
		}
	}
	full.waiting = 0
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "GET", "http://central.test/", nil))
	if full.waiting != 0 || full.rejected != 1 || full.requests != 1 || full.active != 0 {
		t.Fatal("incorrect accounting")
	}
	<-full.slots
	full.report("central.test", nil, nil)
	if full.requests != 0 || full.rejected != 0 {
		t.Fatal("window not cleared")
	}
}

func TestQueuedReadReleasesSlotOnCompletion(t *testing.T) {
	gate := newTraffic(1)
	gate.slots <- struct{}{}
	done := make(chan int, 1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	go func() {
		w := httptest.NewRecorder()
		gate.serve(w, httptest.NewRequestWithContext(ctx, "GET", "http://one.test/products", nil), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
		done <- w.Code
	}()
	for {
		gate.mu.Lock()
		waiting := gate.waiting
		gate.mu.Unlock()
		if waiting == 1 {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("request did not queue")
		}
		time.Sleep(time.Millisecond)
	}
	<-gate.slots
	if status := <-done; status != 204 || len(gate.slots) != 0 || gate.waiting != 0 || gate.queued <= 0 || gate.requests != 1 || gate.peak != 1 {
		t.Fatal("request did not drain cleanly")
	}
}

func TestDatabaseBudget(t *testing.T) {
	for _, key := range []string{"SHOPS_ADMIN_POOL", "SHOPS_DB_BUDGET", "SHOPS_DB_IDLE_SECONDS"} {
		for _, invalid := range []string{"-1", "bad", "100001"} {
			if _, err := readPoolLimits(config.NewEnv(map[string]string{key: invalid})); err == nil {
				t.Fatalf("accepted %s=%s", key, invalid)
			}
		}
	}
	env := config.NewEnv(map[string]string{
		"SHOPS_ADMIN_POOL": "3", "SHOPS_DB_IDLE_SECONDS": "45", "SHOPS_DB_BUDGET": "81",
		"SHOPS_RUNTIME": `{"*":{"pool":6,"background_pool":2},"one.test":{"pool":8,"background_pool":2}}`,
	})
	limits, err := readPoolLimits(env)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := readRuntime(env)
	if err != nil {
		t.Fatal(err)
	}
	n := Network{settings: settings, limits: limits}
	pool := func(size int) *sql.DB {
		p := stdlib.OpenDB(pgx.ConnConfig{})
		t.Cleanup(func() { p.Close() })
		p.SetMaxOpenConns(size)
		return p
	}
	central := Pools{"admin": pool(10), "web": pool(10)}
	n.ConfigureCentralPools(central)
	var usage poolUsage
	usage.add(central)
	if usage.limit != 13 || limits.idleSeconds != 45 {
		t.Fatal(usage, limits)
	}
	for _, domain := range []string{"one.test", "two.test", "three.test", "four.test", "five.test", "six.test"} {
		o := n.options(domain)
		usage.add(Pools{"management": pool(1), "web": pool(o.Pool), "worker": pool(o.BackgroundPool), "admin": pool(o.BackgroundPool)})
	}
	if usage.limit != limits.budget || usage.open != 0 || usage.busy != 0 {
		t.Fatal(usage)
	}
}

func TestNetworkDefaults(t *testing.T) {
	env := config.NewEnv(nil)
	settings, err := readRuntime(env)
	if err != nil {
		t.Fatal(err)
	}
	limits, err := readPoolLimits(env)
	if err != nil {
		t.Fatal(err)
	}
	central, _ := url.Parse("http://localhost:8000")
	provision, _ := url.Parse("postgres://manager@localhost/db")
	n := Network{central: central, provision: provision, settings: settings, root: t.TempDir()}
	s := Store{Domain: "uno.test", ID: "one"}
	if n.options(s.Domain).Concurrency != 16 || limits.budget != -1 || n.environment(s).String("SHOP_DATABASE_BACKUPS") == "" {
		t.Fatal("protezione predefinita assente")
	}
	n.skipBackup = true
	if n.environment(s).String("SHOP_DATABASE_BACKUPS") != "" {
		t.Fatal("flag ignorato")
	}
	n.secureCookie = true
	n.trustedProxy = true
	if !n.environment(s).Bool("SESSION_SECURE_COOKIE") || !n.environment(s).Bool("SHOP_TRUST_PROXY") {
		t.Fatal("policy HTTPS mancante")
	}
}

func TestPanelReadsSnapshotAndCapacityCountsReservations(t *testing.T) {
	for _, limits := range []poolLimits{{stores: 1}, {memory: 256}, {cpu: 2}} {
		settings, err := readRuntime(config.NewEnv(nil))
		if err != nil {
			t.Fatal(err)
		}
		n := Network{life: t.Context(), settings: settings, limits: limits, provisions: map[string]*provisionTask{}}
		if n.reserve("one.test", 1, "a") != nil || n.reserve("two.test", 1, "b") != ErrCapacity {
			t.Fatal(limits)
		}
	}
	calls := 0
	n := Network{stores: map[string]Store{"one.test": {Domain: "one.test", Reference: "one"}}, sites: map[string]*Instance{"one.test": {Completed: func() bool { return true }, SMTPReady: func(context.Context) bool { calls++; return true }}}}
	if n.Panel()[0].HealthAt != "" || calls != 0 {
		t.Fatal("controllo sincrono")
	}
	n.List(t.Context())
	if !n.Panel()[0].SMTPReady || calls != 1 {
		t.Fatal("campione non riutilizzato")
	}
}

func TestHealthSweepLimitsParallelProbes(t *testing.T) {
	n := Network{stores: map[string]Store{}, sites: map[string]*Instance{}}
	entered := make(chan struct{}, 8)
	resume := make(chan struct{})
	for _, domain := range []string{"a.test", "b.test", "c.test", "d.test", "e.test", "f.test"} {
		n.stores[domain] = Store{Domain: domain, Reference: domain}
		n.sites[domain] = &Instance{Completed: func() bool { return true }, SMTPReady: func(ctx context.Context) bool {
			entered <- struct{}{}
			select {
			case <-resume:
				return true
			case <-ctx.Done():
				return false
			}
		}}
	}
	done := make(chan []Store, 1)
	go func() { done <- n.List(t.Context()) }()
	for range 4 {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("controlli seriali")
		}
	}
	if len(entered) > 0 {
		t.Fatal("superato limite controlli")
	}
	close(resume)
	for _, s := range <-done {
		if !s.SMTPReady {
			t.Fatal(s.Domain)
		}
	}
}

func TestPilotPoolBudget(t *testing.T) {
	settings, err := readRuntime(config.NewEnv(map[string]string{
		"SHOPS_RUNTIME": `{"*":{"pool":4,"background_pool":1,"concurrency":16},"promozioni.test":{"pool":8}}`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	n := Network{settings: settings}
	if n.cost("standard.test") != 7 || n.cost("promozioni.test") != 11 {
		t.Fatal("il dominio di punta deve ereditare i pool di background")
	}
	if total := 12 + 49*n.cost("standard.test") + n.cost("promozioni.test"); total != 366 {
		t.Fatalf("connessioni riservate nel pilota: %d", total)
	}
}

func TestTrafficWarningThresholds(t *testing.T) {
	for _, tc := range []struct {
		rejected  int
		fallbacks uint64
		samples   int
		p95       int64
		want      slog.Level
	}{
		{0, 0, 0, 0, slog.LevelInfo},
		{1, 0, 0, 0, slog.LevelWarn},
		{0, 1, 1, 1000, slog.LevelWarn},
		{0, 0, 99, 500000, slog.LevelInfo},
		{0, 0, 100, 299999, slog.LevelInfo},
		{0, 0, 100, 300000, slog.LevelWarn},
	} {
		if got := trafficLevel(tc.rejected, tc.fallbacks, tc.samples, tc.p95); got != tc.want {
			t.Errorf("%+v: livello %s", tc, got)
		}
	}
}
