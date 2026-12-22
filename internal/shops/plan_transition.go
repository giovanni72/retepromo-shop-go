package shops

import (
	"context"
	"errors"
	"slices"
	"time"

	"app/internal/shopmodules"
	"github.com/jackc/pgx/v5"
)

var ErrPlanRuntime = errors.New("Da riallineare. Verifica pacchetti, versioni e processi dei moduli, poi riprendi il cambio dal contratto")

type planTransition struct {
	change    *ContractChange
	id        int64
	target    Contract
	actor     int64
	action    string
	confirm   bool
	committed bool
}

type PlanRecovery struct {
	ID     int64    `json:"id"`
	Target Contract `json:"target"`
	Step   string   `json:"step"`
}

func difference(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(id string) bool { return slices.Contains(b, id) })
}

// Keep commercial entitlements in the registry. Only effective capabilities
// reach the web, management and queue processes.
func effectiveModules(s Store) []string {
	if sub := s.Contract.Subscription; sub != nil {
		if on, set := sub.Quote.Features[KoalaImport]; set && !on {
			return difference(s.Modules, []string{shopmodules.Koala})
		}
	}
	return s.Modules
}

func verifiedRuntime(ctx context.Context, site *Instance, s Store, running bool) bool {
	if site == nil || site.Available != nil && !site.Available() || s.StripeUnavailable || s.PayPalUnavailable {
		return false
	}
	expected := slices.DeleteFunc(slices.Clone(effectiveModules(s)), func(id string) bool {
		return id == shopmodules.Stripe && !s.StripeConfigured || id == shopmodules.PayPal && !s.PayPalConfigured
	})
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return site.Matches != nil && site.Matches(ctx, expected, running)
}

func (n *Network) checkPackages(ctx context.Context, s Store) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var entries []shopmodules.Entry
	for _, id := range effectiveModules(s) {
		switch id {
		case shopmodules.Stripe:
			if !n.StripeAvailable() {
				return ErrStripe
			}
			continue
		case shopmodules.PayPal:
			if !n.PayPalAvailable() {
				return ErrPayPal
			}
			continue
		}
		if entries == nil {
			var err error
			entries, err = shopmodules.Load(n.moduleRoot)
			if err != nil {
				return ErrPlanRuntime
			}
		}
		i := slices.IndexFunc(entries, func(e shopmodules.Entry) bool { return e.ID == id && e.Enabled })
		if i < 0 {
			return ErrPlanRuntime
		}
		e := entries[i]
		if _, err := shopmodules.VerifyEntry(n.moduleRoot, e); err != nil {
			return ErrPlanRuntime
		}
		switch id {
		case shopmodules.Koala:
			client, err := shopmodules.NewKoalaClient(n.moduleRoot, e)
			if err != nil || client.Ready(ctx) != nil {
				return ErrPlanRuntime
			}
		case shopmodules.CentralCatalog:
			client, err := shopmodules.NewCentralClient(n.moduleRoot, e)
			if err != nil || client.Ready(ctx) != nil {
				return ErrPlanRuntime
			}
		case shopmodules.Configurator:
			client, err := shopmodules.NewConfiguratorClient(n.moduleRoot, e)
			if err != nil || client.RulesReady(ctx) != nil {
				return ErrPlanRuntime
			}
		default:
			return ErrPlanRuntime
		}
	}
	return nil
}

func checkPrintOrders(ctx context.Context, conn *pgx.Conn) error {
	var busy bool
	err := conn.QueryRow(ctx, `SELECT EXISTS(SELECT FROM draft_artworks)
 OR EXISTS(SELECT FROM print_artworks WHERE cart_id IS NOT NULL)
 OR EXISTS(SELECT FROM shop_orders o
 LEFT JOIN shop_order_statuses st ON st.id=o.display_status_id
 WHERE o.status<>'cancelled' AND coalesce(st.role,'') NOT IN ('completed','cancelled') AND
 (EXISTS(SELECT FROM print_artworks a WHERE a.order_id=o.id)
 OR EXISTS(SELECT FROM shop_order_lines l WHERE l.order_id=o.id AND l.revision=o.commercial_revision AND coalesce(l.details->>'configuration_id','')<>'')))`).Scan(&busy)
	if err != nil {
		return err
	}
	if busy {
		return ErrOrders
	}
	return nil
}

func (p *planTransition) step(ctx context.Context, conn *pgx.Conn, step string) error {
	if p.id == 0 {
		return nil
	}
	tag, err := conn.Exec(ctx, "UPDATE public.managed_plan_changes SET step=$2,updated_at=now() WHERE id=$1", p.id, step)
	if err != nil || tag.RowsAffected() != 1 {
		return ErrPlanRuntime
	}
	return nil
}

func (p *planTransition) begin(ctx context.Context, conn *pgx.Conn, s Store, change ContractChange) error {
	err := conn.QueryRow(ctx, `INSERT INTO public.managed_plan_changes(shop_id,version,revision,actor,target,request,step)
 VALUES($1,$2,$3,$4,$5,$6,'prepared')
 ON CONFLICT(shop_id,version,revision) DO UPDATE SET
 id=CASE WHEN managed_plan_changes.target=excluded.target THEN managed_plan_changes.id ELSE excluded.id END,
 actor=excluded.actor,target=excluded.target,request=excluded.request,step='prepared',updated_at=now() RETURNING id`, s.ID, s.Contract.Version, s.Revision, p.actor, p.target, change).Scan(&p.id)
	if err != nil {
		return ErrPlanRuntime
	}
	return nil
}

// The registry already advanced. Acknowledge the running version without replaying the sale.
func (n *Network) resumeRegistered(ctx context.Context, conn *pgx.Conn, s Store, change ContractChange) (bool, error) {
	var err error
	var unfinished int64
	err = conn.QueryRow(ctx, `SELECT id FROM public.managed_plan_changes WHERE shop_id=$1 AND version=$2::bigint-1 AND step='registered'`, s.ID, s.Contract.Version).Scan(&unfinished)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return true, ErrPlanRuntime
	}
	if unfinished != 0 {
		if change.Action != "retry" || change.RetryID != unfinished {
			return true, ErrPlanRuntime
		}
		if err = n.checkPackages(ctx, s); err != nil {
			return true, err
		}
		n.mu.RLock()
		site := n.sites[s.Domain]
		n.mu.RUnlock()
		if !verifiedRuntime(ctx, site, s, true) {
			n.stopStore(s.Domain)
			n.resume(s)
			n.mu.RLock()
			site = n.sites[s.Domain]
			n.mu.RUnlock()
			if !verifiedRuntime(ctx, site, s, true) {
				return true, ErrPlanRuntime
			}
		}
		transition := planTransition{id: unfinished}
		if err = transition.step(ctx, conn, "complete"); err != nil {
			return true, err
		}
		return true, nil
	}
	return false, nil
}
