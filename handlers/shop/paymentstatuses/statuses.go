package paymentstatuses

import (
	"go.laravel.com/web"

	"app/models"
	"app/support/checkout"
)

func ShowAccount(r *web.Request) *web.Response {
	return show(r, "shop_orders.customer_id", models.CurrentCustomer(r).ID)
}

func ShowGuest(r *web.Request) *web.Response {
	token, _ := r.Session().Value[string]("shop_guest_receipt")
	if token == "" {
		return web.Abort(404)
	}
	return show(r, "shop_orders.guest_token", token)
}

func show(r *web.Request, ownerField string, owner any) *web.Response {
	type receiptStatus struct {
		Revision     int64  `json:"revision"`
		Attempt      string `json:"attempt"`
		Refund       string `json:"refund"`
		Cancellation bool   `json:"cancellation"`
	}
	query := checkout.Orders.WhereEq(ownerField, owner)
	if ownerField == "shop_orders.guest_token" {
		query = query.WhereNull("shop_orders.customer_id")
	}
	status, err := checkout.OrderByReference(query, r.PathValue("order")).
		Join("shop_payment_attempts AS attempt", "attempt.order_id", "=", "shop_orders.id").
		SelectRaw(`shop_orders.status_revision AS revision, attempt.state AS attempt,
			coalesce((SELECT state FROM shop_payment_refunds
				WHERE attempt_id = attempt.id AND return_refund_id IS NULL), '') AS refund,
			attempt.cancel_requested_at IS NOT NULL AS cancellation`).
		First[receiptStatus](r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(status)
}
