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
// Only periodic dumps can join a copy while a mutation is waiting.
// The next heavy copy must leave the mutation a turn.
type domainLock struct {
	mu             sync.Mutex
	free           sync.Cond
	readers        int
	writing        bool
	waitingWriters int
	users          int
}

func (l *domainLock) acquire(shared, wait bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !shared {
		l.waitingWriters++
		for l.writing || l.readers > 0 {
			l.free.Wait()
		}
		l.waitingWriters--
		l.writing = true
		return true
	}
	if !wait {
		if l.writing || (l.waitingWriters > 0 && l.readers == 0) {
			return false
		}
	} else {
		for l.writing || l.waitingWriters > 0 {
			l.free.Wait()
		}
	}
	l.readers++
	return true
}

func (l *domainLock) release(shared bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if shared {
		l.readers--
		if l.readers > 0 {
			return
		}
	} else {
		l.writing = false
	}
	l.free.Broadcast()
}

func (n *Network) lockDomain(host string) func() {
	return n.domainAccess(host, false)
}

func (n *Network) domainAccess(host string, shared bool) func() {
	release, _ := n.enterDomain(host, shared, true)
	return release
}

// tryReadDomain never waits for a mutation or preempts it after the last reader.
func (n *Network) tryReadDomain(host string) (func(), bool) {
	return n.enterDomain(host, true, false)
}

func (n *Network) enterDomain(host string, shared, wait bool) (func(), bool) {
	n.mu.Lock()
	if n.locks == nil {
		n.locks = make(map[string]*domainLock)
	}
	l := n.locks[host]
	if l == nil {
		l = &domainLock{}
		l.free.L = &l.mu
		n.locks[host] = l
	}
	l.users++
	n.mu.Unlock()
	leave := func() {
		n.mu.Lock()
		l.users--
		if l.users == 0 {
			delete(n.locks, host)
		}
		n.mu.Unlock()
	}
	if !l.acquire(shared, wait) {
		leave()
		return nil, false
	}
	return func() {
		l.release(shared)
		leave()
	}, true
}

const primaryLock = "retepromo:saaS:web"
const guardLock = "retepromo:saaS:guard"

func (n *Network) lockSession(ctx context.Context, key string) (*pgx.Conn, error) {
	c, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return nil, errors.New("registro negozi non raggiungibile")
	}
	var locked bool
	if _, err = c.Exec(ctx, "SET idle_session_timeout=0"); err == nil {
		err = c.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1,0))", key).Scan(&locked)
	}
	if err != nil || !locked {
		_ = c.Close(ctx)
		return nil, errors.New("registro SaaS già in uso o blocco non disponibile")
	}
	return c, nil
}

func (n *Network) acquire(ctx context.Context) error {
	var err error
	n.lease, err = n.lockSession(ctx, primaryLock)
	if err != nil {
		return err
	}
	n.guard, err = n.lockSession(ctx, guardLock)
	if err != nil {
		return err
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

// Every contender needs both locks. Repair a dropped session only while the
// surviving session still guarantees continuous ownership.
func (n *Network) checkLease() bool {
	ping := func(c *pgx.Conn) bool {
		if c == nil {
			return false
		}
		ctx, stop := context.WithTimeout(n.life, 3*time.Second)
		defer stop()
		return c.Ping(ctx) == nil
	}
	primary, guard := ping(n.lease), ping(n.guard)
	if primary == guard {
		return primary
	}
	lost, keeper, key := &n.lease, n.guard, primaryLock
	if primary {
		lost, keeper, key = &n.guard, n.lease, guardLock
	}
	if *lost != nil {
		_ = (*lost).Close(context.Background())
	}
	ctx, stop := context.WithTimeout(n.life, 3*time.Second)
	defer stop()
	var err error
	*lost, err = n.lockSession(ctx, key)
	if err != nil {
		slog.Warn("Registro SaaS con una sola connessione di controllo")
	} else {
		slog.Info("Ridondanza del registro SaaS ripristinata")
	}
	return ping(keeper)
}

func (n *Network) monitor() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case <-ticker.C:
			if !n.checkLease() {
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
	return n.restartLocked(ctx, domain, reference, manual)
}
func (n *Network) restartLocked(ctx context.Context, domain, reference string, manual bool) error {
	n.mu.RLock()
	s, ok := n.stores[domain]
	running := n.sites[domain] != nil
	n.mu.RUnlock()
	if !ok || s.Reference != reference || s.hold != "" || s.Removal != "" {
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
		if _, drainErr := n.stopStore(ctx, domain); drainErr != nil {
			return drainErr
		}
	}
	site, err := n.reopen(ctx, n.registry, &s)
	return n.finishOpening(s, site, err)
}

func (n *Network) finishOpening(s Store, site *Instance, err error) error {
	if err != nil && site != nil {
		site.Close()
		site = nil
	}
	n.publish(s, site)
	if err == nil {
		n.mu.Lock()
		delete(n.retries, s.Domain)
		n.mu.Unlock()
		return nil
	}
	domain := s.Domain
	detail := "Verifica manuale necessaria."
	if n.life.Err() == nil && s.hold == "" && s.Removal == "" && !s.Database.ManualOnly && s.Database.Next == "" && s.Database.Backup == "" {
		n.mu.Lock()
		n.retries[domain] = time.Now().Add(30 * time.Second)
		n.mu.Unlock()
		detail = "Nuovo tentativo tra 30 secondi."
	}
	slog.Error("Riavvio negozio fallito", "domain", domain, "esito", detail)
	n.Record(domain, 0, "Riavvio fallito", detail)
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
