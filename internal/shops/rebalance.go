package shops

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"
)

type Suggestion struct {
	Domain  string `json:"domain"`
	Source  string `json:"source"`
	Target  string `json:"target"`
	Reason  string `json:"reason"`
	SizeMiB uint64 `json:"sizeMiB"`
}

type placementPair struct {
	from, to Node
	priority int
	gain     float64
	reason   string
}

func (limits thresholds) pairs(nodes []Node) []placementPair {
	return limits.weightedPairs(nodes, nil)
}
func (limits thresholds) weightedPairs(nodes []Node, loads workloads) []placementPair {
	var pairs []placementPair
	for _, a := range nodes {
		if !a.Online || a.Shops == 0 {
			continue
		}
		priority, reason := 0, "Riduzione dello squilibrio tra negozi"
		if a.Status == "draining" {
			priority, reason = 2, "Nodo in svuotamento"
		} else if len(limits.alerts(a)) > 0 {
			priority, reason = 1, "Soglia di capacità raggiunta"
		}
		for _, b := range nodes {
			if a.ID == b.ID || !b.Online || b.Status != "active" || len(b.Alerts) > 0 || len(limits.alerts(b)) > 0 {
				continue
			}
			b.Shops++
			if len(limits.alerts(b)) > 0 {
				continue
			}
			x, y := 1., 1.
			if a.MaxShops > 0 && b.MaxShops > 0 {
				x, y = float64(a.MaxShops), float64(b.MaxShops)
			}
			before := float64(a.Shops)/x - float64(b.Shops-1)/y
			after := float64(a.Shops-1)/x - float64(b.Shops)/y
			gain := before - math.Abs(after)
			if priority == 0 && gain <= 1e-9 {
				if a.Shops < 2 || a.Shops < b.Shops-1 || len(loads.improvement(a, b)) == 0 {
					continue
				}
				pairs = append(pairs, placementPair{a, b, priority, 0, "Riduzione dello squilibrio di carico"})
				continue
			}
			pairs = append(pairs, placementPair{a, b, priority, gain, reason})
		}
	}
	slices.SortStableFunc(pairs, func(a, b placementPair) int {
		return cmp.Or(cmp.Compare(b.priority, a.priority), cmp.Compare(b.gain, a.gain), cmp.Compare(a.to.Shops, b.to.Shops), cmp.Compare(b.from.Shops, a.from.Shops))
	})
	return pairs
}

func compatibleMove(coordinator string, src, dest Reply) bool {
	return coordinator == src.Release && dest.Release == src.Release && maps.Equal(dest.Packages, src.Packages) && src.SizeMiB <= dest.FreeMiB/3
}

func (n *Network) Suggest(ctx context.Context) (*Suggestion, error) {
	if !n.FleetEnabled() {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var busy bool
	if err := n.registry.QueryRow(ctx, "SELECT EXISTS(SELECT FROM public.managed_transfers WHERE step<>'done')").Scan(&busy); err != nil || busy {
		return nil, err
	}
	nodes, err := n.Nodes(ctx)
	if err != nil {
		return nil, err
	}
	for i := range nodes {
		if nodes[i].ID == "local" {
			nodes[i].Domains = nil
			for _, s := range n.Panel() {
				nodes[i].Domains = append(nodes[i].Domains, s.Domain)
			}
			nodes[i].Shops = len(nodes[i].Domains)
		}
		slices.Sort(nodes[i].Domains)
	}
	list, err := n.Directory(ctx)
	if err != nil {
		return nil, err
	}
	loads := recentLoads(list, time.Now())
	// Inspect walks private storage, so bound the work per panel refresh.
	attempts := 0
	for _, pair := range n.thresholds.weightedPairs(nodes, loads) {
		a, ea := n.peer(pair.from.ID)
		b, eb := n.peer(pair.to.ID)
		if ea != nil || eb != nil || !n.gateway.Has(pair.from.ID) || !n.gateway.Has(pair.to.ID) {
			continue
		}
		domains := pair.from.Domains
		if len(domains) == 0 {
			continue
		}
		offset := int(time.Now().Unix()/60) % len(domains)
		ordered := append(slices.Clone(domains[offset:]), domains[:offset]...)
		gains := loads.improvement(pair.from, pair.to)
		slices.SortStableFunc(ordered, func(a, b string) int { return cmp.Compare(gains[b], gains[a]) })
		for _, d := range ordered {
			if pair.priority == 0 && gains != nil && gains[d] <= 0 {
				continue
			}
			if attempts >= 5 || ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if !n.gateway.Assigned(d, pair.from.ID) {
				continue
			}
			attempts++
			src, err := a.Call(ctx, Command{Action: "inspect", Domain: d}, nil, nil)
			if err != nil {
				continue
			}
			dest, err := b.Call(ctx, Command{Action: "capacity", Domain: d, Store: Store{Modules: src.Created.Modules}}, nil, nil)
			if err != nil || !compatibleMove(n.release, src, dest) {
				continue
			}
			projected := pair.to
			projected.Shops, projected.MaxShops = len(dest.Stores)+1, dest.MaxShops
			projected.Resources, projected.FreeMiB = dest.Resources, int64(dest.FreeMiB-src.SizeMiB)
			if len(n.thresholds.alerts(projected)) > 0 || n.gateway.Check(ctx, d, pair.to.ID) != nil {
				continue
			}
			reason := fmt.Sprintf("%s · %d MiB liberi stimati dopo lo spostamento", pair.reason, projected.FreeMiB)
			if gains[d] > 0 {
				reason += fmt.Sprintf(" · divario di carico ridotto di %.0f punti", gains[d])
			}
			return &Suggestion{d, pair.from.ID, pair.to.ID, reason, src.SizeMiB}, nil
		}
	}
	return nil, ctx.Err()
}

type workloads map[string]map[string]float64

func recentLoads(rows []Listing, now time.Time) workloads {
	result := workloads{}
	for _, r := range rows {
		s := r.Load
		if r.Stale || r.Moving || s == nil || s.At.After(now) || now.Sub(s.At) > 3*time.Minute || s.End.After(now) || now.Sub(s.End) > 90*time.Second {
			continue
		}
		if result[r.Node] == nil {
			result[r.Node] = map[string]float64{}
		}
		var storage float64
		if r.Space != nil {
			storage = float64(r.Space.Used)
		}
		result[r.Node][r.Domain] = float64(s.Requests)*(1+min(2., float64(s.P95)/500000)) + 5*float64(s.Rejected) + float64(s.Jobs) + 20*float64(s.Imports) + float64(s.Orders)/24 + (storage+float64(s.Database))/(1<<30)
	}
	return result
}

// A nil result preserves count-based placement when samples are missing or quiet.
func (w workloads) improvement(a, b Node) map[string]float64 {
	sum := func(n Node) (float64, bool) {
		var total float64
		for _, domain := range n.Domains {
			value, ok := w[n.ID][domain]
			if !ok {
				return 0, false
			}
			total += value
		}
		return total, true
	}
	x, ok := sum(a)
	y, ready := sum(b)
	if !ok || !ready || x+y < 30 {
		return nil
	}
	gains := map[string]float64{}
	for _, domain := range a.Domains {
		gain := x - y - math.Abs(x-y-2*w[a.ID][domain])
		if gain >= .15*(x+y) {
			gains[domain] = gain
		}
	}
	return gains
}
