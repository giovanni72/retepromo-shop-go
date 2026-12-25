package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"app/internal/mediaquota"
	"app/internal/shopmodules"
	"app/internal/tenantbox"
	"app/support/adminsetup"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

const peerHeader = "X-Retepromo-Internal-Peer"

type shopProcess struct {
	child      atomic.Pointer[os.Process]
	limits     tenantbox.Limits
	files      tenantbox.Files
	life       context.Context
	spec       runtimeConfig
	runtimeEnv []string
	control    *laravel.App
	catalog    http.Handler
	access     *initialAccessLimit
	activity   func(int64, string)
	setupDone  func()
	proxy      *httputil.ReverseProxy
	transport  *http.Transport
	online     atomic.Bool
	report     atomic.Pointer[runtimeReport]
	pools      atomic.Pointer[map[string]sql.DBStats]
	started    chan struct{}
	done       chan struct{}
}

func newShopProcess(life context.Context, env *config.Env, admin *laravel.App) *shopProcess {
	p := &shopProcess{life: life, control: admin, started: make(chan struct{})}
	// Never inherit the central environment, provisioning credentials or SHOPS_KEY.
	if env.Bool("SHOP_ISOLATE") {
		p.limits = tenantbox.Limits{CPUs: env.Int("SHOP_PARALLELISM", 2), MemoryMiB: env.Int("SHOP_MEMORY_MIB", 256)}
	}
	p.runtimeEnv = []string{"LANG=C", "PATH=" + os.Getenv("PATH"), "GOMAXPROCS=" + env.String("SHOP_PARALLELISM", "2"), "GOMEMLIMIT=" + env.String("SHOP_MEMORY_MIB", "256") + "MiB"}
	p.spec.Env = make(map[string]string)
	for _, key := range strings.Fields(`APP_ENV APP_NAME APP_URL APP_KEY SHOP_DECRYPT_KEYS DATABASE_URL DB_MAX_CONNECTIONS
 SHOP_BACKGROUND_POOL CATALOG_MEDIA_ROOT MANAGED_SHOP SHOP_OWNER_EMAIL SHOP_PAYMENT_BRIDGE SHOP_AI_SEARCH SHOP_AI_ASSISTANT SHOP_ALLOWED_MODULES SESSION_DRIVER
 CACHE_STORE QUEUE_CONNECTION MAIL_MAILER INERTIA_SSR INERTIA_SSR_URL OTEL_SDK_DISABLED SHOP_TRUST_PROXY
 SESSION_SECURE_COOKIE ERROR_JOURNAL_ENABLED ERROR_JOURNAL_MAX_FILES SHOP_MODULE_ROOT SHOPS_DB_IDLE_SECONDS`) {
		if value, ok := env.Lookup(key); ok {
			p.spec.Env[key] = value
		}
	}
	return p
}

func (p *shopProcess) stats() map[string]sql.DBStats {
	if stats := p.pools.Load(); stats != nil {
		return *stats
	}
	return nil
}

func (p *shopProcess) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !p.online.Load() {
		unavailable(w, r)
		return
	}
	p.proxy.ServeHTTP(w, r)
}
func unavailable(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Retry-After", "2")
	w.Header().Set("Cache-Control", "no-store")
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.Contains(r.Header.Get("Accept"), "application/json") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `{"status":503,"message":"Service Unavailable"}`)
		return
	}
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `<!doctype html><html lang="it"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>503</title><main style="font:1rem system-ui;text-align:center;margin:15vh auto"><h1>503</h1><p>Negozio temporaneamente non disponibile</p><p lang="en">Store temporarily unavailable</p><a href="/">Home</a> · <a href="/admin">Admin</a></main></html>`)
		return
	}
	http.Error(w, "Negozio temporaneamente non disponibile", http.StatusServiceUnavailable)
}

func (p *shopProcess) prepare(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "rp-web-")
	if err != nil {
		return err
	}
	sockets := filepath.Join(dir, "s")
	if err = os.Mkdir(sockets, 0700); err != nil {
		os.RemoveAll(dir)
		return err
	}
	p.spec.Socket = filepath.Join(sockets, "web.sock")
	if p.catalog != nil {
		p.spec.Catalog = filepath.Join(dir, "catalog.sock")
		listener, e := net.Listen("unix", p.spec.Catalog)
		if e != nil {
			os.RemoveAll(dir)
			return e
		}
		server := &http.Server{Handler: p.catalog, ReadTimeout: 5 * time.Second, WriteTimeout: 40 * time.Second}
		context.AfterFunc(p.life, func() { _ = server.Close() })
		go func() { _ = server.Serve(listener) }()
	}
	if p.limits.CPUs > 0 {
		if err = p.mounts(dir); err != nil {
			os.RemoveAll(dir)
			return err
		}
	}
	p.transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", p.spec.Socket)
	}, ResponseHeaderTimeout: 2 * time.Minute, IdleConnTimeout: 30 * time.Second}
	p.proxy = &httputil.ReverseProxy{Transport: p.transport, Rewrite: func(r *httputil.ProxyRequest) {
		r.Out.URL.Scheme = "http"
		r.Out.URL.Host = "shop"
		r.Out.Host = r.In.Host
		for _, key := range []string{"X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-For"} {
			if v := r.In.Header.Values(key); len(v) > 0 {
				r.Out.Header[key] = v
			}
		}
		r.Out.Header.Set(peerHeader, r.In.RemoteAddr)
		p.access.mu.RLock()
		r.Out.Header.Set(ownerHeader, strconv.FormatInt(p.access.owner, 10))
		r.Out.Header.Set(expiryHeader, strconv.FormatInt(p.access.expires.Unix(), 10))
		p.access.mu.RUnlock()
	}, ModifyResponse: func(res *http.Response) error {
		actor, _ := strconv.ParseInt(res.Header.Get("X-Internal-Support-Actor"), 10, 64)
		res.Header.Del("X-Internal-Support-Actor")
		if actor > 0 && p.activity != nil && res.Request.Method == http.MethodPost {
			switch res.Request.URL.Path {
			case "/admin/support":
				p.activity(actor, "Assistenza avviata")
			case "/admin/logout":
				p.activity(actor, "Assistenza terminata")
			}
		}
		completed := res.Header.Get(adminsetup.CompletedHeader) == "1"
		res.Header.Del(adminsetup.CompletedHeader)
		if completed && res.Request.Method == http.MethodPost && res.Request.URL.Path == "/admin/setup" {
			p.setupDone()
		}
		return nil
	}, ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) { unavailable(w, r) }}
	ready := make(chan struct{}, 1)
	p.done = make(chan struct{})
	go func() {
		defer close(p.done)
		defer os.RemoveAll(dir)
		delay := time.Second
		for p.life.Err() == nil {
			since := time.Now()
			p.run(ready)
			p.online.Store(false)
			p.transport.CloseIdleConnections()
			if p.life.Err() != nil {
				return
			}
			select {
			case <-p.started:
			default:
				return
			}
			if time.Since(since) > time.Minute {
				delay = time.Second
			}
			slog.Error("Processo negozio terminato, riavvio programmato", "shop", p.spec.Env["MANAGED_SHOP"], "attesa", delay)
			select {
			case <-p.life.Done():
				return
			case <-time.After(delay):
			}
			delay = min(30*time.Second, 2*delay)
		}
	}()
	select {
	case <-ready:
		return nil
	case <-p.done:
		return errors.New("avvio del processo negozio fallito")
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(20 * time.Second):
		return errors.New("timeout avvio processo negozio")
	}
}

func (p *shopProcess) matches(ctx context.Context, expected []string, running bool) bool {
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for p.online.Load() {
		report := p.report.Load()
		if report == nil || len(report.Modules) != len(expected) {
			return false
		}
		for _, id := range expected {
			if !slices.Contains(report.Modules, id) {
				return false
			}
		}
		if !running || report.Running {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
		}
	}
	return false
}

func (p *shopProcess) start() { close(p.started) }
func (p *shopProcess) wait() {
	if p.done != nil {
		<-p.done
	}
}

func (p *shopProcess) run(ready chan<- struct{}) {
	executable, err := os.Executable()
	if err != nil {
		return
	}
	if err = os.Remove(p.spec.Socket); err != nil && !os.IsNotExist(err) {
		return
	}
	cmd := exec.CommandContext(p.life, executable, "shop-runtime")
	cmd.Env = p.runtimeEnv
	cmd.Stderr = os.Stderr
	if err = p.limits.Wrap(cmd, p.files); err != nil {
		slog.Error("Isolamento negozio non disponibile", "error", err)
		return
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return
	}
	defer stdout.Close()
	cmd.Cancel = stdin.Close
	cmd.WaitDelay = 15 * time.Second
	if cmd.Start() != nil {
		_ = stdin.Close()
		return
	}
	p.child.Store(cmd.Process)
	defer p.child.Store(nil)
	defer cmd.Wait()
	defer stdin.Close()
	timer := time.AfterFunc(20*time.Second, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	encoder := json.NewEncoder(stdin)
	if encoder.Encode(p.spec) != nil {
		return
	}
	decoder := json.NewDecoder(stdout)
	for first := true; ; first = false {
		var report runtimeReport
		if err = decoder.Decode(&report); err != nil {
			if err != io.EOF {
				_ = cmd.Process.Kill()
			}
			return
		}
		p.pools.Store(&report.Pools)
		p.report.Store(&report)
		if first {
			timer.Stop()
			p.online.Store(true)
			select {
			case ready <- struct{}{}:
			default:
			}
			select {
			case <-p.life.Done():
				_ = stdin.Close()
				return
			case <-p.started:
			}
			if encoder.Encode(true) != nil {
				return
			}
		}
	}
}

// Expose individual module sockets and approved files. Never mount the central
// configuration, the full module tree, another shop, or a backup directory.
func (p *shopProcess) mounts(run string) error {
	work, err := os.Getwd()
	if err != nil {
		return err
	}
	media := p.spec.Env["CATALOG_MEDIA_ROOT"]
	journal := filepath.Join(filepath.Dir(media), "error-journal")
	shared := filepath.Join(filepath.Dir(filepath.Dir(media)), "shared-catalog")
	for _, path := range []string{media, journal, shared} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return err
		}
	}
	files := tenantbox.Files{Work: work, Read: []string{filepath.Join(work, "public"), shared, mediaquota.Directory(media)}, Write: []string{filepath.Dir(p.spec.Socket), media, journal, mediaquota.CounterPath(media)}}
	if p.spec.Catalog != "" {
		files.Read = append(files.Read, p.spec.Catalog)
	}
	if p.spec.PayPal != nil {
		files.Read = append(files.Read, filepath.Dir(p.spec.PayPal.Socket))
	}
	if p.spec.Stripe != nil {
		files.Read = append(files.Read, filepath.Dir(p.spec.Stripe.Socket))
	}
	root := p.spec.Env["SHOP_MODULE_ROOT"]
	if root != "" {
		entries, err := shopmodules.Load(root)
		if err != nil {
			return err
		}
		allowed := strings.Split(p.spec.Env["SHOP_ALLOWED_MODULES"], ",")
		var selected []shopmodules.Entry
		for _, entry := range entries {
			if entry.ID == shopmodules.Assistant || !entry.Enabled || !slices.Contains(allowed, entry.ID) || shopmodules.Capability(entry.ID) == shopmodules.PaymentGateway {
				continue
			}
			selected = append(selected, entry)
			files.Read = append(files.Read, shopmodules.Directory(root, entry), filepath.Join(root, entry.ID+".token"), shopmodules.Socket(root, entry.ID))
		}
		private := filepath.Join(run, "modules")
		if err = os.Mkdir(private, 0700); err != nil {
			return err
		}
		if err = shopmodules.Save(private, selected); err != nil {
			return err
		}
		files.Registry = filepath.Join(private, "registry.json")
		files.Modules = root
		for _, entry := range selected {
			files.ModuleDirs = append(files.ModuleDirs, filepath.Join(root, entry.ID))
		}
	}
	p.files = files
	return nil
}
