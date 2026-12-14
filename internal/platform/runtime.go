package platform

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/bootstrap"
	"app/internal/sharedcatalog"
)

// Each resident store holds a shared lock until both applications drain.
// Recovery and migration take the exclusive lock, including across replicas.
func (r *Registry) lease(ctx context.Context, s Store, exclusive bool) (*pgx.Conn, error) {
	conn, err := pgx.Connect(ctx, r.dsn)
	if err != nil {
		return nil, errors.New("registro non disponibile")
	}
	q := "SELECT pg_try_advisory_lock_shared(hashtextextended($1, 42))"
	if exclusive {
		q = "SELECT pg_try_advisory_lock(hashtextextended($1, 42))"
	}
	var acquired bool
	err = conn.QueryRow(ctx, q, s.ID).Scan(&acquired)
	if err == nil && acquired {
		current, err := r.ByID(ctx, s.ID)
		if err == nil && current == s {
			return conn, nil
		}
	}
	conn.Close(context.Background())
	return nil, errors.New("negozio occupato o stato cambiato")
}

// These sessions are dedicated to a single lease. Wait for PostgreSQL to
// acknowledge release before the next operation tries to acquire it.
func releaseLease(conn *pgx.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	defer conn.Close(ctx)
	_, _ = conn.Exec(ctx, "SELECT pg_advisory_unlock_all()")
}

type pair struct {
	store       Store
	shop, admin *laravel.App
	lock        *pgx.Conn
	users       int
	last        time.Time
	ready       chan struct{}
	err         error
}

func (p *pair) close() {
	for _, a := range []*laravel.App{p.shop, p.admin} {
		if a != nil {
			a.WaitBackground(context.Background())
			a.Close()
		}
	}
	if p.lock != nil {
		releaseLease(p.lock)
	}
}
func (r *Registry) start(ctx context.Context, p *pair) error {
	s := p.store
	values, err := r.settings(s)
	if err != nil {
		return err
	}
	p.lock, err = r.lease(ctx, s, false)
	if err != nil {
		return err
	}
	admin := bootstrap.AdminForStore(s.ID)
	admin.Env = config.NewEnv(values)
	p.admin, err = laravel.New(admin)
	if err != nil {
		return err
	}
	shop := bootstrap.ShopForStore(s.ID)
	shop.Env = config.NewEnv(values)
	bootstrap.MountAdmin(&shop, p.admin)
	p.shop, err = laravel.New(shop)
	return err
}

type gateway struct {
	registry *Registry
	limit    int
	mu       sync.Mutex
	stores   map[string]*pair
	closing  int
}

func (g *gateway) acquire(ctx context.Context, s Store) *pair {
	g.mu.Lock()
	if p := g.stores[s.ID]; p != nil {
		if s != p.store {
			g.mu.Unlock()
			return nil
		}
		p.users++
		g.mu.Unlock()
		select {
		case <-p.ready:
			return p
		case <-ctx.Done():
			g.release(p)
			return nil
		}
	}
	var victim *pair
	if len(g.stores)+g.closing >= g.limit {
		for _, p := range g.stores {
			if p.users == 0 && (victim == nil || p.last.Before(victim.last)) {
				victim = p
			}
		}
		if victim == nil {
			g.mu.Unlock()
			return nil
		}
		delete(g.stores, victim.store.ID)
	}
	p := &pair{store: s, users: 1, ready: make(chan struct{})}
	g.stores[s.ID] = p
	g.mu.Unlock()
	if victim != nil {
		victim.close()
	}
	p.err = g.registry.start(ctx, p)
	close(p.ready)
	return p
}
func (g *gateway) release(p *pair) {
	g.mu.Lock()
	p.users--
	p.last = time.Now()
	g.mu.Unlock()
}
func (g *gateway) sweep(ctx context.Context, all bool) {
	g.mu.Lock()
	var idle []*pair
	for _, p := range g.stores {
		if p.users == 0 {
			idle = append(idle, p)
		}
	}
	g.mu.Unlock()
	for _, p := range idle {
		if !all && p.err == nil {
			current, err := g.registry.ByID(ctx, p.store.ID)
			g.mu.Lock()
			keep := err == nil && current == p.store && time.Since(p.last) < 5*time.Minute
			g.mu.Unlock()
			if keep {
				continue
			}
		}
		g.mu.Lock()
		if p.users != 0 || g.stores[p.store.ID] != p {
			g.mu.Unlock()
			continue
		}
		delete(g.stores, p.store.ID)
		g.closing++
		g.mu.Unlock()
		p.close()
		g.mu.Lock()
		g.closing--
		g.mu.Unlock()
	}
}
func (g *gateway) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	reject := func(code int) {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, http.StatusText(code), code)
	}
	ctx := req.Context()
	s, err := g.registry.lookup(ctx, req.Host)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		reject(404)
		return
	case err != nil:
		reject(503)
		return
	case s.Expired || s.State == "suspended":
		reject(403)
		return
	case s.State != "active":
		reject(503)
		return
	}
	clean := path.Clean(req.URL.Path)
	for _, prefix := range []string{"/admin/modules", "/admin/updates", "/admin/settings/koala", "/admin/catalog/products/import/koala", "/admin/catalog/import/koala", "/admin/catalog/references/import/koala"} {
		if clean == prefix || strings.HasPrefix(clean, prefix+"/") {
			reject(404)
			return
		}
	}
	p := g.acquire(ctx, s)
	if p == nil {
		reject(503)
		return
	}
	defer g.release(p)
	if p.err != nil {
		reject(503)
		return
	}
	req = req.Clone(sharedcatalog.WithReader(ctx, g.registry.catalog))
	req.Host = s.Domain
	req.URL.Host = ""
	req.URL.Scheme = ""
	for _, name := range []string{"Forwarded", "X-Forwarded-Host", "X-Forwarded-Port", "X-Forwarded-Proto", "X-Forwarded-For"} {
		req.Header.Del(name)
	}
	p.shop.ServeHTTP(w, req)
}
