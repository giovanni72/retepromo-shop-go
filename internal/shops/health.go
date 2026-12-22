package shops

import (
	"context"
	"sync"
	"time"
)

type healthSample struct {
	at                                           string
	smtp, stripe, blocked, paypal, paypalBlocked bool
}

func (n *Network) Refresh(ctx context.Context, s Store) (Store, error) {
	n.mu.RLock()
	site := n.sites[s.Domain]
	live := n.stores[s.Domain]
	if site == nil || live.Reference != s.Reference {
		n.mu.RUnlock()
		return Store{}, ErrDomain
	}
	site.requests.begin()
	n.mu.RUnlock()
	defer site.requests.Done()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if site.SMTPReady != nil {
		s.SMTPReady = site.SMTPReady(ctx)
	}
	if site.paypalClient != nil {
		s.PayPalUnavailable = site.paypalClient.Ready(ctx) != nil
		s.PayPalPackageBlocked = site.paypalClient.PackageBlocked()
	}
	if site.stripeClient != nil {
		s.StripeUnavailable = site.stripeClient.Ready(ctx) != nil
		s.StripePackageBlocked = site.stripeClient.PackageBlocked()
	}
	if s.Status == "active" || s.Status == "assisted" {
		if s.AssistedOwnerID > 0 && site.Pending != nil {
			pending, err := site.Pending(ctx, s)
			if err != nil {
				s.Status = "unavailable"
			} else if pending {
				s.Status = "assisted"
			} else {
				s.Status = "active"
			}
		}
	}
	if ctx.Err() != nil {
		return s, ctx.Err()
	}
	s.HealthAt = time.Now().UTC().Format(time.RFC3339)
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.sites[s.Domain] != site || s.Revision != live.Revision {
		return Store{}, ErrDomain
	}
	site.health = healthSample{s.HealthAt, s.SMTPReady, s.StripeUnavailable, s.StripePackageBlocked, s.PayPalUnavailable, s.PayPalPackageBlocked}
	return s, nil
}

func (n *Network) List(ctx context.Context) []Store {
	stores := n.Panel()
	var wg sync.WaitGroup
	jobs := make(chan int)
	for range min(4, len(stores)) {
		wg.Go(func() {
			for i := range jobs {
				if checked, e := n.Refresh(ctx, stores[i]); e == nil {
					stores[i] = checked
				}
			}
		})
	}
	for i := range stores {
		if stores[i].Status != "unavailable" {
			jobs <- i
		}
	}
	close(jobs)
	wg.Wait()
	return stores
}

func (n *Network) monitorHealth() {
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case <-timer.C:
			n.List(n.life)
			timer.Reset(30 * time.Second)
		}
	}
}
