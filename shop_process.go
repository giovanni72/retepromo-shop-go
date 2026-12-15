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
	"strings"
	"sync/atomic"
	"time"

	"go.laravel.com/config"
)

const peerHeader = "X-Retepromo-Internal-Peer"

type shopProcess struct {
	child      atomic.Pointer[os.Process]
	life       context.Context
	spec       runtimeConfig
	runtimeEnv []string
	admin      http.Handler
	proxy      *httputil.ReverseProxy
	transport  *http.Transport
	online     atomic.Bool
	pools      atomic.Pointer[map[string]sql.DBStats]
	started    chan struct{}
	done       chan struct{}
}

func newShopProcess(life context.Context, env *config.Env, admin http.Handler) *shopProcess {
	p := &shopProcess{life: life, admin: admin, started: make(chan struct{})}
	// Never inherit the central environment, provisioning credentials or SHOPS_KEY.
	p.runtimeEnv = []string{"LANG=C", "PATH=" + os.Getenv("PATH"), "GOMAXPROCS=" + env.String("SHOP_PARALLELISM", "2"), "GOMEMLIMIT=" + env.String("SHOP_MEMORY_MIB", "256") + "MiB"}
	p.spec.Env = make(map[string]string)
	for _, key := range strings.Fields(`APP_ENV APP_NAME APP_URL APP_KEY APP_PREVIOUS_KEYS DATABASE_URL DB_MAX_CONNECTIONS
 SHOP_BACKGROUND_POOL CATALOG_MEDIA_ROOT MANAGED_SHOP SHOP_OWNER_EMAIL SHOP_ALLOWED_MODULES SESSION_DRIVER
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
	if r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/") {
		p.admin.ServeHTTP(w, r)
		return
	}
	if !p.online.Load() {
		unavailable(w)
		return
	}
	p.proxy.ServeHTTP(w, r)
}
func unavailable(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "2")
	http.Error(w, "Negozio temporaneamente non disponibile", http.StatusServiceUnavailable)
}

func (p *shopProcess) prepare(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "rp-web-")
	if err != nil {
		return err
	}
	p.spec.Socket = filepath.Join(dir, "web.sock")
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
	}, ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) { unavailable(w) }}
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
		var stats map[string]sql.DBStats
		if err = decoder.Decode(&stats); err != nil {
			if err != io.EOF {
				_ = cmd.Process.Kill()
			}
			return
		}
		p.pools.Store(&stats)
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
