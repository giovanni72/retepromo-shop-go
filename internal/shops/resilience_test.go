package shops

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/config"
)

func TestProfileInheritanceAndReservation(t *testing.T) {
	settings, err := readRuntime(config.NewEnv(map[string]string{"SHOPS_RUNTIME": `{"*":{"pool":6,"background_pool":2,"concurrency":24,"ssr":true},"a.test":{"pool":8},"b.test":{"ssr":false,"concurrency":0}}`}))
	if err != nil {
		t.Fatal(err)
	}
	n := Network{life: t.Context(), settings: settings, centralCost: 13, limits: poolLimits{budget: 26}, provisions: map[string]*provisionTask{}}
	if a, b := n.options("a.test"), n.options("b.test"); !a.SSR || a.BackgroundPool != 2 || b.SSR || b.Concurrency != 0 || b.Pool != 6 {
		t.Fatal(a, b)
	}
	if err = n.reserve("a.test", 1, "a"); err != nil {
		t.Fatal(err)
	}
	if err = n.reserve("a.test", 1, "duplicate"); err != ErrTaken {
		t.Fatal(err)
	}
	if err = n.reserve("b.test", 1, "b"); err != ErrBudget {
		t.Fatal(err)
	}
}

func TestRendererTimeoutFallbackAndRecovery(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			<-r.Context().Done()
		case 2:
			w.WriteHeader(503)
		case 3:
			io.WriteString(w, `{"body":false}`)
		default:
			io.WriteString(w, `{"head":[],"body":"ok"}`)
		}
	}))
	defer server.Close()
	g := &renderTransport{next: http.DefaultTransport, endpoint: server.URL + "/render", timeout: 100 * time.Millisecond}

	render := func() string {
		ctx := t.Context()
		req, err := http.NewRequestWithContext(ctx, "POST", g.endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := g.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for range 4 {
		if render() != "null" {
			t.Fatal("expected browser rendering")
		}
	}
	if calls.Load() != 3 || g.fallbacks.Load() != 4 {
		t.Fatal(calls.Load(), g.fallbacks.Load())
	}
	g.until = time.Now().Add(-time.Second)
	if render() == "null" || !g.until.IsZero() || g.failures != 0 {
		t.Fatal("SSR not restored")
	}
}

func TestConcurrentManagementByDomain(t *testing.T) {
	n := new(Network)
	unlock := n.lockDomain("a.test")
	defer unlock()
	done := make(chan struct{})
	go func() { defer close(done); defer n.lockDomain("b.test")() }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("unrelated shop blocked")
	}
}

func TestProvisionDoesNotReturnReplacedCredentials(t *testing.T) {
	n := Network{key: "test", stores: map[string]Store{}, provisions: map[string]*provisionTask{}}
	s := Store{ID: "first", Reference: "ref", Domain: "a.test"}
	old, err := n.newAccess(&s)
	if err != nil {
		t.Fatal(err)
	}
	current := s
	if _, err = n.newAccess(&current); err != nil {
		t.Fatal(err)
	}
	n.stores[s.Domain] = current
	n.provisions[provisionKey("ticket")] = &provisionTask{actor: 1, expires: time.Now().Add(time.Minute), result: ProvisionResult{State: "completed", Store: &s, InitialPassword: old.Password}}
	result, err := n.ProvisionStatus(t.Context(), "ticket", 1)
	if err != nil || result.InitialPassword != "" || result.Store != nil {
		t.Fatal("credenziali obsolete disponibili")
	}
}

func TestIndependentRenderers(t *testing.T) {
	original := http.DefaultClient
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "" || r.URL.Path != "/render" {
			t.Error("richiesta SSR inattesa")
		}
		w.WriteHeader(503)
	}))
	defer server.Close()
	env := config.NewEnv(map[string]string{"INERTIA_SSR": "true", "INERTIA_SSR_URL": server.URL})
	a, first, err := OpenRenderer(env)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	b, second, err := OpenRenderer(env)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	for _, shop := range []*config.Env{a, a, a, a, b} {
		resp, err := http.Post(shop.String("INERTIA_SSR_URL")+"/render", "application/json", http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || string(data) != "null" {
			t.Fatal("fallback SSR mancante")
		}
	}
	if original != http.DefaultClient || calls.Load() != 4 || first.TakeFallbacks() != 4 || second.TakeFallbacks() != 1 {
		t.Fatal("stato SSR condiviso")
	}
}

func TestOpeningPanicIsIsolated(t *testing.T) {
	n := Network{open: func(context.Context, *config.Env, bool, *DatabaseReport) (*Instance, error) { panic("private") }}
	var report DatabaseReport
	if site, err := n.openSafely(t.Context(), config.NewEnv(nil), false, &report); site != nil || err == nil || !report.ManualOnly {
		t.Fatal("apertura interrotta senza isolamento")
	}
}

func TestDrainTimeoutPreservesRunningInstance(t *testing.T) {
	closed := false
	site := &Instance{Close: func() { closed = true }}
	n := Network{sites: map[string]*Instance{"slow.test": site}}
	site.requests.begin()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if stopped, err := n.stopStore(ctx, "slow.test"); err != ErrDraining || stopped || closed || n.sites["slow.test"] != site {
		t.Fatal("istanza chiusa con richieste in corso")
	}
	site.requests.begin()
	site.requests.Done()
	site.requests.Done()
	if stopped, err := n.stopStore(t.Context(), "slow.test"); err != nil || !stopped || !closed || n.sites["slow.test"] != nil {
		t.Fatal("arresto non completato")
	}
}
