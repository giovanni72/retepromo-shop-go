package shops

import (
	"context"
	"sync"
	"time"

	"app/internal/mediaquota"
)

const incompleteChange = `EXISTS(SELECT FROM public.managed_plan_changes c WHERE c.shop_id=s.id AND
 ((c.version=coalesce((s.contract->>'version')::bigint,0) AND c.revision=s.module_revision AND c.step IN ('requested','prepared'))
 OR (c.version=(s.contract->>'version')::bigint-1 AND c.step='registered')))`

func (n *Network) CommercialPanel(ctx context.Context) []Store {
	stores := n.Panel()
	refs := map[string]bool{}
	for _, s := range stores {
		if s.Contract.Subscription != nil || s.Contract.QuotaMiB > 0 {
			refs[s.Reference] = true
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	n.measureContracts(ctx, stores, n.MediaSpaces(ctx, refs))
	versions := n.planVersions(ctx)
	for i := range stores {
		s := &stores[i]
		s.PlanAnomaly = versions.check(s.Contract, s.PlanAnomaly)
	}
	return stores
}

func (n *Network) measureContracts(ctx context.Context, stores []Store, spaces map[string]*mediaquota.Space) {
	pending := map[string]bool{}
	rows, err := n.registry.Query(ctx, `SELECT s.id FROM public.managed_shops s WHERE `+incompleteChange)
	if err == nil {
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				break
			}
			pending[id] = true
		}
		rows.Close()
		if err == nil {
			err = rows.Err()
		}
	}
	jobs := make(chan *Store, len(stores))
	for i := range stores {
		s := &stores[i]
		switch {
		case s.contractPending:
			s.PlanAnomaly = "Salvataggio del contratto in verifica"
		case s.limitsPending:
			s.PlanAnomaly = "Quote del contratto da riallineare"
		case pending[s.ID]:
			s.PlanAnomaly = "Cambio da completare"
		case err != nil:
			s.PlanAnomaly = "Stato contratto non verificato"
		}
		if limit := limitFor(s.Contract, "mediaMiB"); limit.Value != nil {
			if space := spaces[s.Reference]; space != nil {
				s.OverLimit = space.Used > *limit.Value*1048576
			} else if s.PlanAnomaly == "" {
				s.PlanAnomaly = "Spazio non verificato"
			}
		}
		if s.Contract.Subscription != nil {
			jobs <- s
		}
	}
	close(jobs)
	var wg sync.WaitGroup
	for range min(4, len(jobs)) {
		wg.Go(func() {
			for s := range jobs {
				n.mu.RLock()
				site := n.sites[s.Domain]
				n.mu.RUnlock()
				var excess bool
				if site == nil || site.Pools["management"] == nil || site.Pools["management"].QueryRowContext(ctx, `SELECT bool_or(used + CASE WHEN resource='admins' AND used=0 AND EXISTS(SELECT FROM admin_setup WHERE NOT completed AND expires_at>clock_timestamp() AT TIME ZONE 'UTC') THEN 1 ELSE 0 END > coalesce(capacity,used+1)) FROM shop_resource_limits WHERE version=$1 HAVING count(*)=2`, s.Contract.Version).Scan(&excess) != nil {
					if s.PlanAnomaly == "" {
						s.PlanAnomaly = "Consumi non verificati"
					}
				} else {
					s.OverLimit = s.OverLimit || excess
				}
			}
		})
	}
	wg.Wait()
}

type planVersions map[[2]int64]bool

func (n *Network) planVersions(ctx context.Context) planVersions {
	rows, err := n.registry.Query(ctx, `SELECT plan_id,revision FROM public.managed_plan_revisions`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	v := planVersions{}
	for rows.Next() {
		var key [2]int64
		if rows.Scan(&key[0], &key[1]) != nil {
			return nil
		}
		v[key] = true
	}
	if rows.Err() != nil {
		return nil
	}
	return v
}
func (v planVersions) check(c Contract, prior string) string {
	if prior != "" {
		return prior
	}
	if sub := c.Subscription; sub != nil && sub.Offer.PlanID > 0 {
		if v == nil {
			return "Listino non verificato"
		}
		if !v[[2]int64{sub.Offer.PlanID, sub.Offer.Revision}] {
			return "Revisione assente nel listino centrale"
		}
	}
	if c.Pending != nil {
		return v.check(c.Pending.Next, "")
	}
	return ""
}
