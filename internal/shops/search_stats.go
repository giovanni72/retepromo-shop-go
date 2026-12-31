package shops

import (
	"context"
	"time"

	"app/support/catalog"
)

// Only expose the aggregate for the selected, currently attached shop.
func (n *Network) SearchMisses(ctx context.Context, domain, reference string) ([]catalog.SearchMiss, error) {
	n.mu.RLock()
	site := n.sites[domain]
	if site == nil || reference == "" || n.stores[domain].Reference != reference || site.Pools["management"] == nil {
		n.mu.RUnlock()
		return nil, ErrDomain
	}
	site.requests.begin()
	n.mu.RUnlock()
	defer site.requests.Done()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	rows, err := site.Pools["management"].QueryContext(ctx, `
 SELECT term,sum(hits)::bigint AS hits,to_char(max(day),'YYYY-MM-DD') AS last
 FROM store_search_misses WHERE day>=(now() AT TIME ZONE 'UTC')::date-29
 GROUP BY term ORDER BY hits DESC,last DESC,term LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []catalog.SearchMiss{}
	for rows.Next() {
		var item catalog.SearchMiss
		if err := rows.Scan(&item.Term, &item.Hits, &item.Last); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}
