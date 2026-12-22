package orders

import (
	"app/handlers/configurator/mockups"
	"app/handlers/orderdocuments"
	"app/handlers/shop/orderpayments"
	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/cart"
	"app/support/checkout"
	"app/support/shoplocale"
)

func Store(r *web.Request) *web.Response {
	var input struct {
		ReviewToken string `json:"review_token"`
		Confirm     bool   `json:"confirm"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if !input.Confirm {
		return web.Invalid("confirm", shoplocale.Text(r, "Conferma di voler effettuare l’ordine.", "Confirm that you want to place the order."))
	}
	review, err := crypt.Decrypt[checkout.Review](r, input.ReviewToken)
	if err != nil {
		return web.Invalid("review", shoplocale.Text(r, "Ricalcola il preventivo prima di confermare.", "Update the total before confirming the order."))
	}
	if review.CustomerID != models.CurrentCustomer(r).ID {
		return web.Abort(404)
	}
	reference, err := checkout.Place(r, review, cart.GuestToken(r))
	if err != nil {
		return web.Fail(err)
	}
	return orderpayments.Account.AfterPlacement(r, reference)
}

func Index(r *web.Request) *web.Response {
	list, err := checkout.CustomerOrders(models.CurrentCustomer(r).ID, services.From(r).ConfiguratorViews() != nil).Paginate[checkout.OrderView](r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Shop/Orders/Index", inertia.Props{"orders": list, "csrfToken": r.Session().Token()})
}

func Show(r *web.Request) *web.Response {
	query := checkout.Orders.WhereEq("customer_id", models.CurrentCustomer(r).ID).Select("shop_orders.*")
	order, err := checkout.CustomerStatus(checkout.OrderByReference(query, r.PathValue("order")), services.From(r).ConfiguratorViews() != nil).First[checkout.OrderView](r)
	if err != nil {
		return web.Fail(err)
	}
	payment, err := checkout.OnlineAttempt(r, order.ID)
	if err != nil {
		return web.Fail(err)
	}
	refund, err := checkout.LoadOnlineRefund(r, payment)
	if err != nil {
		return web.Fail(err)
	}
	files, err := orderdocuments.Account.List(r, order.Order)
	if err != nil {
		return web.Fail(err)
	}
	proof, err := mockups.Published(r, order)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Shop/Orders/Show", inertia.Props{"proof": proof, "documents": files, "order": order.CustomerReceipt(), "onlinePayment": payment, "onlineRefund": refund,
		"csrfToken": r.Session().Token()})
}
