package shops

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
)

// Check twice: before reserving a transfer and again when the worker starts.
func (n *Network) checkMove(ctx context.Context, m Move) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var ok bool
	if err := n.registry.QueryRow(ctx, "SELECT status='active' FROM public.managed_nodes WHERE id=$1", m.Target).Scan(&ok); err != nil || !ok {
		return 0, ErrCapacity
	}
	if !n.gateway.Assigned(m.Domain, m.Source) {
		return 0, ErrDomain
	}
	var conflict bool
	if err := n.registry.QueryRow(ctx, "SELECT EXISTS(SELECT FROM public.managed_placements WHERE domain=$1 AND node_id<>$2)", m.Domain, m.Source).Scan(&conflict); err != nil || conflict {
		return 0, ErrDomain
	}
	if err := n.gateway.Check(ctx, m.Domain, m.Target); err != nil {
		return 0, err
	}
	a, err := n.peer(m.Source)
	if err != nil {
		return 0, err
	}
	b, err := n.peer(m.Target)
	if err != nil {
		return 0, err
	}
	src, err := a.Call(ctx, Command{Action: "inspect", Domain: m.Domain}, nil, nil)
	if err != nil {
		return 0, err
	}
	dest, err := b.Call(ctx, Command{Action: "capacity", Domain: m.Domain, Store: Store{Modules: src.Created.Modules}}, nil, nil)
	if err != nil || !compatibleMove(n.release, src, dest) || (src.Created.Contract.Subscription != nil || src.Created.Contract.Pending != nil) && (n.remotePlansDisabled || src.PlanProtocol != planProtocol || dest.PlanProtocol != planProtocol) {
		return 0, ErrCapacity
	}
	return int64(src.SizeMiB), nil
}

func (n *Network) undoMove(ctx context.Context, m Move) error {
	c, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	if !lockArchiveDomain(ctx, c, m.Domain) {
		return ErrNode
	}
	if m.Step != "check" {
		if !n.gateway.Assigned(m.Domain, m.Source) {
			return ErrDomain
		}
		send := func(id, action string) (Reply, error) {
			node, e := n.peer(id)
			if e != nil {
				return Reply{}, e
			}
			return node.Call(ctx, Command{Action: action, Domain: m.Domain, Operation: m.ID, Actor: m.Actor}, nil, nil)
		}
		state, e := send(m.Source, "fence-move")
		if e != nil {
			return e
		}
		if state.Sealed {
			// A lost seal reply must only allow forward recovery.
			_, _ = c.Exec(ctx, "UPDATE public.managed_transfers SET cancelled=false WHERE id=$1 AND step='seal'", m.ID)
			return ErrDomain
		}
		if state.Hold == m.ID {
			if _, e = send(m.Source, "release"); e != nil {
				return e
			}
		} else if !state.Active {
			if _, e = send(m.Source, "recover-release"); e != nil {
				return e
			}
		}
		state, e = send(m.Source, "state")
		if e != nil || !state.Active || state.Hold != "" {
			return ErrNode
		}
	}
	tag, err := c.Exec(ctx, "UPDATE public.managed_transfers SET step='done',updated_at=now(),cleanup_at=CASE WHEN step IN ('copy','seal') THEN now() END WHERE id=$1 AND cancelled AND step=$2 AND NOT paused", m.ID, m.Step)
	if err != nil || tag.RowsAffected() != 1 {
		return ErrNode
	}
	return nil
}

// Only the coordinator writes cleanup_at. Claim each attempt before making a
// bounded RPC so a crash, lost acknowledgement or offline peer leaves a retry.
func (n *Network) retryMoveCleanup() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if err := n.processMoveCleanup(); err != nil && n.life.Err() == nil {
			slog.Warn("Registro pulizia trasferimenti non disponibile")
		}
		select {
		case <-n.life.Done():
			return
		case <-ticker.C:
		case <-n.cleanupWake:
		}
	}
}

func (n *Network) processMoveCleanup() error {
	ctx, cancel := context.WithTimeout(n.life, 30*time.Second)
	defer cancel()
	c, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	for i := 0; i < 20; i++ {
		var m Move
		err = c.QueryRow(ctx, `UPDATE managed_transfers SET cleanup_at=now()+interval '1 minute'
 WHERE id=(SELECT id FROM managed_transfers WHERE cleanup_at<=now() AND step='done' AND cancelled ORDER BY cleanup_at LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING id,domain,target,actor`).Scan(&m.ID, &m.Domain, &m.Target, &m.Actor)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		peer, err := n.peer(m.Target)
		if err != nil {
			continue
		}
		attempt, stop := context.WithTimeout(ctx, 10*time.Second)
		_, err = peer.Call(attempt, Command{Action: "discard-stage", Operation: m.ID, Domain: m.Domain, Actor: m.Actor}, nil, nil)
		stop()
		if err != nil {
			slog.Warn("Pulizia copia provvisoria rinviata", "nodo", m.Target, "operazione", m.ID)
			continue
		}
		if _, err = c.Exec(ctx, "UPDATE managed_transfers SET cleanup_at=NULL WHERE id=$1", m.ID); err != nil {
			return err
		}
		n.Record(m.Domain, m.Actor, "Copia provvisoria rimossa", m.Target)
	}
	return nil
}

// Domain locks also serialize delayed freeze, seal and stage requests.
func (n LocalNode) fenceMove(ctx context.Context, q Command) (Reply, error) {
	if !operationID.MatchString(q.Operation) {
		return Reply{}, ErrDomain
	}
	defer n.lockDomain(q.Domain)()
	n.mu.RLock()
	s, known := n.stores[q.Domain]
	active := n.sites[q.Domain] != nil
	n.mu.RUnlock()
	if !known || s.Removal != "" || s.hold != "" && s.hold != q.Operation {
		return Reply{}, ErrDomain
	}
	// Do not discard the staged copy on the strength of the in-memory hold alone.
	var sealed, matched bool
	if err := n.registry.QueryRow(ctx, `SELECT coalesce(o.sealed,false),
 (s.hold=$4 AND s.assignment_generation=$5 AND
 ((s.hold='' AND (o.operation IS NULL OR o.finished_at IS NOT NULL))
 OR (s.hold=$1 AND o.actor>0 AND o.generation=$5 AND o.finished_at IS NULL)))
 FROM managed_shops s LEFT JOIN managed_operations o ON o.operation=$1 AND o.shop_id=s.id
 WHERE s.domain=$2 AND s.id=$3 AND s.node_id='local' AND s.removal=''`, q.Operation, q.Domain, s.ID, s.hold, s.Generation).Scan(&sealed, &matched); err != nil || !matched {
		return Reply{}, ErrDomain
	}
	if sealed {
		return Reply{Sealed: true}, nil
	}
	if _, err := n.registry.Exec(ctx, "INSERT INTO public.managed_aborted_operations(operation,domain) VALUES($1,$2) ON CONFLICT DO NOTHING", q.Operation, q.Domain); err != nil {
		return Reply{}, err
	}
	return Reply{Hold: s.hold, Active: active}, nil
}

func (n LocalNode) recoverRelease(ctx context.Context, q Command) error {
	n.mu.RLock()
	s, known := n.stores[q.Domain]
	n.mu.RUnlock()
	if !known || s.hold != "" || s.Removal != "" || s.Database.ManualOnly || s.Database.Next != "" || s.Database.Backup != "" || !operationID.MatchString(q.Operation) {
		return ErrDomain
	}
	var ok bool
	if err := n.registry.QueryRow(ctx, "SELECT EXISTS(SELECT FROM public.managed_operations WHERE operation=$1 AND shop_id=$2 AND generation=$3 AND NOT sealed AND finished_at IS NOT NULL)", q.Operation, s.ID, s.Generation-1).Scan(&ok); err != nil || !ok {
		return ErrDomain
	}
	return n.restart(ctx, q.Domain, s.Reference, false)
}

func (n LocalNode) discardStage(ctx context.Context, q Command) error {
	if !operationID.MatchString(q.Operation) {
		return ErrDomain
	}
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(q.Domain)()
	n.mu.RLock()
	s, known := n.stores[q.Domain]
	live := n.sites[q.Domain] != nil
	n.mu.RUnlock()
	if live || known && (s.hold != q.Operation || !identifier.MatchString(s.ID) || s.Removal != "") {
		return ErrDomain
	}
	c, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	var locked bool
	if err = c.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended('shop:'||$1,0))", q.Domain).Scan(&locked); err != nil || !locked {
		return ErrDomain
	}
	if _, err = c.Exec(ctx, "INSERT INTO public.managed_aborted_operations(operation,domain) VALUES($1,$2) ON CONFLICT DO NOTHING", q.Operation, q.Domain); err != nil {
		return err
	}
	var present bool
	if err = c.QueryRow(ctx, "SELECT EXISTS(SELECT FROM managed_shops WHERE domain=$1)", q.Domain).Scan(&present); err != nil {
		return err
	}
	if present {
		// Only imported, never activated copies have an open operation with actor zero.
		var safe bool
		if !known || c.QueryRow(ctx, `SELECT EXISTS(SELECT FROM managed_operations o JOIN managed_shops s ON s.id=o.shop_id AND s.hold=o.operation
 WHERE s.domain=$1 AND s.id=$2 AND o.operation=$3 AND o.actor=0 AND NOT o.sealed AND o.finished_at IS NULL AND s.removal=''
 AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname=s.id AND (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication))
 AND NOT EXISTS(SELECT FROM pg_database WHERE datname=s.id AND pg_get_userbyid(datdba)<>s.id))`, q.Domain, s.ID, q.Operation).Scan(&safe) != nil || !safe {
			return ErrDomain
		}
		if err = finishRemoval(ctx, c, s, filepath.Join(n.root, s.ID)); err != nil {
			return err
		}
	}
	if _, err = c.Exec(ctx, "UPDATE managed_operations SET finished_at=now() WHERE operation=$1 AND actor=0 AND NOT sealed AND finished_at IS NULL", q.Operation); err != nil {
		return err
	}
	n.mu.Lock()
	delete(n.stores, q.Domain)
	delete(n.retries, q.Domain)
	n.mu.Unlock()
	return nil
}
