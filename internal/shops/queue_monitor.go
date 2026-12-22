package shops

import (
	"context"
	"time"
)

type trafficWindow struct {
	End      time.Time `json:"end"`
	Requests int       `json:"requests"`
	Rejected int       `json:"rejected"`
	P95      int64     `json:"p95"`
}

type ShopLoad struct {
	trafficWindow
	Database    int64     `json:"database"`
	Orders      int64     `json:"orders"`
	Imports     int64     `json:"imports"`
	Connections int64     `json:"connections"`
	At          time.Time `json:"at"`
	Jobs        int64     `json:"jobs"`
	Failed      int64     `json:"failed"`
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
	site.requests.begin()
	n.mu.RUnlock()
	defer site.requests.Done()
	ctx, cancel := context.WithTimeout(n.life, 2*time.Second)
	defer cancel()
	sample := &ShopLoad{At: time.Now()}
	err := site.Pools["management"].QueryRowContext(ctx, `SELECT (SELECT count(*) FROM jobs),
 (SELECT count(*) FROM failed_jobs WHERE failed_at>=now()-interval '24 hours'),
 pg_database_size(current_database()),
 (SELECT count(*) FROM shop_orders WHERE created_at>=now()-interval '24 hours'),
 (SELECT count(*) FROM catalog_import_jobs WHERE state IN ('queued','running')),
 (SELECT count(*) FROM pg_stat_activity WHERE datname=current_database())`).Scan(
		&sample.Jobs, &sample.Failed, &sample.Database, &sample.Orders, &sample.Imports, &sample.Connections)
	if err == nil {
		n.mu.Lock()
		site.load = sample
		n.mu.Unlock()
	}
}
