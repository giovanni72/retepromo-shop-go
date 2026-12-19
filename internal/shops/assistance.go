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
	tag, err := n.registry.Exec(ctx, `UPDATE public.managed_shops SET assisted_secret=NULL, assisted_owner_id=0,delivered_at=coalesce(delivered_at,now()) WHERE id=$1 AND removal=''`, s.ID)
	if err != nil || tag.RowsAffected() != 1 {
		return
	}
	n.Record(domain, 0, "Credenziali iniziali ritirate", "")
	now := time.Now().UTC()
	s.DeliveredAt = &now
	s.AssistedOwnerID = 0
	s.assistedSecret = nil
	n.mu.Lock()
	n.stores[domain] = s
	n.mu.Unlock()
}
