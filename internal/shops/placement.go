package shops

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrPlacement = errors.New("assegnazione da verificare")

func blockedOperation(ctx context.Context, c *pgx.Conn, id string) bool {
	var blocked bool
	return c.QueryRow(ctx, "SELECT EXISTS(SELECT FROM public.managed_aborted_operations WHERE operation=$1)", id).Scan(&blocked) != nil || blocked
}

// Serialize the absence check with provisioning. Fence a delayed create command
// before reporting the domain free, even after a lost SSH reply.
func (n LocalNode) placementState(ctx context.Context, q Command) (Reply, error) {
	d, err := Domain(q.Domain)
	if err != nil || d != q.Domain || q.Operation != "" && !operationID.MatchString(q.Operation) {
		return Reply{}, ErrDomain
	}
	defer n.lockDomain(d)()
	c, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return Reply{}, err
	}
	defer c.Close(context.Background())
	var locked bool
	if err = c.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended('shop:'||$1,0))", d).Scan(&locked); err != nil || !locked {
		return Reply{}, ErrNode
	}
	n.mu.RLock()
	s, known := n.stores[d]
	site := n.sites[d]
	live := site != nil && (site.Available == nil || site.Available())
	n.mu.RUnlock()
	var matched bool
	err = c.QueryRow(ctx, `SELECT CASE WHEN $2 THEN EXISTS(SELECT FROM managed_shops WHERE domain=$1 AND id=$3 AND assignment_generation=$4 AND hold='' AND removal='' AND node_id='local')
 ELSE NOT EXISTS(SELECT FROM managed_shops WHERE domain=$1) END`, d, known, s.ID, s.Generation).Scan(&matched)
	if err != nil || !matched || known != live || s.hold != "" || s.Removal != "" {
		return Reply{}, ErrNode
	}
	if q.Operation != "" {
		if _, err = c.Exec(ctx, "INSERT INTO public.managed_aborted_operations(operation,domain) VALUES($1,$2) ON CONFLICT DO NOTHING", q.Operation, d); err != nil {
			return Reply{}, err
		}
	}
	return Reply{Known: known, Active: live, Release: n.release}, nil
}

func (n *Network) ReconcilePlacement(ctx context.Context, domain string, actor int64) error {
	n.membership.RLock()
	defer n.membership.RUnlock()
	d, err := Domain(domain)
	if !n.FleetEnabled() || err != nil || d != domain || actor < 1 {
		return ErrDomain
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	c, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	if !lockArchiveDomain(ctx, c, d) {
		return ErrNode
	}
	if err = n.reconcilePlacement(ctx, c, d); err != nil {
		return err
	}
	n.Record(d, actor, "Assegnazione verificata", "")
	return nil
}

func (n *Network) reconcilePlacement(ctx context.Context, c *pgx.Conn, d string) error {
	var id, attempt string
	// A shop created before fleet mode may have a local route but no reservation.
	var busy bool
	if err := c.QueryRow(ctx, `SELECT coalesce(p.node_id,''),coalesce(p.attempt,''),
 EXISTS(SELECT FROM managed_transfers WHERE domain=$1 AND step<>'done')
 FROM (SELECT 1) x LEFT JOIN managed_placements p ON p.domain=$1`, d).Scan(&id, &attempt, &busy); err != nil || busy {
		return ErrDomain
	}
	orphan := id == ""
	if orphan {
		if !n.gateway.Assigned(d, "local") || n.gateway.Assigned(d, "") {
			return ErrDomain
		}
		id = "local"
		var missing bool
		if err := c.QueryRow(ctx, "SELECT EXISTS(SELECT FROM managed_nodes WHERE status<>'disabled' AND id<>'local' AND NOT (id=ANY($1::text[])))", slices.Collect(maps.Keys(n.activePeers()))).Scan(&missing); err != nil || missing {
			return ErrNode
		}
	}
	if !n.gateway.Has(id) {
		return ErrNode
	}
	var found, active bool
	for _, key := range append(slices.Collect(maps.Keys(n.activePeers())), "local") {
		peer, err := n.peer(key)
		if err != nil {
			return err
		}
		cmd := Command{Action: "placement", Domain: d}
		if key == id {
			cmd.Operation = attempt
			found = true
		}
		state, err := peer.Call(ctx, cmd, nil, nil)
		if err != nil || state.Release != n.release || state.Known && key != id {
			return ErrNode
		}
		if key == id && state.Known {
			active = true
		}
	}
	if !found {
		return ErrNode
	}
	if orphan && active {
		return ErrDomain
	}
	if active {
		if !n.gateway.Assigned(d, "") && !n.gateway.Assigned(d, id) {
			return ErrDomain
		}
		return n.gateway.Switch(ctx, d, "", id)
	}
	return n.releasePlacement(ctx, c, d, id)
}

func (n *Network) releasePlacement(ctx context.Context, c *pgx.Conn, d, id string) error {
	if !n.gateway.Assigned(d, "") {
		if !n.gateway.Assigned(d, id) {
			return ErrDomain
		}
		if err := n.gateway.Switch(ctx, d, id, ""); err != nil {
			return err
		}
	}
	_, err := c.Exec(ctx, "DELETE FROM public.managed_placements WHERE domain=$1 AND node_id=$2", d, id)
	return err
}
