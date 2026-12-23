package shops

import (
	"context"
	"time"
)

func (n *Network) RevokeSupport(ctx context.Context, domain, reference string) error {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || s.Reference != reference || site.Revoke == nil {
		return ErrDomain
	}
	return site.Revoke(ctx)
}

func (n *Network) trackDeliveries() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case <-ticker.C:
			n.mu.RLock()
			var domains []string
			for d, s := range n.stores {
				if s.AssistedOwnerID > 0 && s.Removal == "" {
					domains = append(domains, d)
				}
			}
			n.mu.RUnlock()
			for _, d := range domains {
				if n.life.Err() != nil {
					return
				}
				n.finishDelivery(d)
			}
		}
	}
}

func (n *Network) finishDelivery(domain string) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || site.Delivered == nil || s.AssistedOwnerID == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(n.life, 3*time.Second)
	defer cancel()
	done, err := site.Delivered(ctx, s.AssistedOwnerID)
	if err != nil || !done {
		return
	}
	delivered, err := n.recordDelivery(ctx, s)
	if err != nil {
		return
	}
	s.DeliveredAt = &delivered
	s.AssistedOwnerID = 0
	s.assistedSecret = nil
	n.mu.Lock()
	n.stores[domain] = s
	n.mu.Unlock()
}

// A later poll can recover the timestamp after a lost reply. Only the
// transition from the expected owner produces an activity entry.
func (n *Network) recordDelivery(ctx context.Context, s Store) (time.Time, error) {
	var delivered time.Time
	err := n.registry.QueryRow(ctx, `WITH changed AS (
 UPDATE public.managed_shops SET assisted_secret=NULL, assisted_owner_id=0,delivered_at=coalesce(delivered_at,now())
 WHERE id=$1 AND domain=$2 AND removal='' AND assisted_owner_id=$3 AND assisted_owner_id>0
 RETURNING domain, delivered_at
 ), logged AS (
 INSERT INTO public.managed_activity(domain,actor,action,detail)
 SELECT domain,0,'Credenziali iniziali ritirate','' FROM changed
 )
 SELECT delivered_at FROM changed
 UNION ALL SELECT delivered_at FROM public.managed_shops
 WHERE id=$1 AND domain=$2 AND removal='' AND assisted_owner_id=0 AND delivered_at IS NOT NULL AND assisted_secret IS NULL`,
		s.ID, s.Domain, s.AssistedOwnerID).Scan(&delivered)
	return delivered, err
}
