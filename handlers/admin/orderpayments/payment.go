package orderpayments

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
	"app/support/checkout"
)

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	if err := checkout.RecheckOnlinePayment(r, id); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Verification of updated payment."))
	return web.RedirectRoute("orders.show", "order", id)
}

func RecoverSession(r *web.Request) *web.Response {
	orderID, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	attemptID, err := r.PathInt("attempt")
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		Revision  *int64 `json:"status_revision"`
		SessionID string `json:"session_id"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Revision == nil {
		return web.Invalid("status_revision", lang.Get(r, "Reload your order to continue."))
	}
	recovery := checkout.OnlineSessionRecovery{OrderID: orderID, AttemptID: attemptID, Revision: *input.Revision, SessionID: input.SessionID}
	if err := recovery.Apply(r, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Session of the provider connected to the attempt."))
	return web.RedirectRoute("orders.show", "order", orderID)
}

func Cancel(r *web.Request) *web.Response {
	return storeAction(r, checkout.RequestOnlineCancellation, lang.Get(r, "Payment cancellation recorded."))
}

func Refund(r *web.Request) *web.Response {
	return storeAction(r, checkout.RequestOnlineRefund, lang.Get(r, "Refund request recorded."))
}

func storeAction(r *web.Request, action func(context.Context, int64, int64, int64, string) error, notice string) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		Revision *int64 `json:"status_revision"`
		Reason   string `json:"reason"`
		Confirm  bool   `json:"confirm"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "reason", input.Reason, 1000, true, true)
	if !input.Confirm {
		invalid.Add("confirm", lang.Get(r, "Confirm the payment transaction."))
	}
	if input.Revision == nil {
		invalid.Add("status_revision", lang.Get(r, "Reload your order to continue."))
	}
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}
	if err := action(r, id, *input.Revision, models.CurrentUser(r).ID, input.Reason); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", notice)
	return web.RedirectRoute("orders.show", "order", id)
}
