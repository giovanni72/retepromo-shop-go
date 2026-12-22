package shops

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"app/internal/mediaquota"
	"github.com/jackc/pgx/v5"
)

var ErrLimitsPending = errors.New("Contratto registrato. Riallineamento automatico delle quote in attesa. Aggiorna la scheda prima di altre modifiche.")
var ErrResourceLimit = errors.New("consumi o limiti locali non verificabili. Riprova dopo aver verificato il negozio")
var ErrExcess = errors.New("la nuova quota è inferiore al consumo")

type ResourceUsage struct {
	Recovery   *PlanRecovery `json:"recovery,omitempty"`
	Measured   time.Time     `json:"measured"`
	Version    int64         `json:"version"`
	Products   int64         `json:"products"`
	Admins     int64         `json:"admins"`
	Reserved   bool          `json:"reserved"`
	MediaBytes *int64        `json:"mediaBytes"`
}

func limitFor(c Contract, resource string) PlanLimit {
	if c.Subscription != nil {
		return c.Subscription.Quote.Limits[resource]
	}
	if resource == "mediaMiB" && c.QuotaMiB > 0 {
		return PlanLimit{Value: &c.QuotaMiB, Blocking: true, WarningPercent: 90}
	}
	return PlanLimit{}
}

func checkReduction(previous, next Contract, resource, label string, used int64) error {
	old, limit := limitFor(previous, resource), limitFor(next, resource)
	if !limit.Blocking || limit.Value == nil || *limit.Value >= used {
		return nil
	}
	if old.Blocking && old.Value != nil && *old.Value <= *limit.Value {
		return nil
	}
	return fmt.Errorf("%w per %s (%d su %d). Rinvia il cambio o conferma il blocco dei soli incrementi", ErrExcess, label, used, *limit.Value)
}

// Counters are created only in managed shops. Hold both tables while taking the
// initial snapshot so that a concurrent write cannot escape the trigger.
func (n *Network) initResourceLimits(ctx context.Context, s Store) error {
	conn, err := pgx.Connect(ctx, n.environment(s).String("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM shop_resource_limits").Scan(&count); err != nil {
			return err
		}
		if count != 2 {
			if _, err := tx.Exec(ctx, `LOCK TABLE users,catalog_products IN SHARE ROW EXCLUSIVE MODE;
    INSERT INTO shop_resource_limits(resource,version,used,blocking,warning_percent) VALUES
     ('admins',0,(SELECT count(*) FROM users WHERE is_admin AND admin_active),false,90),
     ('products',0,(SELECT count(*) FROM catalog_products),false,90)
    ON CONFLICT(resource) DO UPDATE SET used=excluded.used`); err != nil {
				return err
			}
		}
		return writeLimits(ctx, tx, s.Contract)
	})
}

func writeLimits(ctx context.Context, tx pgx.Tx, c Contract) error {
	for _, resource := range []string{"admins", "products"} {
		l := limitFor(c, resource)
		tag, err := tx.Exec(ctx, `UPDATE shop_resource_limits SET version=$1,capacity=$2,blocking=$3,warning_percent=$4 WHERE resource=$5`, c.Version, l.Value, l.Blocking, l.WarningPercent, resource)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrResourceLimit
		}
	}
	return nil
}

func readUsage(ctx context.Context, conn *pgx.Conn, version int64) (ResourceUsage, error) {
	var usage ResourceUsage
	err := conn.QueryRow(ctx, `SELECT a.version,a.used,p.used,
   a.used=0 AND EXISTS(SELECT FROM admin_setup WHERE NOT completed AND expires_at>clock_timestamp() AT TIME ZONE 'UTC')
   FROM shop_resource_limits a JOIN shop_resource_limits p ON p.version=a.version
   WHERE a.resource='admins' AND p.resource='products' AND a.version=$1`, version).Scan(&usage.Version, &usage.Admins, &usage.Products, &usage.Reserved)
	if err != nil {
		return ResourceUsage{}, ErrResourceLimit
	}
	if usage.Reserved {
		usage.Admins++
	}
	usage.Measured = time.Now().UTC()
	return usage, nil
}

func (n *Network) ResourceUsage(ctx context.Context, domain, ref string) (ResourceUsage, error) {
	s, ok := n.contractSnapshot(domain, ref)
	if !ok {
		return ResourceUsage{}, ErrDomain
	}
	conn, err := pgx.Connect(ctx, n.environment(s).String("DATABASE_URL"))
	if err != nil {
		return ResourceUsage{}, ErrResourceLimit
	}
	defer conn.Close(context.Background())
	u, err := readUsage(ctx, conn, s.Contract.Version)
	if err != nil {
		return ResourceUsage{}, err
	}
	var recovery PlanRecovery
	err = n.registry.QueryRow(ctx, `SELECT id,target,step FROM public.managed_plan_changes WHERE shop_id=$1 AND ((version=$2 AND revision=$3 AND step IN ('requested','prepared')) OR (version=$2::bigint-1 AND step='registered'))`, s.ID, s.Contract.Version, s.Revision).Scan(&recovery.ID, &recovery.Target, &recovery.Step)
	if err == nil {
		u.Recovery = &recovery
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return ResourceUsage{}, ErrResourceLimit
	}
	root := filepath.Join(n.root, s.ID, "media")
	lock, e := mediaquota.Lock(ctx, root)
	if e == nil {
		defer lock.Close()
		if used, e := mediaquota.Recount(ctx, root); e == nil {
			u.MediaBytes = &used
		}
	}
	if !n.sameContractSnapshot(s) {
		return ResourceUsage{}, ErrDomain
	}
	return u, nil
}

func (n *Network) repairContractLimits(ctx context.Context, s Store) error {
	if err := n.initResourceLimits(ctx, s); err != nil {
		return ErrLimitsPending
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	current := n.stores[s.Domain]
	if current.ID != s.ID || current.Contract.Operation != s.Contract.Operation {
		return ErrDomain
	}
	current.limitsPending = false
	n.stores[s.Domain] = current
	return nil
}

// Check reductions before taking the storefront offline. The locked checks
// in persistContract remain authoritative if usage changes during the drain.
func (n *Network) preflightChange(ctx context.Context, s, next Store, confirm bool) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := n.checkWork(ctx, s, difference(effectiveModules(s), effectiveModules(next))); err != nil {
		return err
	}
	if confirm {
		return nil
	}
	conn, err := pgx.Connect(ctx, n.environment(s).String("DATABASE_URL"))
	if err != nil {
		return ErrResourceLimit
	}
	defer conn.Close(context.Background())
	u, err := readUsage(ctx, conn, s.Contract.Version)
	if err != nil {
		return err
	}
	if err = checkReduction(s.Contract, next.Contract, "admins", "amministratori", u.Admins); err != nil {
		return err
	}
	if err = checkReduction(s.Contract, next.Contract, "products", "prodotti", u.Products); err != nil {
		return err
	}
	if next.Contract.QuotaMiB > 0 && (s.Contract.QuotaMiB == 0 || next.Contract.QuotaMiB < s.Contract.QuotaMiB) {
		root := filepath.Join(n.root, s.ID, "media")
		lock, e := mediaquota.Lock(ctx, root)
		if e != nil {
			return e
		}
		defer lock.Close()
		used, e := mediaquota.Recount(ctx, root)
		if e != nil {
			return mediaquota.ErrPolicy
		}
		return checkReduction(s.Contract, next.Contract, "mediaMiB", "media (MiB)", (used+mediaquota.MiB-1)/mediaquota.MiB)
	}
	return nil
}

// Keep the counter locks through the registry update. Imports can already own
// the media lock, so never wait for a counter while holding that lock.
func (n *Network) prepareLimits(ctx context.Context, s Store, c Contract, confirm bool) (pgx.Tx, error) {
	conn, err := pgx.Connect(ctx, n.environment(s).String("DATABASE_URL"))
	if err != nil {
		return nil, ErrResourceLimit
	}
	ok := false
	defer func() {
		if !ok {
			conn.Close(context.Background())
		}
	}()
	tx, err := conn.Begin(ctx)
	if err != nil {
		return nil, ErrResourceLimit
	}
	if _, err = tx.Exec(ctx, `SELECT resource FROM shop_resource_limits ORDER BY resource FOR UPDATE NOWAIT`); err != nil {
		return nil, ErrResourceLimit
	}
	usage, err := readUsage(ctx, conn, s.Contract.Version)
	if err != nil {
		return nil, err
	}
	if !confirm {
		if err = checkReduction(s.Contract, c, "admins", "amministratori", usage.Admins); err != nil {
			return nil, err
		}
		if err = checkReduction(s.Contract, c, "products", "prodotti", usage.Products); err != nil {
			return nil, err
		}
	}
	if err = writeLimits(ctx, tx, c); err != nil {
		return nil, ErrResourceLimit
	}
	ok = true
	return tx, nil
}
