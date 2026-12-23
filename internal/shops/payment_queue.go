package shops

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"app/internal/shopmodules"
	"app/models"
	"github.com/jackc/pgx/v5"
)

// Only the node holding the shop ever sees its proposed credentials.
type PaymentClaim struct{ Domain, Provider, Digest, Ticket string }
type paymentReport struct {
	peer   Remote
	claims []PaymentClaim
}
type paymentInput struct {
	bridge        string
	Provider      string
	Operation     string
	Revision      *int64
	Stripe        *shopmodules.TenantStripe
	PayPal        *shopmodules.TenantPayPal
	ConfirmChange bool
	Verify        bool
}
type paymentIdentity struct{ Actor, Version int64 }
type paymentJob struct {
	paymentInput
	paymentIdentity
	claim      PaymentClaim
	reference  string
	generation int64
	expires    time.Time
	running    bool
	result     string
}
type paymentQueue struct {
	mu      sync.Mutex
	jobs    map[string]*paymentJob
	reports chan paymentReport
	wake    chan struct{}
}

func (q *paymentQueue) init() {
	q.jobs = make(map[string]*paymentJob)
	q.reports = make(chan paymentReport, 32)
	q.wake = make(chan struct{}, 1)
}
func (q *paymentQueue) submit(s Store, id paymentIdentity, in paymentInput, now time.Time) (string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if id.Actor <= 0 || s.AssistedOwnerID != 0 || s.hold != "" || s.Removal != "" || len(in.Operation) < 16 || len(in.Operation) > 64 || in.Revision == nil || !slices.Contains(s.Modules, in.Provider) {
		return "", ErrDomain
	}
	if job := q.jobs[s.Domain]; job != nil && (job.running || now.Before(job.expires)) {
		if job.reference == s.Reference && job.paymentIdentity == id && job.Operation == in.Operation {
			return job.result, nil
		}
		if job.result == "" {
			return "", ErrRevision
		}
	}
	if *in.Revision != s.Revision {
		return "", ErrRevision
	}
	c := PaymentClaim{Domain: s.Domain, Provider: in.Provider, Ticket: rand.Text()}
	switch {
	case in.Provider == shopmodules.Stripe && in.Stripe != nil && in.PayPal == nil:
		c.Digest = shopmodules.Digest([]byte(in.Stripe.Account))
	case in.Provider == shopmodules.PayPal && in.PayPal != nil && in.Stripe == nil:
		c.Digest = shopmodules.Digest([]byte(in.PayPal.Merchant + ":" + in.PayPal.Mode))
	default:
		return "", ErrDomain
	}
	q.jobs[s.Domain] = &paymentJob{paymentInput: in, paymentIdentity: id, claim: c, reference: s.Reference, generation: s.Generation, expires: now.Add(2 * time.Minute)}
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return "", nil
}

// An older authorization may still be in transit after an interrupted RPC.
func (q *paymentQueue) fence(digest string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.claim.Digest != digest || j.result != "" {
			continue
		}
		if j.running {
			return false
		}
		j.claim.Ticket = rand.Text()
	}
	return true
}

func (q *paymentQueue) status(s Store, id paymentIdentity, op string) string {
	q.mu.Lock()
	defer q.mu.Unlock()
	j := q.jobs[s.Domain]
	if j == nil || j.Operation != op || j.paymentIdentity != id || j.reference != s.Reference || j.generation != s.Generation {
		return "unknown"
	}
	return j.result
}
func (q *paymentQueue) claims(now time.Time) []PaymentClaim {
	q.mu.Lock()
	defer q.mu.Unlock()
	var list []PaymentClaim
	for d, j := range q.jobs {
		if j.running {
			continue
		}
		if !now.Before(j.expires) {
			delete(q.jobs, d)
			continue
		}
		if j.result == "" {
			list = append(list, j.claim)
		}
	}
	return list
}
func (n *Network) currentPaymentInstance(j *paymentJob) bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	site := n.sites[j.claim.Domain]
	return site != nil && j.bridge != "" && site.paymentBridge == j.bridge
}
func (n *Network) paymentOwner(ctx context.Context, s Store, j *paymentJob) bool {
	if !n.ownerPayments(s.Domain) || j.reference != s.Reference || j.generation != s.Generation || s.AssistedOwnerID != 0 || s.Domain != j.claim.Domain || !slices.Contains(s.Modules, j.Provider) {
		return false
	}
	db, e := pgx.Connect(ctx, n.environment(s).String("DATABASE_URL"))
	if e != nil {
		return false
	}
	defer db.Close(context.Background())
	var ok bool
	return db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM users WHERE id=$1 AND admin_active AND admin_access_version=$2 AND admin_role_id=$3)`, j.Actor, j.Version, models.OwnerRoleID).Scan(&ok) == nil && ok
}
func (n *Network) processPayments() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case <-t.C:
		case <-n.connections.wake:
		}
		for _, c := range n.connections.claims(time.Now()) {
			if !n.satellite {
				_ = n.applyClaim(n.life, c.Domain, c.Ticket, c.Digest)
			}
		}
	}
}
func (n *Network) applyClaim(ctx context.Context, d, ticket, digest string) error {
	q := &n.connections
	q.mu.Lock()
	j := q.jobs[d]
	if j == nil || j.running || j.result != "" || j.claim.Ticket != ticket || j.claim.Digest != digest || time.Now().After(j.expires) {
		q.mu.Unlock()
		return ErrRevision
	}
	j.running = true
	q.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	err := n.executePayment(ctx, j)
	result := "saved"
	if j.Verify {
		result = "verified"
	}
	if err != nil {
		result = "failed"
		for _, known := range []error{ErrConfirmAccount, ErrSuspendPayment, ErrPayments, ErrRevision, ErrStripe, ErrPayPal, ErrHandover} {
			if errors.Is(err, known) {
				result = known.Error()
				break
			}
		}
	}
	mode := ""
	if j.Stripe != nil {
		mode = stripeMode(*j.Stripe)
	} else if j.PayPal != nil && (j.PayPal.Mode == "sandbox" || j.PayPal.Mode == "live") {
		mode = j.PayPal.Mode
	}
	action := "Salvataggio "
	if j.Verify {
		action = "Verifica "
	}
	n.Record(d, 0, action+j.Provider, fmt.Sprintf("Proprietario locale %d · %s · revisione %d · %s", j.Actor, mode, *j.Revision, result))
	q.mu.Lock()
	j.Stripe = nil
	j.PayPal = nil
	j.running = false
	j.result = result
	j.expires = time.Now().Add(5 * time.Minute)
	q.mu.Unlock()
	return err
}
func (n *Network) executePayment(ctx context.Context, j *paymentJob) error {
	if j.Verify {
		return n.verifyProposal(ctx, j)
	}
	_, err := n.ChangeModules(ctx, j.claim.Domain, j.reference, ModuleChange{owner: j, Revision: j.Revision, Stripe: j.Stripe, PayPal: j.PayPal})
	return err
}

// The central node serializes local and remote commits. An uncertain RPC
// outcome is rechecked against the recipient's registry on the next request.
func (n *Network) CoordinatePayments() {
	if n.gateway == nil || len(n.profiles) == 0 {
		return
	}
	n.tasks.Go(func() {
		for {
			select {
			case <-n.life.Done():
				return
			case r := <-n.connections.reports:
				for _, c := range r.claims {
					n.coordinatePayment(r.peer, c)
				}
			}
		}
	})
}
func (n *Network) coordinatePayment(peer Remote, c PaymentClaim) {
	if _, ok := n.activePeers()[peer.Alias]; !ok {
		return
	}
	n.paymentMu.Lock()
	defer n.paymentMu.Unlock()
	ctx, cancel := context.WithTimeout(n.life, 100*time.Second)
	defer cancel()
	if !n.gateway.Assigned(c.Domain, peer.Alias) || !n.availableAcrossNodes(ctx, c.Domain, peer.Alias, c.Provider, c.Digest) {
		return
	}
	_, _ = peer.Call(ctx, Command{Action: "payment-apply", Domain: c.Domain, Operation: c.Ticket, Reference: c.Digest}, nil, nil)
}
func (n *Network) checkStripePeers(ctx context.Context, d, target string, k shopmodules.TenantStripe) error {
	if !n.availableAcrossNodes(ctx, d, target, shopmodules.Stripe, shopmodules.Digest([]byte(k.Account))) {
		return ErrStripe
	}
	return nil
}
func (n *Network) availableAcrossNodes(ctx context.Context, d, target, provider, digest string) bool {
	if target != "local" && n.scopeFree(d, provider, digest) != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for id, p := range n.activePeers() {
		if id == target {
			continue
		}
		if _, err := p.Call(ctx, Command{Action: "payment-free", Domain: d, Operation: provider, Reference: digest}, nil, nil); err != nil {
			return false
		}
	}
	return true
}
func (n *Network) scopeFree(domain, provider, digest string) error {
	if provider == shopmodules.PayPal {
		return n.checkPayPalScope(domain, digest)
	}
	if provider != shopmodules.Stripe {
		return ErrDomain
	}
	if n.moduleRoot != "" {
		entries, err := shopmodules.Load(n.moduleRoot)
		if err != nil {
			return ErrStripe
		}
		for _, e := range entries {
			if e.ID == provider && e.Settings != nil {
				account, _, _ := strings.Cut(e.Settings.Policy.Scope, ":")
				if shopmodules.Digest([]byte(account)) == digest {
					return ErrStripe
				}
			}
		}
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, s := range n.stores {
		if s.Domain == domain || !s.StripeConfigured {
			continue
		}
		k, e := n.stripeKeys(s)
		if e != nil || shopmodules.Digest([]byte(k.Account)) == digest {
			return ErrStripe
		}
	}
	return nil
}
