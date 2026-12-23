package shops

import (
	"context"
	"slices"
	"strings"
	"time"

	"app/internal/mediaquota"
)

type Listing struct {
	CreatedAt            time.Time         `json:"createdAt"`
	DeliveredAt          *time.Time        `json:"deliveredAt,omitempty"`
	StripePackageBlocked bool              `json:"stripePackageBlocked,omitempty"`
	OverLimit            bool              `json:"overLimit,omitempty"`
	PlanAnomaly          string            `json:"planAnomaly,omitempty"`
	StripeConfigured     bool              `json:"stripeConfigured,omitempty"`
	StripeUnavailable    bool              `json:"stripeUnavailable,omitempty"`
	PayPalSandboxWebhook string            `json:"paypalSandboxWebhook,omitempty"`
	PayPalConfigured     bool              `json:"paypalConfigured,omitempty"`
	PayPalUnavailable    bool              `json:"paypalUnavailable,omitempty"`
	PayPalPackageBlocked bool              `json:"paypalPackageBlocked,omitempty"`
	URL                  string            `json:"url,omitempty"`
	Load                 *ShopLoad         `json:"load"`
	Revision             int64             `json:"revision"`
	Domain               string            `json:"domain"`
	Name                 string            `json:"name"`
	Email                string            `json:"email"`
	Node                 string            `json:"node"`
	Generation           int64             `json:"generation"`
	Reference            string            `json:"reference"`
	Release              string            `json:"release"`
	Status               string            `json:"status"`
	SSRMode              string            `json:"ssrMode"`
	Rendering            RenderStatus      `json:"rendering"`
	Storefront           string            `json:"storefront"`
	Modules              []string          `json:"modules"`
	Contract             Contract          `json:"contract"`
	Commercial           string            `json:"commercial"`
	Space                *mediaquota.Space `json:"space"`
	Backup               *time.Time        `json:"backup"`
	Seen                 time.Time         `json:"seen"`
	Stale                bool              `json:"stale"`
	Moving               bool              `json:"moving"`
}

func (n *Network) listings(ctx context.Context, stores []Store) []Listing {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	refs := map[string]bool{}
	for _, s := range stores {
		refs[s.Reference] = true
	}
	last := map[string]time.Time{}
	rows, err := n.registry.Query(ctx, "SELECT domain,max(occurred_at) FROM public.managed_activity WHERE action='Backup completo' GROUP BY domain")
	if err == nil {
		for rows.Next() {
			var d string
			var at time.Time
			if rows.Scan(&d, &at) == nil {
				last[d] = at
			}
		}
		rows.Close()
	}
	spaces := n.MediaSpaces(ctx, refs)
	n.measureContracts(ctx, stores, spaces)
	list := make([]Listing, 0, len(stores))
	for _, s := range stores {
		l := Listing{SSRMode: s.SSRMode, Rendering: s.Rendering, CreatedAt: s.CreatedAt, DeliveredAt: s.DeliveredAt, StripePackageBlocked: s.StripePackageBlocked, OverLimit: s.OverLimit, PlanAnomaly: s.PlanAnomaly, URL: s.URL, StripeConfigured: s.StripeConfigured, StripeUnavailable: s.StripeUnavailable, PayPalSandboxWebhook: s.PayPalSandboxWebhook, PayPalConfigured: s.PayPalConfigured, PayPalUnavailable: s.PayPalUnavailable, PayPalPackageBlocked: s.PayPalPackageBlocked, Revision: s.Revision, Domain: s.Domain, Name: s.Name, Email: s.Email, Generation: s.Generation, Reference: s.Reference, Status: s.Status, Storefront: s.Storefront, Modules: s.Modules, Contract: s.Contract, Commercial: s.Commercial, Space: spaces[s.Reference], Seen: time.Now(), Release: n.release}
		if b, ok := last[s.Domain]; ok {
			l.Backup = &b
		}
		n.mu.RLock()
		if site := n.sites[s.Domain]; site != nil && n.stores[s.Domain].Reference == s.Reference {
			if site.load != nil && site.traffic != nil {
				copy := *site.load
				site.traffic.mu.Lock()
				copy.trafficWindow = site.traffic.window
				site.traffic.mu.Unlock()
				l.Load = &copy
			}
		}
		n.mu.RUnlock()
		list = append(list, l)
	}
	return list
}

// Directory uses the assigned node even while both agents report the same domain.
func (n *Network) Directory(ctx context.Context) ([]Listing, error) {
	rows, err := n.registry.Query(ctx, `SELECT id,inventory,last_seen>now()-interval '90 seconds' IS TRUE FROM public.managed_nodes WHERE status<>'disabled' AND id<>'local'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byNode := map[string][]Listing{}
	online := map[string]bool{"local": true}
	for rows.Next() {
		var id string
		var list []Listing
		var live bool
		if err = rows.Scan(&id, &list, &live); err != nil {
			return nil, err
		}
		byNode[id] = list
		online[id] = live
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	byNode["local"] = n.listings(ctx, n.Panel())
	assignments := map[string]string{}
	moving := map[string]bool{}
	positions, err := n.registry.Query(ctx, `SELECT p.domain,p.node_id,EXISTS(SELECT FROM public.managed_transfers t WHERE t.domain=p.domain AND t.step<>'done') FROM public.managed_placements p`)
	if err != nil {
		return nil, err
	}
	defer positions.Close()
	for positions.Next() {
		var d, node string
		var busy bool
		if err = positions.Scan(&d, &node, &busy); err != nil {
			return nil, err
		}
		assignments[d] = node
		moving[d] = busy
	}
	if err = positions.Err(); err != nil {
		return nil, err
	}
	list := mergeListings(byNode, online, assignments, moving)
	versions := n.planVersions(ctx)
	for i := range list {
		l := &list[i]
		l.PlanAnomaly = versions.check(l.Contract, l.PlanAnomaly)
	}
	return list, nil
}

func mergeListings(byNode map[string][]Listing, online map[string]bool, assignments map[string]string, moving map[string]bool) []Listing {
	result := map[string]Listing{}
	for node, list := range byNode {
		for _, l := range list {
			assigned := assignments[l.Domain]
			if assigned != "" && assigned != node {
				continue
			}
			l.Node = node
			l.Stale = !online[node] || (assigned == "" && node != "local")
			l.Moving = moving[l.Domain]
			if old, ok := result[l.Domain]; ok && old.Node < node {
				continue
			}
			result[l.Domain] = l
		}
	}
	for domain, node := range assignments {
		if _, ok := result[domain]; !ok {
			result[domain] = Listing{Domain: domain, Node: node, Stale: true, Moving: moving[domain]}
		}
	}
	list := make([]Listing, 0, len(result))
	for _, l := range result {
		list = append(list, l)
	}
	slices.SortFunc(list, func(a, b Listing) int { return strings.Compare(a.Domain, b.Domain) })
	return list
}
