package shops

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// One lock per domain; remove it only after the last waiter has left.
type domainLock struct {
	sync.Mutex
	users int
}

func (n *Network) lockDomain(host string) func() {
	n.mu.Lock()
	if n.locks == nil {
		n.locks = make(map[string]*domainLock)
	}
	l := n.locks[host]
	if l == nil {
		l = &domainLock{}
		n.locks[host] = l
	}
	l.users++
	n.mu.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		n.mu.Lock()
		l.users--
		if l.users == 0 {
			delete(n.locks, host)
		}
		n.mu.Unlock()
	}
}

func (n *Network) acquire(ctx context.Context) error {
	c, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return errors.New("registro negozi non raggiungibile")
	}
	n.lease = c
	if _, err = c.Exec(ctx, "SET idle_session_timeout=0"); err != nil {
		return err
	}
	var locked bool
	if err = c.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended('retepromo:saaS:web',0))").Scan(&locked); err != nil || !locked {
		return errors.New("registro SaaS già in uso o blocco non disponibile")
	}
	cfg, err := pgxpool.ParseConfig(n.provision.String())
	if err != nil {
		return errors.New("configurazione registro non valida")
	}
	cfg.ConnConfig.RuntimeParams["idle_session_timeout"] = "0"
	cfg.MaxConns = 3
	cfg.MaxConnIdleTime = 30 * time.Second
	n.registry, err = pgxpool.NewWithConfig(ctx, cfg)
	return err
}

func (n *Network) Lost() <-chan struct{} { return n.lost }
func (n *Network) monitor() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case <-ticker.C:
			ctx, stop := context.WithTimeout(n.life, 3*time.Second)
			err := n.lease.Ping(ctx)
			stop()
			if err != nil {
				if n.life.Err() == nil {
					close(n.lost)
					n.cancel()
				}
				return
			}
		}
	}
}

func (n *Network) startStores(stores []Store) {
	var group sync.WaitGroup
	jobs := make(chan Store)
	for range min(cap(n.openings), len(stores)) {
		group.Go(func() {
			for s := range jobs {
				if n.life.Err() == nil {
					if err := n.restart(n.life, s.Domain, s.Reference, false); err != nil && n.life.Err() == nil {
						slog.Error("Negozio non disponibile", "domain", s.Domain)
					}
				}
			}
		})
	}
	for _, s := range stores {
		jobs <- s
	}
	close(jobs)
	group.Wait()
	n.mu.RLock()
	total, active := len(n.stores), len(n.sites)
	n.mu.RUnlock()
	slog.Info("Controllo database negozi completato", "totale", total, "errori", total-active)
}

func (n *Network) Restart(ctx context.Context, domain, reference string) error {
	return n.restart(ctx, domain, reference, true)
}

func (n *Network) restart(ctx context.Context, domain, reference string, manual bool) error {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	s, ok := n.stores[domain]
	running := n.sites[domain] != nil
	n.mu.RUnlock()
	if !ok || s.Reference != reference || s.Removal != "" {
		return ErrDomain
	}
	if running && !manual {
		return nil
	}
	select {
	case n.openings <- struct{}{}:
		defer func() { <-n.openings }()
	case <-ctx.Done():
		return ctx.Err()
	case <-n.life.Done():
		return context.Canceled
	}
	n.mu.Lock()
	delete(n.retries, domain)
	n.mu.Unlock()
	if manual {
		ctx = n.life
	}
	if running {
		n.stopStore(domain)
	}
	site, err := n.reopen(ctx, n.registry, &s)
	n.publish(s, site)
	if err != nil && !errors.Is(err, context.Canceled) && !s.Database.ManualOnly && s.Database.Next == "" && s.Database.Backup == "" {
		n.mu.Lock()
		n.retries[domain] = time.Now().Add(30 * time.Second)
		n.mu.Unlock()
	}
	return err
}

func (n *Network) retryFailed() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case now := <-ticker.C:
			var pending []Store
			n.mu.Lock()
			for key, p := range n.provisions {
				if !p.expires.IsZero() && now.After(p.expires) {
					delete(n.provisions, key)
				}
			}
			for domain, at := range n.retries {
				if at.After(now) {
					continue
				}
				delete(n.retries, domain)
				if s, ok := n.stores[domain]; ok && s.Removal == "" && n.sites[domain] == nil {
					pending = append(pending, s)
				}
			}
			n.mu.Unlock()
			for _, s := range pending {
				_ = n.restart(n.life, s.Domain, s.Reference, false)
			}
		}
	}
}
