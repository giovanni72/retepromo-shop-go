package shops

import (
	"app/internal/releaseagent"
	"context"
	"crypto/rand"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

type Move struct {
	CleanupPending bool   `json:"cleanupPending"`
	Cancelled      bool   `json:"cancelled"`
	ID             string `json:"id"`
	Domain         string `json:"domain"`
	Source         string `json:"source"`
	Target         string `json:"target"`
	Step           string `json:"step"`
	Paused         bool   `json:"paused"`
	EstimateMiB    int64  `json:"estimateMiB"`
	ArchiveBytes   int64  `json:"archiveBytes"`
	ElapsedMS      int64  `json:"elapsedMs"`
	Actor          int64  `json:"-"`
}

// Local placements still need the gateway after the last remote node leaves.
func (n *Network) FleetEnabled() bool { return n.gateway != nil }
func (n *Network) peer(id string) (Remote, error) {
	if id == "local" {
		return Remote{Socket: filepath.Join(n.root, "control.sock")}, nil
	}
	p, ok := n.activePeers()[id]
	if !ok {
		return Remote{}, ErrNode
	}
	return p, nil
}
func (n *Network) Moves(ctx context.Context) ([]Move, error) {
	rows, e := n.registry.Query(ctx, `SELECT cleanup_at IS NOT NULL,cancelled,id,domain,source,target,step,paused,estimate_mib,archive_bytes,
 greatest(0,extract(epoch from ((case when paused or step='done' then updated_at else now() end)-started_at))*1000)::bigint,actor FROM public.managed_transfers ORDER BY (step<>'done') DESC,(cleanup_at IS NOT NULL) DESC,started_at DESC LIMIT 50`)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Move])
}
func (n *Network) SetNode(ctx context.Context, id, status string, cents int) error {
	n.membership.RLock()
	defer n.membership.RUnlock()
	if _, e := n.peer(id); e != nil || cents < 0 || cents > 100000000 || status != "active" && status != "draining" {
		return ErrNode
	}
	c, e := pgx.Connect(ctx, n.provision.String())
	if e != nil {
		return e
	}
	defer c.Close(context.Background())
	tag, e := c.Exec(ctx, "UPDATE public.managed_nodes SET status=$2,monthly_cents=$3 WHERE id=$1", id, status, cents)
	if e != nil || tag.RowsAffected() != 1 {
		return ErrNode
	}
	return nil
}
func (n *Network) ScheduleMove(ctx context.Context, m Move) error {
	n.membership.RLock()
	defer n.membership.RUnlock()
	if !n.FleetEnabled() || m.Actor < 1 {
		return ErrNode
	}
	c, e := pgx.Connect(ctx, n.provision.String())
	if e != nil {
		return e
	}
	defer c.Close(context.Background())
	if m.ID == "" {
		if m.Cancelled {
			return ErrDomain
		}
		if d, e := Domain(m.Domain); e != nil || d != m.Domain || m.Source == m.Target || !n.gateway.Has(m.Source) || !n.gateway.Has(m.Target) {
			return ErrDomain
		}
		if !lockArchiveDomain(ctx, c, m.Domain) {
			return ErrNode
		}
		if _, e = n.checkMove(ctx, m); e != nil {
			return e
		}
		m.ID = rand.Text()
		m.Step = "check"
		_, e = c.Exec(ctx, `INSERT INTO public.managed_transfers(id,domain,source,target,actor,step) VALUES($1,$2,$3,$4,$5,'check')`, m.ID, m.Domain, m.Source, m.Target, m.Actor)
	} else {
		e = c.QueryRow(ctx, `UPDATE public.managed_transfers SET paused=false,cancelled=cancelled OR $2 WHERE id=$1 AND paused AND step<>'done' AND (NOT $2 OR step IN ('check','freeze','copy','seal')) RETURNING domain,source,target,step,cancelled`, m.ID, m.Cancelled).Scan(&m.Domain, &m.Source, &m.Target, &m.Step, &m.Cancelled)
	}
	if e != nil {
		return e
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.life.Err() != nil {
		return ErrNode
	}
	n.tasks.Go(func() { n.runMove(m) })
	return nil
}
func (n *Network) runMove(m Move) {
	ctx, cancel := context.WithTimeout(n.life, 60*time.Minute)
	defer cancel()
	n.Record(m.Domain, m.Actor, "Trasferimento", m.Source+" → "+m.Target)
	e := n.advance(ctx, m)
	if e != nil {
		ctx, stop := context.WithTimeout(context.Background(), 8*time.Second)
		defer stop()
		if c, err := pgx.Connect(ctx, n.provision.String()); err == nil {
			defer c.Close(context.Background())
			_, _ = c.Exec(ctx, `UPDATE public.managed_transfers SET paused=true,updated_at=now() WHERE id=$1 AND step<>'done'`, m.ID)
		}
		n.Record(m.Domain, m.Actor, "Trasferimento sospeso", m.ID)
	} else if m.Cancelled {
		n.Record(m.Domain, m.Actor, "Trasferimento annullato", m.ID)
		select {
		case n.cleanupWake <- struct{}{}:
		default:
		}
	} else {
		n.Record(m.Domain, m.Actor, "Trasferimento completato", m.ID)
	}
}

func (n *Network) advance(ctx context.Context, m Move) error {
	if m.Cancelled {
		return n.undoMove(ctx, m)
	}
	a, e := n.peer(m.Source)
	if e != nil {
		return e
	}
	b, e := n.peer(m.Target)
	if e != nil {
		return e
	}
	q := Command{Domain: m.Domain, Actor: m.Actor, Operation: m.ID}
	call := func(node Remote, action string) (Reply, error) {
		cmd := q
		cmd.Action = action
		return node.Call(ctx, cmd, nil, nil)
	}
	for m.Step != "done" {
		next := ""
		switch m.Step {
		case "check":
			m.EstimateMiB, e = n.checkMove(ctx, m)
			next = "freeze"
		case "freeze":
			_, e = call(a, "freeze")
			next = "copy"
		case "copy":
			state, err := call(b, "state")
			if err != nil {
				return err
			}
			if state.Hold != m.ID {
				e = n.copyTo(ctx, a, b, q)
			}
			next = "seal"
		case "seal":
			state, err := call(b, "state")
			if err != nil || state.Hold != m.ID {
				return ErrNode
			}
			_, e = call(a, "seal")
			next = "route"
		case "route":
			e = n.gateway.Switch(ctx, m.Domain, m.Source, m.Target)
			next = "activate"
		case "activate":
			state, err := call(b, "state")
			if err != nil {
				return err
			}
			if state.Hold == m.ID {
				// Even on resume, confirm the source exclusion before authorizing an import.
				proof, err := call(a, "sealed")
				if err != nil || !proof.Sealed {
					return ErrDomain
				}
				_, e = call(b, "activate-stage")
			} else if !state.Active {
				_, e = call(b, "recover-release")
			}
			next = "verify"
		case "verify":
			state, err := call(b, "state")
			if err != nil || !state.Active {
				return ErrNode
			}
			old, err := call(a, "state")
			if err != nil || old.Hold != m.ID || old.Active {
				return ErrNode
			}
			c, e := pgx.Connect(ctx, n.provision.String())
			if e != nil {
				return e
			}
			_, e = c.Exec(ctx, `INSERT INTO public.managed_placements(domain,node_id) VALUES($1,$2) ON CONFLICT(domain) DO UPDATE SET node_id=excluded.node_id,attempt=''`, m.Domain, m.Target)
			c.Close(context.Background())
			if e != nil {
				return e
			}
			next = "retain"
		case "retain":
			state, err := call(b, "state")
			if err != nil || !state.Active {
				return ErrNode
			}
			_, e = call(a, "retain")
			if e == nil {
				// Refresh the inventory before publishing completion. A failed
				// observation must not undo an already completed transfer.
				for _, peer := range []Remote{a, b} {
					if peer.Alias != "" {
						probe, cancel := context.WithTimeout(ctx, 5*time.Second)
						_ = n.probe(probe, peer)
						cancel()
					}
				}
			}
			next = "done"
		default:
			return ErrNode
		}
		if e != nil {
			return e
		}
		c, err := pgx.Connect(ctx, n.provision.String())
		if err != nil {
			return err
		}
		tag, err := c.Exec(ctx, `UPDATE public.managed_transfers SET step=$1,updated_at=now(),estimate_mib=greatest(estimate_mib,$4) WHERE id=$2 AND step=$3 AND NOT paused`, next, m.ID, m.Step, m.EstimateMiB)
		c.Close(context.Background())
		if err != nil || tag.RowsAffected() != 1 {
			return ErrNode
		}
		m.Step = next
	}
	return nil
}

func (n *Network) copyTo(ctx context.Context, a, b Remote, q Command) error {
	f, e := os.CreateTemp(n.root, ".relay-")
	if e != nil {
		return e
	}
	defer f.Close()
	if e = os.Remove(f.Name()); e != nil {
		return e
	}
	q.Action = "export"
	res, e := a.Call(ctx, q, nil, f)
	if e != nil {
		return e
	}
	if res.Ticket.Domain != q.Domain || res.Ticket.Operation != q.Operation {
		return ErrNode
	}
	if _, e = f.Seek(0, 0); e != nil {
		return e
	}
	info, e := f.Stat()
	if e != nil {
		return e
	}
	c, e := pgx.Connect(ctx, n.provision.String())
	if e != nil {
		return e
	}
	tag, e := c.Exec(ctx, `UPDATE public.managed_transfers SET archive_bytes=$1 WHERE id=$2 AND step='copy' AND NOT paused`, info.Size(), q.Operation)
	c.Close(context.Background())
	if e != nil || tag.RowsAffected() != 1 {
		return ErrNode
	}
	q.Action = "stage"
	q.Ticket = res.Ticket
	_, e = b.Call(ctx, q, f, nil)
	return e
}

func (n LocalNode) checkCapacity(ctx context.Context, domain string) error {
	if d, e := Domain(domain); e != nil || d != domain || n.reserved(d) {
		return ErrDomain
	}
	key := rand.Text()
	if e := n.reserve(domain, 1, key); e != nil {
		return e
	}
	n.mu.Lock()
	delete(n.provisions, key)
	n.mu.Unlock()
	return nil
}

func (n *Network) Choose(ctx context.Context, domain, want string, modules []string) (string, error) {
	nodes, e := n.Nodes(ctx)
	if e != nil {
		return "", e
	}
	best := ""
	score := 1e10
	for _, node := range nodes {
		if slices.Contains(node.Domains, domain) {
			return "", ErrTaken
		}
		if node.Status != "active" || !node.Online || want != "auto" && want != node.ID || !n.gateway.Has(node.ID) {
			continue
		}
		peer, e := n.peer(node.ID)
		if e != nil {
			continue
		}
		r, e := peer.Call(ctx, Command{Action: "capacity", Domain: domain, Store: Store{Modules: modules}}, nil, nil)
		if e != nil || r.Release != n.release {
			continue
		}
		current := float64(len(r.Stores)+1) / float64(max(1, r.MaxShops))
		if current < score {
			score = current
			best = node.ID
		}
	}
	if best == "" {
		return "", ErrCapacity
	}
	return best, nil
}

func (n *Network) Place(ctx context.Context, s Store, want string, assistance *Assistance, actor int64) (ProvisionResult, error) {
	n.membership.RLock()
	defer n.membership.RUnlock()
	var result ProvisionResult
	d, e := Domain(s.Domain)
	if !n.FleetEnabled() || e != nil || n.reserved(d) {
		return result, ErrDomain
	}
	if s.Contract.Subscription == nil && hasBundle(s.Modules) {
		return result, ErrPlanMinimum
	}
	s.Domain = d
	if want == "" {
		want = "auto"
	}
	c, e := pgx.Connect(ctx, n.provision.String())
	if e != nil {
		return result, e
	}
	defer c.Close(context.Background())
	if !lockArchiveDomain(ctx, c, d) {
		return result, ErrTaken
	}
	var locked bool
	if e = c.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended('placement:'||$1,0))`, d).Scan(&locked); e != nil || !locked {
		return result, ErrTaken
	}
	for _, remote := range append(slices.Collect(maps.Values(n.activePeers())), Remote{Socket: filepath.Join(n.root, "control.sock")}) {
		state, e := remote.Call(ctx, Command{Action: "state", Domain: d}, nil, nil)
		if e != nil {
			return result, ErrNode
		}
		if state.Known {
			return result, ErrTaken
		}
	}
	id, e := n.Choose(ctx, d, want, s.Modules)
	if e != nil {
		return result, e
	}

	if !n.gateway.Assigned(d, "") {
		return result, ErrTaken
	}
	if e = n.gateway.Check(ctx, d, id); e != nil {
		return result, e
	}
	node, e := n.peer(id)
	if e != nil {
		return result, e
	}
	if s.Contract.Subscription != nil && id != "local" {
		if n.remotePlansDisabled {
			return result, ErrNode
		}
		state, err := node.Call(ctx, Command{Action: "state", Domain: d}, nil, nil)
		if err != nil || state.PlanProtocol != planProtocol || state.Known {
			return result, ErrNode
		}
	}
	s.placementAttempt = rand.Text()
	_, e = c.Exec(ctx, "INSERT INTO public.managed_placements(domain,node_id,attempt) VALUES($1,$2,$3)", d, id, s.placementAttempt)
	if e != nil {
		return result, ErrTaken
	}
	completed := false
	defer func() {
		if !completed {
			repair, stop := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
			defer stop()
			if err := n.reconcilePlacement(repair, c, d); err != nil {
				n.Record(d, actor, "Assegnazione da verificare", id)
			}
		}
	}()
	var res Reply
	if s.Contract.Subscription != nil && id != "local" {
		s.Contract.Operation = rand.Text()
		res, e = node.Call(ctx, Command{Action: "plan-create", Operation: s.placementAttempt, PlanRelease: n.release, Store: s, Actor: actor, Assistance: assistance}, nil, nil)
		if e != nil {
			read, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			state, readErr := node.Call(read, Command{Action: "inspect", Domain: d}, nil, nil)
			if readErr != nil || state.PlanProtocol != planProtocol || state.Created.Domain != d || state.Created.Contract.Operation != s.Contract.Operation {
				return result, ErrNode
			}
			// The node committed the creation. Finish routing even if the
			// original request expired, without replaying it or returning a code.
			ctx = read
			res = Reply{Created: state.Created}
			e = nil
			result.Invitation = "Negozio registrato. Genera un nuovo accesso dalla scheda del negozio."
		}
		if res.Created.Contract.Operation != s.Contract.Operation {
			return result, ErrNode
		}
	} else if s.Contract.Subscription != nil {
		res.Created, res.Code, e = n.Create(ctx, s, assistance)
	} else {
		res, e = node.Call(ctx, Command{Action: "create", Operation: s.placementAttempt, Store: s, Assistance: assistance, Actor: actor}, nil, nil)
	}
	if e != nil {
		return result, e
	}
	if e = n.gateway.Switch(ctx, d, "", id); e != nil {
		return result, e
	}
	completed = true
	res.Created.NodeID = id
	result.Store = &res.Created
	result.State = "completed"
	n.Record(d, actor, "Negozio assegnato", id)
	if res.Code == "" && result.Invitation != "" {
		return result, nil
	}
	if assistance != nil {
		result.InitialPassword = res.Code
	} else if s.SendInvite {
		result.Invitation = n.deliverInvitation(res.Created, res.Code, false, actor)
	} else {
		result.Code = res.Code
	}
	return result, nil
}

func (n *Network) NodeUpdate(ctx context.Context, id string, p *releaseagent.Proposal) (*releaseagent.Proposal, error) {
	n.membership.RLock()
	defer n.membership.RUnlock()
	peer, ok := n.activePeers()[id]
	if !ok || p != nil && !p.Valid() {
		return nil, ErrNode
	}
	var busy bool
	if e := n.registry.QueryRow(ctx, `SELECT EXISTS(SELECT FROM public.managed_transfers WHERE step<>'done' AND (source=$1 OR target=$1))`, id).Scan(&busy); e != nil || busy {
		return nil, ErrNode
	}
	res, e := peer.Call(ctx, Command{Action: "update", Approval: p}, nil, nil)
	return res.Approval, e
}
