package orderpayments

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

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
	attempt, err = checkout.ProgressOnlinePayment(r, order.ID)
	if err != nil {
		r.Report(err)
		return web.Invalid("payment", shoplocale.Text(r, "Il servizio di pagamento è temporaneamente indisponibile. Riprova tra poco.", "The payment service is temporarily unavailable. Try again shortly."))
	}
	if attempt == nil {
		return web.Abort(404)
	}
	gateway := services.From(r).PaymentGateways[attempt.ProviderID]
	if !input.Refresh && !attempt.UsesElements() && attempt.CancelRequestedAt == nil && gateway != nil && gateway.Scope() == attempt.ProviderScope &&
		attempt.State == paymentgateways.Open && paymentgateways.ValidHostedURL(attempt.HostedURL) && date.Now(r).Before(attempt.ExpiresAt) {
		return inertia.Location(attempt.HostedURL)
	}
	return shoplocale.Redirect(r, string(audience), "order", order.Reference)
}

func (audience Audience) load(r *web.Request) (checkout.Order, *checkout.PaymentAttempt, error) {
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
	order, err := checkout.OrderByReference(query, r.PathValue("order")).First[checkout.Order](ctx)
	if err != nil || order.Snapshot.V.Payment.Kind != checkout.OnlineCheckout {
		return order, nil, err
	}
	attempt, err := checkout.OnlineAttempt(ctx, order.ID)
	return order, attempt, err
}
