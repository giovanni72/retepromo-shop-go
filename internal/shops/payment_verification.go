package shops

import (
	"app/internal/shopmodules"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"strings"
)

var ErrConfirmAccount = errors.New("Conferma il cambio di conto o ambiente. Per gli ordini precedenti usa il conto originario presso il provider.")
var ErrSuspendPayment = errors.New("Sospendi prima il metodo al checkout e riprova. Gli altri metodi resteranno disponibili.")

func stripeMode(k shopmodules.TenantStripe) string {
	if strings.HasPrefix(k.Secret, "sk_live_") {
		return "live"
	}
	return "test"
}
func (n *Network) confirmReplacement(s Store, c ModuleChange) error {
	changed := false
	if c.Stripe != nil && s.StripeConfigured {
		old, e := n.stripeKeys(s)
		if e != nil {
			return ErrStripe
		}
		changed = old.Account != c.Stripe.Account || stripeMode(old) != stripeMode(*c.Stripe)
	}
	if c.PayPal != nil && s.PayPalConfigured {
		old, e := n.paypalKeys(s)
		if e != nil {
			return ErrPayPal
		}
		changed = changed || old.Merchant != c.PayPal.Merchant || old.Mode != c.PayPal.Mode
	}
	if changed && (c.owner == nil || !c.owner.ConfirmChange) {
		return ErrConfirmAccount
	}
	return nil
}

// Check after draining the previous process so an activation cannot race a rotation.
func (n *Network) requireSuspended(ctx context.Context, s Store, c ModuleChange) error {
	db, err := pgx.Connect(ctx, n.environment(s).String("DATABASE_URL"))
	if err != nil {
		return ErrPayments
	}
	defer db.Close(context.Background())
	var active bool
	if err = db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM shop_checkout_methods WHERE active AND
 ((provider_id=$1 AND $2) OR (provider_id=$3 AND $4)))`, shopmodules.Stripe, c.Stripe != nil, shopmodules.PayPal, c.PayPal != nil).Scan(&active); err != nil {
		return ErrPayments
	}
	if active {
		return ErrSuspendPayment
	}
	return nil
}
func (n *Network) verifyStripe(ctx context.Context, s Store, k *shopmodules.TenantStripe) error {
	if n.uniqueStripe(s, k) != nil {
		return ErrStripe
	}
	client, stop, err := shopmodules.StartTenantStripe(ctx, n.moduleRoot, *k, n.paymentLimits())
	if err != nil {
		return ErrStripe
	}
	defer stop()
	if client.Verify(ctx, n.origin(s.Domain)+"/api/payments/stripe/webhook") != nil {
		return ErrStripe
	}
	return nil
}
func (n *Network) verifyProposal(ctx context.Context, j *paymentJob) error {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(j.claim.Domain)()
	s, conn, e := n.managed(ctx, j.claim.Domain, j.reference)
	if e != nil {
		return ErrRevision
	}
	defer conn.Close(context.Background())
	if !n.currentPaymentInstance(j) || s.Revision != *j.Revision || !n.paymentOwner(ctx, s, j) {
		return ErrRevision
	}
	if j.Stripe != nil {
		return n.verifyStripe(ctx, s, j.Stripe)
	}
	return n.verifyPayPal(ctx, s, j.PayPal)
}
