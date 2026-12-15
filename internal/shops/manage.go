package shops

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

func (n *Network) managed(ctx context.Context, domain, reference string) (Store, *pgx.Conn, error) {
	s, ok := n.stores[domain]
	if !ok || reference == "" || s.Reference != reference || !identifier.MatchString(s.ID) || s.Domain != domain {
		return Store{}, nil, ErrDomain
	}
	conn, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return Store{}, nil, err
	}
	if _, err = conn.Exec(ctx, "SET idle_session_timeout=0"); err != nil {
		conn.Close(context.Background())
		return Store{}, nil, err
	}
	var matched bool
	err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended('shop:'||domain,0)) FROM public.managed_shops WHERE domain=$1 AND id=$2 AND modules=$3 AND removal=$4`, domain, s.ID, s.Modules, s.Removal).Scan(&matched)
	if err != nil || !matched {
		conn.Close(context.Background())
		return Store{}, nil, ErrDomain
	}
	return s, conn, nil
}

// Remove the instance from routing before waiting for requests and stopping its workers.
func (n *Network) stopStore(domain string) bool {
	n.mu.Lock()
	site := n.sites[domain]
	delete(n.sites, domain)
	n.mu.Unlock()
	if site == nil {
		return false
	}
	site.requests.Wait()
	site.Close()
	return true
}

func (n *Network) publish(s Store, site *Instance) {
	if site != nil {
		site.Start()
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.stores[s.Domain] = s
	if site != nil {
		n.sites[s.Domain] = site
	}
}

func (n *Network) resume(s Store) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	site, _ := n.initialize(ctx, &s, false)
	n.publish(s, site)
}

func (n *Network) AddModules(ctx context.Context, domain, reference string, ids []string) ([]string, error) {
	n.management.Lock()
	defer n.management.Unlock()
	s, conn, err := n.managed(ctx, domain, reference)
	if err != nil {
		return nil, err
	}
	defer conn.Close(context.Background())
	if s.Removal != "" || len(ids) == 0 {
		return nil, ErrDomain
	}
	updated := s
	updated.Modules = slices.Clone(s.Modules)
	for _, id := range ids {
		if slices.Contains(updated.Modules, id) {
			return nil, errors.New("modulo già assegnato")
		}
		updated.Modules = append(updated.Modules, id)
	}
	var next *Instance
	if n.stopStore(domain) {
		next, err = n.initialize(ctx, &updated, false)
		if err != nil {
			n.resume(s)
			return nil, err
		}
	}
	tag, err := conn.Exec(ctx, "UPDATE public.managed_shops SET modules=$1 WHERE id=$2 AND modules=$3 AND removal=''", updated.Modules, s.ID, s.Modules)
	if err != nil || tag.RowsAffected() != 1 {
		if next != nil {
			next.Close()
			n.resume(s)
		}
		return nil, ErrDomain
	}
	n.publish(updated, next)
	return updated.Modules, nil
}
