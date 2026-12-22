package shops

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"golang.org/x/sys/unix"
	"log/slog"

	"time"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/config"
)

var ErrCapacity = errors.New("Risorse insufficienti. Controlla numero negozi, memoria, CPU e spazio libero.")

func (n *Network) diskReady() bool {
	if n.limits.disk == 0 {
		return true
	}
	var stat unix.Statfs_t
	return unix.Statfs(n.root, &stat) == nil && uint64(stat.Bavail)*uint64(stat.Bsize)>>20 >= uint64(n.limits.disk)
}

var ErrBudget = errors.New("Budget PostgreSQL insufficiente per questo negozio. Verifica i pool prima di continuare.")

type ProvisionResult struct {
	Invitation      string `json:"invitation,omitempty"`
	State           string `json:"state"`
	Store           *Store `json:"store,omitempty"`
	Code            string `json:"code,omitempty"`
	InitialPassword string `json:"initialPassword,omitempty"`
}

type provisionTask struct {
	domain  string
	actor   int64
	result  ProvisionResult
	expires time.Time
}

func (n *Network) cost(domain string) int {
	opt := n.options(domain)
	return opt.Pool + 2*opt.BackgroundPool + 1 // management and the catalog bridge
}

func (n *Network) reserve(domain string, actor int64, key string) error {
	if !n.diskReady() {
		return ErrCapacity
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.life.Err() != nil {
		return context.Canceled
	}
	if _, exists := n.stores[domain]; exists {
		return ErrTaken
	}
	total, count, memory, cpu := n.centralCost, 0, 0, 0
	add := func(host string) {
		opt := n.options(host)
		count++
		cpu += opt.Parallelism
		memory += opt.MemoryMiB
		total += n.cost(host)
	}
	add(domain)
	for host := range n.stores {
		add(host)
	}
	for id, p := range n.provisions {
		if !p.expires.IsZero() {
			if time.Now().After(p.expires) {
				delete(n.provisions, id)
			}
			continue
		}
		if p.domain == domain {
			return ErrTaken
		}
		if _, exists := n.stores[p.domain]; !exists {
			add(p.domain)
		}
	}
	l := n.limits
	if l.stores > 0 && count > l.stores || l.memory > 0 && memory > l.memory || l.cpu > 0 && cpu > l.cpu {
		return ErrCapacity
	}
	if n.limits.budget > 0 && total > n.limits.budget {
		return ErrBudget
	}
	n.provisions[key] = &provisionTask{domain: domain, actor: actor, result: ProvisionResult{State: "queued"}}
	return nil
}

func provisionKey(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func (n *Network) Create(ctx context.Context, s Store, a *Assistance) (Store, string, error) {
	domain, err := Domain(s.Domain)
	if err != nil || n.reserved(domain) {
		return Store{}, "", ErrDomain
	}
	key := rand.Text()
	if err = n.reserve(domain, 0, key); err != nil {
		return Store{}, "", err
	}
	defer func() { n.mu.Lock(); delete(n.provisions, key); n.mu.Unlock() }()
	return n.Local().provisionShop(ctx, s, a, "", nil)
}

// Only the process owning the live registry can publish a tenant to the router.
// The registry records progress, never the owner's password or setup code.
func (n *Network) Enqueue(ctx context.Context, s Store, a *Assistance, actor int64) (string, error) {
	domain, err := Domain(s.Domain)
	if err != nil || n.reserved(domain) || actor <= 0 {
		return "", ErrDomain
	}
	token := rand.Text()
	key := provisionKey(token)
	if err = n.reserve(domain, actor, key); err != nil {
		return "", err
	}
	_, err = n.registry.Exec(ctx, `INSERT INTO public.managed_provisioning(token_hash,domain,actor,state,agreed_contract) VALUES($1,$2,$3,'queued',$4)`, key, domain, actor, s.Contract)
	n.mu.Lock()
	defer n.mu.Unlock()
	if err != nil || n.life.Err() != nil {
		delete(n.provisions, key)
		if err == nil {
			err = context.Canceled
		}
		return "", err
	}
	n.tasks.Go(func() { n.runProvision(key, s, a, actor) })
	return token, nil
}

func (n *Network) runProvision(key string, s Store, a *Assistance, actor int64) {
	result := ProvisionResult{State: "failed"}
	defer func() {
		if recover() != nil {
			result = ProvisionResult{State: "failed"}
			slog.Error("Errore imprevisto di creazione", "domain", s.Domain)
		}
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := n.registry.Exec(ctx, "UPDATE public.managed_provisioning SET step=CASE WHEN $2='completed' THEN 'active' ELSE step END,state=$2,finished_at=now() WHERE token_hash=$1", key, result.State); err != nil {
			slog.Error("Esito creazione non registrato", "domain", s.Domain)
		}
		n.mu.Lock()
		p := n.provisions[key]
		p.result = result
		p.expires = time.Now().Add(5 * time.Minute)
		n.mu.Unlock()
	}()
	select {
	case n.openings <- struct{}{}:
		defer func() { <-n.openings }()
	case <-n.life.Done():
		return
	}
	ctx, stop := context.WithTimeout(n.life, 10*time.Minute)
	defer stop()
	if _, err := n.registry.Exec(ctx, "UPDATE public.managed_provisioning SET state='running' WHERE token_hash=$1", key); err != nil {
		return
	}
	n.mu.Lock()
	n.provisions[key].result.State = "running"
	n.mu.Unlock()
	created, code, err := n.Local().provisionShop(ctx, s, a, key, nil)
	if err != nil {
		slog.Error("Creazione negozio fallita", "domain", s.Domain)
		return
	}
	result.State = "completed"
	result.Store = &created
	if a != nil {
		result.InitialPassword = code
	} else if s.SendInvite {
		result.Invitation = n.deliverInvitation(created, code, false, actor)
	} else {
		result.Code = code
	}
}

func (n *Network) ProvisionStatus(ctx context.Context, token string, actor int64) (ProvisionResult, error) {
	key := provisionKey(token)
	n.mu.Lock()
	p := n.provisions[key]
	if p != nil && p.actor == actor && (p.expires.IsZero() || time.Now().Before(p.expires)) {
		result := p.result
		if s := result.Store; s != nil && (n.stores[s.Domain].Reference != s.Reference || !bytes.Equal(n.stores[s.Domain].assistedSecret, s.assistedSecret)) {
			result = ProvisionResult{State: result.State}
		}
		if !p.expires.IsZero() {
			delete(n.provisions, key)
		}
		n.mu.Unlock()
		return result, nil
	}
	n.mu.Unlock()
	var result ProvisionResult
	err := n.registry.QueryRow(ctx, "SELECT state FROM public.managed_provisioning WHERE token_hash=$1 AND actor=$2", key, actor).Scan(&result.State)
	return result, err
}

type Creation struct {
	Domain string `json:"domain"`
	State  string `json:"state"`
}

func (n *Network) Recent(ctx context.Context, actor int64) ([]Creation, error) {
	rows, err := n.registry.Query(ctx, `SELECT domain,state FROM public.managed_provisioning p
 WHERE actor=$1 AND (finished_at IS NULL OR (state IN ('failed','interrupted') AND finished_at>now()-interval '1 day'))
 AND NOT EXISTS(SELECT FROM public.managed_shops s WHERE s.domain=p.domain)
 ORDER BY started_at DESC LIMIT 20`, actor)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Creation])
}

// PlannedConnections applies the same per-domain reserves used by provisioning.
func PlannedConnections(runtime string, domains []string) (int, error) {
	usage, err := PlannedResources(runtime, domains)
	return usage.Connections, err
}

type Resources struct{ Connections, MemoryMiB, CPU int }

func PlannedResources(runtime string, domains []string) (Resources, error) {
	settings, err := readRuntime(config.NewEnv(map[string]string{"SHOPS_RUNTIME": runtime}))
	if err != nil {
		return Resources{}, err
	}
	n := Network{settings: settings}
	var usage Resources
	for _, domain := range domains {
		opt := n.options(domain)
		usage.Connections += n.cost(domain)
		usage.MemoryMiB += opt.MemoryMiB
		usage.CPU += opt.Parallelism
	}
	return usage, nil
}
