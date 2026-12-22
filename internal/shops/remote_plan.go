package shops

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"app/internal/mediaquota"
)

const planProtocol = 1

// Only the controller reads the published revision. The owning node repeats
// the quote calculation and its own minimum-price check before applying it.
func (n *Network) agreeApproved(ctx context.Context, c Contract, o Offer, terms PlanTerms, actor int64) (Contract, error) {
	settings, err := n.PlanSettings(ctx)
	if err != nil {
		return Contract{}, err
	}
	sub, err := quoteOffer(terms, o, settings.MinimumCents)
	if err != nil {
		return Contract{}, err
	}
	return contractFor(c, o, sub, actor)
}

func (n LocalNode) createApproved(ctx context.Context, q Command) (Store, string, error) {
	s := q.Store
	c := s.Contract
	today := time.Now().UTC().Format(time.DateOnly)
	if q.PlanRelease != n.release || q.Actor < 1 || c.Subscription == nil || c.Version != 1 || c.Pending != nil || c.Operation == "" || c.Subscription.Actor != q.Actor {
		return Store{}, "", ErrDomain
	}
	approved, err := n.agreeApproved(ctx, c, c.Subscription.Offer, c.Subscription.Terms, q.Actor)
	if err != nil || approved.Starts > today || approved.Ends < today || !sameModules(approved.Included, s.Modules) {
		return Store{}, "", ErrSubscription
	}
	return n.Create(ctx, Store{placementAttempt: q.Operation, Domain: s.Domain, Email: s.Email, Name: s.Name, SendInvite: s.SendInvite, Contract: approved, Modules: approved.Included}, q.Assistance)
}

func (n *Network) remotePlan(ctx context.Context, peer Remote, a Administration, actor int64) (AdminResult, error) {
	var empty AdminResult
	if n.remotePlansDisabled {
		return empty, ErrNode
	}
	q := Command{Action: "plan-admin", PlanRelease: n.release, Actor: actor, Admin: &a}
	if a.Action == "subscription" {
		q.Operation = rand.Text()
		a.Contract.Subscription = nil
		a.Contract.Pending = nil
		if a.Change.Action == "assign" || a.Change.Action == "schedule" {
			if a.Change.Offer == nil {
				return empty, ErrSubscription
			}
			sub, err := n.PreviewOffer(ctx, *a.Change.Offer)
			if err != nil {
				return empty, err
			}
			q.PlanTerms = &sub.Terms
		}
	}
	result, err := callPlan(ctx, peer, q)
	if err != nil {
		return empty, err
	}
	if a.Action == "subscription" {
		n.Record(a.Domain, actor, "Contratto su VPS", a.Node)
		probe, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		_ = n.probe(probe, peer)
	}
	return result, nil
}

type RemotePlanError string

func (e RemotePlanError) Error() string { return string(e) }

func callPlan(ctx context.Context, peer Remote, q Command) (AdminResult, error) {
	a := q.Admin
	reply, err := peer.Call(ctx, q, nil, nil)
	if err != nil && a.Action == "subscription" {
		// Never resend an uncertain write. A fresh read must identify this operation.
		read, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		probe := Administration{Action: "read-plan", Domain: a.Domain, Reference: a.Reference, Generation: a.Generation}
		reply, err = peer.Call(read, Command{Action: "plan-admin", PlanRelease: q.PlanRelease, Actor: q.Actor, Admin: &probe}, nil, nil)
		if err != nil || reply.Admin == nil || reply.Admin.Contract == nil || reply.Admin.Contract.Operation != q.Operation {
			return AdminResult{}, ErrNode
		}
	}
	if err != nil || reply.PlanProtocol != planProtocol || reply.Admin == nil {
		return AdminResult{}, ErrNode
	}
	if reply.Admin.Failure != "" {
		return AdminResult{}, RemotePlanError(reply.Admin.Failure)
	}
	return *reply.Admin, nil
}

func (n LocalNode) applyPlanCommand(ctx context.Context, q Command) (*AdminResult, error) {
	a := q.Admin
	if a == nil || q.Actor < 1 || q.PlanRelease != n.release || a.Generation < 1 {
		return nil, ErrDomain
	}
	d, ref := a.Domain, a.Reference
	n.mu.RLock()
	s, ok := n.stores[d]
	n.mu.RUnlock()
	if !ok || s.Reference != ref || ref == "" || s.hold != "" || s.Removal != "" || s.Generation != a.Generation {
		return nil, ErrDomain
	}
	result := &AdminResult{Message: "Operazione completata."}
	var err error
	switch a.Action {
	case "read-plan":
		current, conn, e := n.managed(ctx, d, ref)
		if e != nil {
			return nil, e
		}
		defer conn.Close(context.Background())
		if current.Generation != a.Generation || current.limitsPending {
			return nil, ErrDomain
		}
		var pending bool
		if e = conn.QueryRow(ctx, `SELECT EXISTS(SELECT FROM managed_plan_changes WHERE shop_id=$1 AND version=$2::bigint-1 AND step='registered')`, current.ID, current.Contract.Version).Scan(&pending); e != nil || pending {
			return nil, ErrNode
		}
		result.Contract = &current.Contract
	case "resources":
		var u ResourceUsage
		u, err = n.ResourceUsage(ctx, d, ref)
		result.Usage = &u
	case "records":
		result.Records, err = n.ContractHistory(ctx, d, ref)
	case "subscription":
		if q.Operation == "" || ((a.Change.Action == "assign" || a.Change.Action == "schedule") && q.PlanTerms == nil) {
			return nil, ErrDomain
		}
		change := a.Change
		change.generation = a.Generation
		change.operation = q.Operation
		change.approved = q.PlanTerms
		var c Contract
		c, err = n.saveContract(ctx, d, ref, a.Contract, a.Renew && change.Action == "", q.Actor, change)
		if err == nil {
			result.Contract = &c
		}
	default:
		return nil, ErrDomain
	}
	if (a.Action == "records" || a.Action == "resources") && !n.sameContractSnapshot(s) {
		return nil, ErrDomain
	}
	if err != nil {
		for _, safe := range []error{ErrContractPending, ErrLimitsPending, ErrPlanConflict, ErrPlanMinimum, ErrSubscription, ErrPlan, ErrRevision, ErrPlanRuntime, ErrContract, ErrSubscriptionModules, ErrPendingPlan, ErrResourceLimit, ErrExcess, ErrPayments, ErrOrders, ErrImports, ErrCarts, ErrStripe, ErrPayPal, mediaquota.ErrPolicy} {
			if errors.Is(err, safe) {
				return &AdminResult{Failure: err.Error()}, nil
			}
		}
		return nil, err
	}
	return result, nil
}
