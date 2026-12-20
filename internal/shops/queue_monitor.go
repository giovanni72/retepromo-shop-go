package shops

import (
	"context"
	"time"
)

type ShopLoad struct {
	At     time.Time `json:"at"`
	Jobs   int64     `json:"jobs"`
	Failed int64     `json:"failed"`
}

func (n *Network) monitorQueues() {
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case <-timer.C:
			for _, store := range n.Panel() {
				if n.life.Err() != nil {
					return
				}
				n.sampleQueue(store.Domain)
			}
			timer.Reset(time.Minute)
		}
	}
}

func (n *Network) sampleQueue(domain string) {
	n.mu.RLock()
	site := n.sites[domain]
	if site == nil || site.Pools["management"] == nil {
		n.mu.RUnlock()
		return
	}
	site.requests.Add(1)
	n.mu.RUnlock()
	defer site.requests.Done()
	ctx, cancel := context.WithTimeout(n.life, 2*time.Second)
	defer cancel()
	sample := &ShopLoad{At: time.Now()}
	err := site.Pools["management"].QueryRowContext(ctx, `SELECT (SELECT count(*) FROM jobs),
 (SELECT count(*) FROM failed_jobs WHERE failed_at>=now()-interval '24 hours')`).Scan(&sample.Jobs, &sample.Failed)
	if err == nil {
		n.mu.Lock()
		site.load = sample
		n.mu.Unlock()
	}
}
