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
			raw, e := os.ReadFile(file)
			if e != nil || !g.attach(id, string(raw)) {
				continue
			}
			p := Remote{Alias: id, Config: filepath.Join(dir, id+".ssh")}
			if fi, err := os.Stat(filepath.Join(dir, id+".sock")); err == nil && fi.Mode()&os.ModeSocket != 0 {
				p.Socket = filepath.Join(dir, id+".sock")
				p.Config = ""
			}
			var status string
			e = n.registry.QueryRow(n.life, "SELECT status FROM managed_nodes WHERE id=$1", id).Scan(&status)
			switch {
			case errors.Is(e, pgx.ErrNoRows):
				if n.changeMembership(n.life, id, id, 0, true, p) != nil {
					g.installed.Delete(id)
					continue
				}
			case e != nil:
				continue
			case status == "disabled":
				g.installed.Delete(id)
				continue
			default:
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
