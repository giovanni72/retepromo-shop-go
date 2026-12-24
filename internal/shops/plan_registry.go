package shops

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"app/internal/shopmodules"
	"github.com/jackc/pgx/v5"
)

const planSchema = `
CREATE TABLE public.managed_plans (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 code text UNIQUE NOT NULL, version bigint NOT NULL DEFAULT 1,
 published bigint NOT NULL DEFAULT 0, draft jsonb,
 archived boolean NOT NULL DEFAULT false,
 changed_by bigint NOT NULL, changed_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE public.managed_plan_revisions (
 plan_id bigint NOT NULL REFERENCES public.managed_plans(id),
 revision bigint NOT NULL, terms jsonb NOT NULL,
 visible boolean NOT NULL, position integer NOT NULL,
 published_by bigint NOT NULL, published_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(plan_id,revision));
CREATE TABLE public.managed_plan_settings (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 minimum_cents bigint NOT NULL DEFAULT 19900 CHECK(minimum_cents BETWEEN 19900 AND 750599937895082),
 default_plan bigint REFERENCES public.managed_plans(id),
 version bigint NOT NULL DEFAULT 1, changed_by bigint, changed_at timestamptz);
INSERT INTO public.managed_plan_settings DEFAULT VALUES;`

var ErrPlanConflict = errors.New("piano modificato o non disponibile, ricarica il listino")

type PlanDraft struct {
	Terms    PlanTerms `json:"terms"`
	Visible  bool      `json:"visible"`
	Position int       `json:"position"`
}

type SubscriptionPlan struct {
	Current   *PlanDraft `json:"current"`
	ID        int64      `json:"id"`
	Code      string     `json:"code"`
	Version   int64      `json:"version"`
	Published int64      `json:"published"`
	Draft     *PlanDraft `json:"draft"`
	Archived  bool       `json:"archived"`
	ChangedBy int64      `json:"changedBy"`
	ChangedAt time.Time  `json:"changedAt"`
}

type PlanRevision struct {
	Stores      int64     `json:"stores"`
	PlanID      int64     `json:"planId"`
	Revision    int64     `json:"revision"`
	Terms       PlanTerms `json:"terms"`
	Visible     bool      `json:"visible"`
	Position    int       `json:"position"`
	PublishedBy int64     `json:"publishedBy"`
	PublishedAt time.Time `json:"publishedAt"`
}

// Apply only to freshly decoded registry data. Older editors persisted the
// central source even when excluded. Keep history and incoming validation intact.
func (p PlanTerms) dropLegacySource() {
	delete(p.Modules, shopmodules.Koala)
	delete(p.Modules, shopmodules.Suppliers)
	delete(p.Features, "koalaImport")
}

func (n *Network) Plans(ctx context.Context) ([]SubscriptionPlan, error) {
	rows, err := n.registry.Query(ctx, `SELECT CASE WHEN r.plan_id IS NOT NULL THEN jsonb_build_object('terms',r.terms,'visible',r.visible,'position',r.position) END,
 p.id,p.code,p.version,p.published,p.draft,p.archived,p.changed_by,p.changed_at
 FROM public.managed_plans p LEFT JOIN public.managed_plan_revisions r ON r.plan_id=p.id AND r.revision=p.published
 ORDER BY p.archived,coalesce(r.position,(p.draft->>'position')::integer),p.code`)
	if err != nil {
		return nil, err
	}
	plans, err := pgx.CollectRows(rows, pgx.RowToStructByPos[SubscriptionPlan])
	for _, plan := range plans {
		if plan.Current != nil {
			plan.Current.Terms.dropLegacySource()
		}
		if plan.Draft != nil {
			plan.Draft.Terms.dropLegacySource()
		}
	}
	return plans, err
}

func (n *Network) PlanHistory(ctx context.Context, id int64) ([]PlanRevision, error) {
	rows, err := n.registry.Query(ctx, `SELECT (SELECT count(*) FROM public.managed_shops s WHERE s.removal='' AND s.hold='' AND s.contract#>>'{subscription,offer,planId}'=r.plan_id::text AND s.contract#>>'{subscription,offer,revision}'=r.revision::text),plan_id,revision,terms,visible,position,published_by,published_at FROM public.managed_plan_revisions r WHERE plan_id=$1 ORDER BY revision DESC`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PlanRevision])
}

func (n *Network) SavePlanDraft(ctx context.Context, code string, version int64, d PlanDraft, actor int64) (int64, error) {
	if !planKey.MatchString(code) || actor <= 0 || version < 0 || d.Position < 0 || d.Position > 2147483647 {
		return 0, ErrPlan
	}
	if err := d.Terms.validate(); err != nil {
		return 0, err
	}
	var id int64
	err := n.planTransaction(ctx, "plans.draft", func(tx pgx.Tx) error {
		if version == 0 {
			return tx.QueryRow(ctx, `INSERT INTO public.managed_plans(code,draft,changed_by) VALUES($1,$2,$3) ON CONFLICT(code) DO NOTHING RETURNING id`, code, d, actor).Scan(&id)
		}
		return tx.QueryRow(ctx, `UPDATE public.managed_plans SET draft=$2,changed_by=$3,version=version+1,changed_at=now() WHERE code=$1 AND version=$4 AND NOT archived RETURNING id`, code, d, actor, version).Scan(&id)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrPlanConflict
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (n *Network) PublishPlan(ctx context.Context, id, version, actor int64) error {
	if actor <= 0 {
		return ErrPlan
	}
	err := n.planTransaction(ctx, "plans.publish", func(tx pgx.Tx) error {
		var minimum int64
		if err := tx.QueryRow(ctx, `SELECT minimum_cents FROM public.managed_plan_settings FOR SHARE`).Scan(&minimum); err != nil {
			return err
		}
		var draft PlanDraft
		var revision int64
		err := tx.QueryRow(ctx, `SELECT draft,published+1 FROM public.managed_plans WHERE id=$1 AND version=$2 AND draft IS NOT NULL AND NOT archived FOR UPDATE`, id, version).Scan(&draft, &revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPlanConflict
		}
		if err != nil {
			return err
		}
		draft.Terms.dropLegacySource()
		if err = draft.Terms.publishable(minimum); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO public.managed_plan_revisions(plan_id,revision,terms,visible,position,published_by) VALUES($1,$2,$3,$4,$5,$6)`, id, revision, draft.Terms, draft.Visible, draft.Position, actor)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE public.managed_plans SET published=$2,draft=NULL,version=version+1,changed_by=$3,changed_at=now() WHERE id=$1`, id, revision, actor)
		return err
	})
	if err != nil || n.surfaces == nil {
		return err
	}
	n.refreshPublicPlans()
	return nil
}

type PlanSettings struct {
	MinimumCents int64  `json:"minimumCents"`
	DefaultPlan  *int64 `json:"defaultPlan"`
	Version      int64  `json:"version"`
}

func (n *Network) PlanSettings(ctx context.Context) (PlanSettings, error) {
	var s PlanSettings
	err := n.registry.QueryRow(ctx, `SELECT minimum_cents,default_plan,version FROM public.managed_plan_settings`).Scan(&s.MinimumCents, &s.DefaultPlan, &s.Version)
	return s, err
}

func (n *Network) SavePlanSettings(ctx context.Context, s PlanSettings, actor int64) error {
	if actor <= 0 || s.MinimumCents < BundleMinimumCents || s.MinimumCents > maxPlanAmount/12 {
		return ErrPlan
	}
	return n.planTransaction(ctx, "plans.settings", func(tx pgx.Tx) error {
		// Acquire the same lock as ArchivePlan before reading the candidate default.
		if _, err := tx.Exec(ctx, `SELECT singleton FROM public.managed_plan_settings FOR UPDATE`); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE public.managed_plan_settings SET minimum_cents=$1, default_plan=$2, version=version+1,changed_by=$3,changed_at=now() WHERE version=$4 AND ($2::bigint IS NULL OR EXISTS (SELECT FROM public.managed_plans WHERE id=$2 AND published>0 AND NOT archived))`, s.MinimumCents, s.DefaultPlan, actor, s.Version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrPlanConflict
		}
		rows, err := tx.Query(ctx, `SELECT r.terms FROM public.managed_plans p JOIN public.managed_plan_revisions r ON r.plan_id=p.id AND r.revision=p.published WHERE NOT p.archived`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var terms PlanTerms
			if err = rows.Scan(&terms); err != nil {
				return err
			}
			terms.dropLegacySource()
			if err = terms.publishable(s.MinimumCents); err != nil {
				return err
			}
		}
		return rows.Err()
	})
}

func (n *Network) ArchivePlan(ctx context.Context, id, version, actor int64) error {
	if actor <= 0 {
		return ErrPlan
	}
	err := n.planTransaction(ctx, "plans.archive", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT singleton FROM public.managed_plan_settings FOR UPDATE`); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE public.managed_plans SET archived=true,version=version+1,changed_by=$3,changed_at=now() WHERE id=$1 AND version=$2 AND NOT archived`, id, version, actor)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrPlanConflict
		}
		_, err = tx.Exec(ctx, `UPDATE public.managed_plan_settings SET default_plan=NULL,version=version+1,changed_by=$2,changed_at=now() WHERE default_plan=$1`, id, actor)
		return err
	})
	if err != nil || n.surfaces == nil {
		return err
	}
	n.refreshPublicPlans()
	return nil
}

func (n *Network) PublicPlansPending() bool {
	return n.surfaces != nil && n.surfaces.plansPending.Load()
}

func (n *Network) retryPublicPlans() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case <-ticker.C:
			if n.PublicPlansPending() {
				n.refreshPublicPlans()
			}
		}
	}
}

func (n *Network) refreshPublicPlans() {
	n.surfaces.publish.Lock()
	defer n.surfaces.publish.Unlock()
	ctx, cancel := context.WithTimeout(n.life, 5*time.Second)
	defer cancel()
	snapshot, err := n.renderLanding(ctx)
	if err == nil {
		n.surfaces.landing.Store(snapshot)
		n.surfaces.plansPending.Store(false)
		return
	}
	// Fail closed after an archive even if the registry is temporarily unavailable.
	if old := n.surfaces.landing.Load(); old != nil && len(old.withoutPlans) > 0 {
		n.surfaces.landing.Store(&landingSnapshot{html: old.withoutPlans, local: old.fallback})
	}
	n.surfaces.plansPending.Store(true)
	slog.Warn("Listino salvato, aggiornamento della pagina pubblica in attesa", "error", err)
}
