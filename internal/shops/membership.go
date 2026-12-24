package shops

import (
	"context"
	"maps"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Gateway profiles authorize SSH destinations. Only legacy aliases join automatically.
func (n *Network) loadMembers(legacy map[string]Remote) error {
	profiles := maps.Clone(legacy)
	if profiles == nil {
		profiles = map[string]Remote{}
	}
	if g, ok := n.gateway.(*Gateway); ok {
		for id := range g.Addresses {
			if id != "local" {
				if _, exists := profiles[id]; !exists {
					profiles[id] = Remote{Alias: id}
				}
			}
		}
	}
	active := map[string]Remote{}
	rows, err := n.registry.Query(n.life, "SELECT id,status FROM public.managed_nodes WHERE id<>'local'")
	if err != nil {
		return err
	}
	defer rows.Close()
	states := map[string]string{}
	for rows.Next() {
		var id, status string
		if err = rows.Scan(&id, &status); err != nil {
			return err
		}
		states[id] = status
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for id, p := range profiles {
		_, automatic := legacy[id]
		if states[id] != "disabled" && (automatic || states[id] != "") {
			active[id] = p
		}
	}
	n.profiles = profiles
	n.members.Store(&active)
	return nil
}

func (n *Network) activePeers() map[string]Remote {
	if p := n.members.Load(); p != nil {
		return *p
	}
	return nil
}

func (n *Network) NodeCandidates() map[string]string {
	result := map[string]string{}
	if g, ok := n.gateway.(*Gateway); ok {
		active := n.activePeers()
		for id, addr := range g.Addresses {
			if id != "local" && active[id].Alias == "" {
				result[id] = addr
			}
		}
	}
	return result
}

func (g *Gateway) unused(id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	raw, err := os.ReadFile(g.Path)
	if err != nil || !strings.Contains(string(raw), "\n}\nserver {") {
		return false
	}
	for _, field := range strings.Fields(string(raw)) {
		if strings.Trim(field, ";\"'") == g.address(id) {
			return false
		}
	}
	return true
}

func (n *Network) RegisterNode(ctx context.Context, id, name string, cents int) error {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 80 || strings.ContainsAny(name, "\r\n\x00") || cents < 0 || cents > 100000000 {
		return ErrNode
	}
	return n.changeMembership(ctx, id, name, cents, true, n.profiles[id], false)
}

func (n *Network) RemoveNode(ctx context.Context, id string) error {
	return n.changeMembership(ctx, id, "", 0, false, n.activePeers()[id], false)
}

func (n *Network) changeMembership(ctx context.Context, id, name string, cents int, add bool, p Remote, lost bool) error {
	g, ok := n.gateway.(*Gateway)
	allowed := p.Alias != "" && p.Alias == id
	if !ok || !allowed || id == "local" || !g.Has(id) {
		return ErrNode
	}
	n.membership.Lock()
	defer n.membership.Unlock()
	active := maps.Clone(n.activePeers())
	if _, present := active[id]; present == add {
		return ErrNode
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var r Reply
	if !lost && !g.unused(id) {
		return ErrNode
	}
	if !lost {
		var err error
		r, err = p.Call(ctx, Command{Action: "status"}, nil, nil)
		if err != nil || r.Release != n.release || r.Stores == nil || len(r.Stores) != 0 || len(r.Inventory) != 0 {
			return ErrNode
		}
	}
	c, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	var busy bool
	err = c.QueryRow(ctx, `SELECT EXISTS(SELECT FROM public.managed_shops WHERE node_id=$1)
 OR ($2=false AND EXISTS(SELECT FROM public.managed_placements WHERE node_id=$1))
 OR EXISTS(SELECT FROM public.managed_transfers WHERE (source=$1 OR target=$1) AND (step<>'done' OR cleanup_at IS NOT NULL))`, id, lost).Scan(&busy)
	if err != nil || busy {
		return ErrNode
	}
	if add {
		tag, err := c.Exec(ctx, `INSERT INTO public.managed_nodes(id,name,monthly_cents,release,last_seen,free_mib,db_budget,max_shops,resources,backups)
 VALUES($1,$2,$3,$4,now(),$5,$6,$7,$8,$9)
 ON CONFLICT(id) DO UPDATE SET status='active',name=excluded.name,monthly_cents=excluded.monthly_cents,release=excluded.release,last_seen=now(),free_mib=excluded.free_mib,db_budget=excluded.db_budget,max_shops=excluded.max_shops,resources=excluded.resources,backups=excluded.backups
 WHERE managed_nodes.status='disabled' AND NOT ('lost'=ANY(managed_nodes.alerts))`, id, name, cents, r.Release, r.FreeMiB, r.Budget, r.MaxShops, r.Resources, r.Backups)
		if err != nil || tag.RowsAffected() != 1 {
			return ErrNode
		}
		active[id] = p
	} else {
		query := `UPDATE public.managed_nodes SET status='disabled',last_seen=NULL,domains='{}',inventory='[]',alerts='{}' WHERE id=$1 AND status<>'disabled'`
		if lost {
			if g.withdraw(id) != nil {
				return ErrNode
			}
			query = `UPDATE public.managed_nodes SET status='disabled',last_seen=NULL,alerts=ARRAY['lost'] WHERE id=$1 AND status<>'disabled'`
		}
		tag, err := c.Exec(ctx, query, id)
		if err != nil || tag.RowsAffected() != 1 {
			return ErrNode
		}
		delete(active, id)
		if p.Config != "" || p.Socket != "" {
			g.installed.Delete(id)
		}
	}
	n.members.Store(&active)
	return nil
}
