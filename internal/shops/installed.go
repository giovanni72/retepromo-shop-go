package shops

import (
	"context"
	"errors"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (g *Gateway) address(id string) string {
	if v, ok := g.installed.Load(id); ok {
		return v.(string)
	}
	return g.Addresses[id]
}

// A profile is published only after the SSH agent and private TLS endpoint pass.
func (g *Gateway) attach(id, address string) bool {
	a, e := netip.ParseAddrPort(address)
	if e != nil || !a.Addr().Is4() || !a.Addr().IsPrivate() || a.Port() != 18444 || g.Addresses[id] != "" {
		return false
	}
	for _, existing := range g.Addresses {
		if existing == address {
			return false
		}
	}
	unique := true
	g.installed.Range(func(key, value any) bool {
		if key != id && value == address {
			unique = false
		}
		return unique
	})
	if !unique {
		return false
	}
	value, _ := g.installed.LoadOrStore(id, address)
	return value == address
}

func (n *Network) WatchInstalled(dir string) {
	g, ok := n.gateway.(*Gateway)
	if !ok || !filepath.IsAbs(dir) {
		return
	}
	scan := func() {
		files, _ := filepath.Glob(filepath.Join(dir, "vps-*.profile"))
		for _, file := range files {
			id := strings.TrimSuffix(filepath.Base(file), ".profile")
			if !nodeAlias.MatchString(id) || n.profiles[id].Alias != "" {
				continue
			}
			if n.activePeers()[id].Alias == id {
				continue
			}
			var status string
			queryErr := n.registry.QueryRow(n.life, "SELECT status FROM managed_nodes WHERE id=$1", id).Scan(&status)
			if status == "disabled" || queryErr != nil && !errors.Is(queryErr, pgx.ErrNoRows) {
				continue
			}
			raw, e := os.ReadFile(file)
			if e != nil || !g.attach(id, string(raw)) {
				continue
			}
			p := Remote{Alias: id, Config: filepath.Join(dir, id+".ssh")}
			if fi, err := os.Stat(filepath.Join(dir, id+".sock")); err == nil && fi.Mode()&os.ModeSocket != 0 {
				p.Socket = filepath.Join(dir, id+".sock")
				p.Config = ""
			}
			if errors.Is(queryErr, pgx.ErrNoRows) {
				if n.changeMembership(n.life, id, id, 0, true, p, false) != nil {
					g.installed.Delete(id)
					continue
				}
			} else {
				n.membership.Lock()
				active := maps.Clone(n.activePeers())
				active[id] = p
				n.members.Store(&active)
				n.membership.Unlock()
			}
			n.watchPeer(p)
			_ = os.WriteFile(file+".ready", []byte(id), 0600)
		}
	}
	scan()
	n.tasks.Go(func() {
		tick := time.NewTicker(4 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-n.life.Done():
				return
			case <-tick.C:
				scan()
			}
		}
	})
}

func (n *Network) watchPeer(peer Remote) {
	n.tasks.Go(func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			ctx, cancel := context.WithTimeout(n.life, 12*time.Second)
			if err := n.probe(ctx, peer); err != nil && n.life.Err() == nil {
				logProbe(peer)
			}
			cancel()
			if (peer.Config != "" || peer.Socket != "") && n.activePeers()[peer.Alias].Alias == "" {
				return
			}
			select {
			case <-n.life.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

func (n *Network) Detached(ctx context.Context, id string) bool {
	if !nodeAlias.MatchString(id) || id == "local" || n.activePeers()[id].Alias != "" {
		return false
	}
	var ok bool
	return n.registry.QueryRow(ctx, `SELECT status='disabled'
 AND NOT EXISTS(SELECT FROM managed_placements WHERE node_id=$1)
 AND NOT EXISTS(SELECT FROM managed_transfers WHERE (source=$1 OR target=$1) AND (step<>'done' OR cleanup_at IS NOT NULL))
 FROM managed_nodes WHERE id=$1`, id).Scan(&ok) == nil && ok
}

func (n *Network) DisconnectLost(ctx context.Context, id string) bool {
	if !strings.HasPrefix(id, "vps-") || !nodeAlias.MatchString(id) {
		return false
	}
	var lost bool
	if n.registry.QueryRow(ctx, "SELECT status='disabled' AND 'lost'=ANY(alerts) FROM managed_nodes WHERE id=$1", id).Scan(&lost) != nil {
		return false
	}
	if lost || n.Detached(ctx, id) {
		return true
	}
	p := n.activePeers()[id]
	return p.Socket != "" && n.changeMembership(ctx, id, "", 0, false, p, true) == nil
}
func (n *Network) ReconnectInstalled(ctx context.Context, id string) bool {
	dir := os.Getenv("VPS_PROFILES")
	if dir == "" || !strings.HasPrefix(id, "vps-") || !n.Detached(ctx, id) {
		return false
	}
	g, ok := n.gateway.(*Gateway)
	b, e := os.ReadFile(filepath.Join(dir, id+".profile"))
	if !ok || e != nil || !g.attach(id, string(b)) {
		return false
	}
	p := Remote{Alias: id, Socket: filepath.Join(dir, id+".sock")}
	var name string
	var cents int
	if n.registry.QueryRow(ctx, "SELECT name,monthly_cents FROM managed_nodes WHERE id=$1 AND status='disabled'", id).Scan(&name, &cents) != nil || n.changeMembership(ctx, id, name, cents, true, p, false) != nil {
		return false
	}
	n.watchPeer(p)
	return true
}
func (n *Network) Unregistered(ctx context.Context, id string) bool {
	var unused bool
	return nodeAlias.MatchString(id) && n.registry.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM managed_nodes WHERE id=$1)", id).Scan(&unused) == nil && unused
}
