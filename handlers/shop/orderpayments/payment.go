package orderpayments

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/paymentgateways"
	"app/support/shoplocale"
)

type Audience string

const (
	Account Audience = "customer.orders.show"
	Guest   Audience = "checkout.receipt"
)

// Start hosted PayPal only after the order transaction and guest receipt are committed.
func (audience Audience) AfterPlacement(r *web.Request, reference string) *web.Response {
	fallback := func() *web.Response { return shoplocale.Redirect(r, string(audience), "order", reference) }
	if services.From(r).PaymentGateways[shopmodules.PayPal] == nil {
		return fallback()
	}
	order, attempt, err := audience.loadReference(r, reference)
	if err != nil || attempt == nil || attempt.ProviderID != shopmodules.PayPal {
		return fallback()
	}
	return audience.progress(r, order, false)
}
func (audience Audience) Store(r *web.Request) *web.Response {
	var input struct {
		Refresh bool `json:"refresh"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	order, attempt, err := audience.load(r)
	if err != nil {
		return web.Fail(err)
	}
	if attempt == nil {
		return web.Abort(404)
	}
	if !input.Refresh && attempt.UsesElements() && attempt.CanStart(r, order) {
		return shoplocale.Redirect(r, string(audience)+".payment", "order", order.Reference)
	}
	if input.Refresh && attempt.ProviderID == shopmodules.PayPal && attempt.State == paymentgateways.Open && attempt.SessionID != nil {
		if err := checkout.RefreshHostedPayment(r, *attempt); err != nil {
			return web.Fail(err)
		}
	}
	return audience.progress(r, order, input.Refresh)
}
func (audience Audience) progress(r *web.Request, order checkout.Order, refresh bool) *web.Response {
	attempt, err := checkout.ProgressOnlinePayment(r, order.ID)
	if err != nil {
		r.Report(err)
		if order.Snapshot.V.Payment.ProviderID == shopmodules.PayPal {
			return shoplocale.Redirect(r, string(audience), "order", order.Reference)
		}
		return web.Invalid("payment", shoplocale.Text(r, "Il servizio di pagamento è temporaneamente indisponibile. Riprova tra poco.", "The payment service is temporarily unavailable. Try again shortly."))
	}
	if attempt == nil {
		return web.Abort(404)
	}
	gateway := services.From(r).PaymentGateways[attempt.ProviderID]
	if !refresh && !attempt.UsesElements() && attempt.CancelRequestedAt == nil && gateway != nil && gateway.Scope() == attempt.ProviderScope &&
		attempt.State == paymentgateways.Open && paymentgateways.ValidHostedURL(attempt.HostedURL) && date.Now(r).Before(attempt.ExpiresAt) {
		return inertia.Location(attempt.HostedURL)
	}
	return shoplocale.Redirect(r, string(audience), "order", order.Reference)
}

func (audience Audience) load(r *web.Request) (checkout.Order, *checkout.PaymentAttempt, error) {
	return audience.loadReference(r, r.PathValue("order"))
}
func (audience Audience) loadReference(r *web.Request, reference string) (checkout.Order, *checkout.PaymentAttempt, error) {
	query := checkout.Orders
	if audience == Guest {
		token, _ := r.Session().Value[string]("shop_guest_receipt")
		if token == "" {
			return checkout.Order{}, nil, nil
		}
		query = query.WhereEq("guest_token", token)
	} else {
		query = query.WhereEq("customer_id", models.CurrentCustomer(r).ID)
	}
	ctx := db.Writer(r)
	order, err := checkout.OrderByReference(query, reference).First[checkout.Order](ctx)
	if err != nil || order.Snapshot.V.Payment.Kind != checkout.OnlineCheckout {
		return order, nil, err
	}
	attempt, err := checkout.OnlineAttempt(ctx, order.ID)
	return order, attempt, err
}
