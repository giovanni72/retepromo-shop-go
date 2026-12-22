package shops

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"slices"
	"time"

	"app/internal/shopmodules"
	"github.com/jackc/pgx/v5"
)

const subscriptionSchema = `
ALTER TABLE public.managed_provisioning ADD COLUMN agreed_contract jsonb;
CREATE TABLE public.managed_contract_history(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 shop_id text NOT NULL, recorded_at timestamptz NOT NULL DEFAULT now(),
 contract jsonb NOT NULL);
CREATE INDEX managed_contract_history_shop ON public.managed_contract_history(shop_id,id DESC);
INSERT INTO public.managed_contract_history(shop_id,contract)
 SELECT id,contract FROM public.managed_shops WHERE contract <> '{}'::jsonb;
CREATE FUNCTION public.managed_log_contract() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (TG_OP='INSERT' OR OLD.contract IS DISTINCT FROM NEW.contract) AND COALESCE((NEW.contract->>'version')::bigint,0)>0 THEN
 INSERT INTO public.managed_contract_history(shop_id,contract) VALUES(NEW.id,NEW.contract);
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER managed_contract_log AFTER INSERT OR UPDATE OF contract ON public.managed_shops
 FOR EACH ROW EXECUTE FUNCTION public.managed_log_contract();`

var ErrSubscription = errors.New("verifica piano, date e condizioni concordate")
var ErrSubscriptionModules = errors.New("modifica i moduli dal contratto e conferma esplicitamente le rimozioni")
var ErrPendingPlan = errors.New("verifica il cambio programmato e la data di decorrenza")

type Offer struct {
	PlanID    int64         `json:"planId"`
	Revision  int64         `json:"revision"`
	Selection PlanSelection `json:"selection"`
	TrialDays int           `json:"trialDays"`
	Ends      string        `json:"ends"`
	Reason    string        `json:"reason"`
	Support   string        `json:"support"`
	Expected  *int64        `json:"expected,omitempty"`
}

type Subscription struct {
	Offer       Offer     `json:"offer"`
	Terms       PlanTerms `json:"terms"`
	Quote       PlanQuote `json:"quote"`
	Actor       int64     `json:"actor"`
	Anchor      string    `json:"anchor"`
	PaidPeriods int       `json:"paidPeriods"`
}

type ScheduledContract struct {
	ConfirmExcess bool     `json:"confirmExcess"`
	ID            string   `json:"id"`
	Next          Contract `json:"next"`
}

type ContractChange struct {
	today          string
	approved       *PlanTerms
	operation      string
	generation     int64
	ModuleRevision *int64 `json:"moduleRevision,omitempty"`
	ConfirmRemoval bool   `json:"confirmRemoval"`
	RetryID        int64  `json:"retryId,omitempty"`
	ConfirmExcess  bool   `json:"confirmExcess"`
	Action         string `json:"action"`
	Offer          *Offer `json:"offer,omitempty"`
}

func termEnd(start string, period string, count int) string {
	t, _ := time.Parse(time.DateOnly, start)
	if period == Annual {
		count *= 12
	}
	first := time.Date(t.Year(), t.Month()+time.Month(count), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	if t.Day() > last.Day() {
		return last.Format(time.DateOnly)
	}
	return first.AddDate(0, 0, t.Day()-2).Format(time.DateOnly)
}

func nextDay(d string) string {
	t, _ := time.Parse(time.DateOnly, d)
	return t.AddDate(0, 0, 1).Format(time.DateOnly)
}

func CustomTerms() PlanTerms {
	return PlanTerms{Name: "Personalizzato", Rates: map[string]PlanRate{Monthly: {Mode: "quote"}, Annual: {Mode: "quote"}}, Limits: map[string]PlanLimit{"mediaMiB": {Blocking: true, WarningPercent: 90}, "products": {WarningPercent: 90}, "admins": {WarningPercent: 90}}}
}

func (n *Network) PreviewOffer(ctx context.Context, o Offer) (Subscription, error) {
	if o.PlanID == 0 && o.Revision == 0 {
		settings, err := n.PlanSettings(ctx)
		if err != nil {
			return Subscription{}, err
		}
		return quoteOffer(CustomTerms(), o, settings.MinimumCents)
	}
	var p PlanTerms
	var minimum int64
	err := n.registry.QueryRow(ctx, `SELECT r.terms,s.minimum_cents FROM public.managed_plans p
 JOIN public.managed_plan_revisions r ON r.plan_id=p.id AND r.revision=p.published
 CROSS JOIN public.managed_plan_settings s WHERE p.id=$1 AND p.published=$2 AND NOT p.archived`, o.PlanID, o.Revision).Scan(&p, &minimum)
	if errors.Is(err, pgx.ErrNoRows) {
		return Subscription{}, ErrPlanConflict
	}
	if err != nil {
		return Subscription{}, err
	}
	p.dropLegacySource()
	return quoteOffer(p, o, minimum)
}

func quoteOffer(p PlanTerms, o Offer, minimum int64) (Subscription, error) {
	s := o.Selection
	q, err := p.Quote(s, minimum)
	sub := Subscription{Offer: o, Terms: p, Quote: q, Anchor: s.Starts}
	if err != nil {
		return sub, err
	}
	if o.TrialDays < 0 || o.TrialDays > 36500 || len(o.Reason) > 1000 || len([]rune(o.Support)) > 500 {
		return sub, ErrSubscription
	}
	start, _ := time.Parse(time.DateOnly, s.Starts)
	if o.TrialDays > 0 {
		sub.Offer.Ends = start.AddDate(0, 0, o.TrialDays-1).Format(time.DateOnly)
		sub.Anchor = nextDay(sub.Offer.Ends)
	} else {
		sub.PaidPeriods = 1
		if o.Ends == "" {
			sub.Offer.Ends = termEnd(s.Starts, s.Period, 1)
		}
		if sub.Offer.Ends > termEnd(s.Starts, s.Period, 1) {
			return sub, ErrSubscription
		}
	}
	if !planDate(sub.Offer.Ends) || sub.Offer.Ends < s.Starts {
		return sub, ErrSubscription
	}
	return sub, nil
}

func (n *Network) AgreeOffer(ctx context.Context, c Contract, o Offer, actor int64) (Contract, error) {
	sub, err := n.PreviewOffer(ctx, o)
	if err != nil {
		return Contract{}, err
	}
	return contractFor(c, o, sub, actor)
}

func contractFor(c Contract, o Offer, sub Subscription, actor int64) (Contract, error) {
	if actor <= 0 || o.Expected == nil || *o.Expected != sub.Quote.TotalCents {
		return Contract{}, ErrPlanConflict
	}
	sub.Actor = actor
	c.Subscription = &sub
	c.Plan = sub.Terms.Name
	c.Starts = o.Selection.Starts
	c.Ends = sub.Offer.Ends
	c.Trial = o.TrialDays > 0
	c.Included = sub.Quote.Included
	c.QuotaMiB = 0
	if l := sub.Quote.Limits["mediaMiB"]; l.Value != nil && l.Blocking {
		c.QuotaMiB = *l.Value
	}
	if !c.valid() {
		return Contract{}, ErrSubscription
	}
	return c, nil
}

func renewSubscription(c Contract, actor int64, minimum int64) (Contract, error) {
	sub := *c.Subscription
	if c.Ends == "" || sub.PaidPeriods < 0 || sub.PaidPeriods > 120000 || !planDate(sub.Anchor) {
		return Contract{}, ErrSubscription
	}
	start := nextDay(c.Ends)
	if !c.Trial && termEnd(sub.Anchor, sub.Offer.Selection.Period, sub.PaidPeriods) != c.Ends {
		sub.Anchor = start
		sub.PaidPeriods = 0
		sub.Quote.PromoPeriods = max(0, sub.Quote.PromoPeriods-c.Subscription.PaidPeriods)
	}
	if sub.PaidPeriods >= sub.Quote.PromoPeriods {
		sub.Quote.TotalCents = sub.Quote.RenewalCents
	}
	sub.PaidPeriods++
	sub.Actor = actor
	c.Trial = false
	c.Ends = termEnd(sub.Anchor, sub.Offer.Selection.Period, sub.PaidPeriods)
	if !planDate(c.Ends) || c.Ends < start {
		return Contract{}, ErrSubscription
	}
	if hasBundle(c.Included) {
		sub.Quote.MinimumCents = periodMinimum(minimum, sub.Offer.Selection.Period)
		if sub.Quote.TotalCents < sub.Quote.MinimumCents {
			return Contract{}, ErrPlanMinimum
		}
	}
	c.Subscription = &sub
	return c, nil
}

func hasBundle(ids []string) bool {
	return slices.Contains(ids, shopmodules.CentralCatalog) && slices.Contains(ids, shopmodules.Configurator)
}

func sameModules(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, id := range a {
		if !slices.Contains(b, id) {
			return false
		}
	}
	return true
}

func (n *Network) changeSubscription(ctx context.Context, s Store, c Contract, change ContractChange, actor int64, today string) (Contract, error) {
	old := s.Contract
	c.Pending = nil
	c.Subscription = nil
	if old.Pending != nil {
		switch change.Action {
		case "cancel":
			old.Pending = nil
			return old, nil
		case "apply":
			if today < old.Pending.Next.Starts {
				return Contract{}, ErrPendingPlan
			}
			next := old.Pending.Next
			if next.Subscription == nil {
				return Contract{}, ErrSubscriptionModules
			}
			if hasBundle(next.Included) {
				settings, err := n.PlanSettings(ctx)
				if err != nil {
					return Contract{}, err
				}
				if next.Subscription.Quote.TotalCents < periodMinimum(settings.MinimumCents, next.Subscription.Offer.Selection.Period) {
					return Contract{}, ErrPlanMinimum
				}
			}
			next.Version = old.Version
			return next, nil
		default:
			return Contract{}, ErrPendingPlan
		}
	}
	switch change.Action {
	case "":
		if old.Subscription != nil {
			return Contract{}, ErrSubscription
		}
		return c, nil
	case "renew":
		if old.Subscription == nil {
			return Contract{}, ErrSubscription
		}
		settings, err := n.PlanSettings(ctx)
		if err != nil {
			return Contract{}, err
		}
		return renewSubscription(old, actor, settings.MinimumCents)
	case "assign", "schedule":
		if change.Offer == nil {
			return Contract{}, ErrSubscription
		}
		var next Contract
		var err error
		if change.approved != nil {
			next, err = n.agreeApproved(ctx, c, *change.Offer, *change.approved, actor)
		} else {
			next, err = n.AgreeOffer(ctx, c, *change.Offer, actor)
		}
		if err != nil {
			return Contract{}, err
		}
		if !sameModules(next.Included, s.Modules) || !sameModules(effectiveModules(s), effectiveModules(Store{Contract: next, Modules: next.Included})) {
			if change.ModuleRevision == nil || *change.ModuleRevision != s.Revision {
				return Contract{}, ErrRevision
			}
			if len(difference(s.Modules, next.Included)) > 0 && !change.ConfirmRemoval {
				return Contract{}, ErrSubscriptionModules
			}
		}
		if change.Action == "schedule" {
			if old.Ends == "" || next.Starts != nextDay(old.Ends) || next.Starts <= today {
				return Contract{}, ErrPendingPlan
			}
			old.Pending = &ScheduledContract{ID: rand.Text(), Next: next, ConfirmExcess: change.ConfirmExcess}
			return old, nil
		}
		if next.Starts > today || next.Ends < today {
			return Contract{}, ErrSubscription
		}
		return next, nil
	default:
		return Contract{}, ErrSubscription
	}
}

type dueRetry struct {
	next  time.Time
	delay time.Duration
}

func (n *Network) applyDueContracts() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case <-ticker.C:
			n.ProcessDueContracts(n.life, time.Now())
		}
	}
}

// ProcessDueContracts runs one sweep. Only this worker observes the backoff,
// so an operator can retry or cancel immediately after resolving a blocker.
func (n *Network) ProcessDueContracts(ctx context.Context, now time.Time) {
	if !n.dueMu.TryLock() {
		return
	}
	defer n.dueMu.Unlock()
	today := now.UTC().Format(time.DateOnly)
	n.mu.RLock()
	var due []Store
	for _, s := range n.stores {
		if s.hold != "" || s.Removal != "" || s.NodeID != "local" {
			continue
		}
		p := s.Contract.Pending
		if s.contractPending || s.limitsPending || p != nil && p.Next.Subscription != nil && p.Next.Starts <= today {
			due = append(due, s)
		}
	}
	n.mu.RUnlock()
	retries := make(map[string]dueRetry)
	for _, s := range due {
		if ctx.Err() != nil {
			return
		}
		if s.contractPending || s.limitsPending {
			n.retryContractRecovery(ctx, s)
			continue
		}
		pending := s.Contract.Pending
		r := n.dueRetries[pending.ID]
		if now.Before(r.next) {
			retries[pending.ID] = r
			continue
		}
		start := time.Now()
		attempt, cancel := context.WithTimeout(ctx, 15*time.Minute)
		_, err := n.SaveSubscription(attempt, s.Domain, s.Reference, s.Contract, ContractChange{Action: "apply", today: today, generation: s.Generation}, pending.Next.Subscription.Actor)
		cancel()
		if err != nil {
			r.delay = min(time.Hour, max(5*time.Minute, 2*r.delay))
			r.next = now.Add(time.Since(start) + r.delay)
			retries[pending.ID] = r
			slog.Warn("Cambio piano in attesa", "domain", s.Domain, "error", err, "next", r.next)
		}
	}
	n.dueRetries = retries
}

func (n *Network) retryContractRecovery(ctx context.Context, previous Store) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(previous.Domain)()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	s, conn, err := n.lockManaged(ctx, previous.Domain, previous.Reference, true)
	if err != nil {
		return
	}
	defer conn.Close(context.Background())
	if s.limitsPending && s.Contract.Operation == previous.Contract.Operation {
		if err = n.repairContractLimits(ctx, s); err != nil {
			slog.Warn("Riallineamento quote in attesa", "domain", s.Domain)
		}
	}
}

type ContractRecord struct {
	At       time.Time `json:"at"`
	Contract Contract  `json:"contract"`
}

func (n *Network) contractSnapshot(domain, ref string) (Store, bool) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	s, ok := n.stores[domain]
	return s, ok && ref != "" && s.Reference == ref && identifier.MatchString(s.ID) && s.NodeID == "local" && s.hold == "" && s.Removal == ""
}

func (n *Network) sameContractSnapshot(s Store) bool {
	current, ok := n.contractSnapshot(s.Domain, s.Reference)
	return ok && current.Generation == s.Generation && current.Revision == s.Revision && current.Contract.Version == s.Contract.Version
}

func (n *Network) ContractHistory(ctx context.Context, domain, ref string) ([]ContractRecord, error) {
	s, ok := n.contractSnapshot(domain, ref)
	if !ok {
		return nil, ErrDomain
	}
	rows, err := n.contractRecords(ctx, s.ID)
	if !n.sameContractSnapshot(s) {
		return nil, ErrDomain
	}
	return rows, err
}

func (n *Network) contractRecords(ctx context.Context, id string) ([]ContractRecord, error) {
	rows, err := n.registry.Query(ctx, `SELECT recorded_at,contract FROM public.managed_contract_history WHERE shop_id=$1 ORDER BY id DESC LIMIT 50`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ContractRecord])
}
