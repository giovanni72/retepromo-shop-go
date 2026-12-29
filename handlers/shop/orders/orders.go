package orders

import (
	"app/handlers/configurator/mockups"
	"app/handlers/orderdocuments"
	"app/handlers/returns"
	"app/handlers/shop/orderpayments"
	texts "app/resources/translations"
	"go.laravel.com/crypt"
	"go.laravel.com/inertia"

	"go.laravel.com/web"
	"net/url"

	"app/models"
	"app/services"
	"app/support/cart"
	"app/support/checkout"
)

func Store(r *web.Request) *web.Response {
	var input struct {
		ReviewToken string `json:"review_token"`
		Confirm     bool   `json:"confirm"`
		AcceptTerms bool   `json:"accept_terms"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if !input.Confirm {
		return web.Invalid("confirm", texts.Get(r, "Confirm that you want to place the order."))
	}
	review, err := crypt.Decrypt[checkout.Review](r, input.ReviewToken)
	if err != nil {
		return web.Invalid("review", texts.Get(r, "Update the total before confirming the order."))
	}
	if review.CustomerID != models.CurrentCustomer(r).ID {
		return web.Abort(404)
	}
	review.AcceptTerms = input.AcceptTerms
	reference, err := checkout.Place(r, review, cart.GuestToken(r))
	if err != nil {
		return web.Fail(err)
	}
	return orderpayments.Account.AfterPlacement(r, reference)
}

func Index(r *web.Request) *web.Response {
	input, err := r.Query[struct {
		Filter string `json:"filter"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	query := checkout.CustomerOrders(r, models.CurrentCustomer(r).ID, services.From(r).ConfiguratorViews() != nil)
	counts, err := checkout.CustomerCounts(r, query)
	if err != nil {
		return web.Fail(err)
	}
	switch input.Filter {
	case "payment":
		query = query.WhereRaw(checkout.NeedsPayment)
	case "proof":
		query = query.WhereRaw(checkout.NeedsProof)
	case "processing":
		query = query.WhereRaw(checkout.ProcessingOrder)
	default:
		input.Filter = ""
	}
	list, err := query.OrderByDesc("id").Paginate[checkout.CustomerSummary](r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Shop/Orders/Index", inertia.Props{"orderCounts": counts, "filter": input.Filter, "orders": list.Appends(url.Values{"filter": {input.Filter}}), "csrfToken": r.Session().Token()})
}

func Show(r *web.Request) *web.Response {
	query := checkout.Orders.WhereEq("customer_id", models.CurrentCustomer(r).ID).Select("shop_orders.*")
	order, err := checkout.CustomerStatus(r, checkout.OrderByReference(query, r.PathValue("order")), services.From(r).ConfiguratorViews() != nil).First[checkout.OrderView](r)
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
	history, err := checkout.CustomerHistory(r, order)
	if err != nil {
		return web.Fail(err)
	}
	proof, err := mockups.Published(r, order)
	if err != nil {
		return web.Fail(err)
	}
	panel, err := returns.Account.Panel(r, order.Order)
	if err != nil {
		return web.Fail(err)
	}
	terms, err := checkout.OrderTerms(r, order.ID)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Shop/Orders/Show", inertia.Props{"acceptedTerms": terms, "afterSales": panel, "history": history, "proof": proof, "documents": files, "order": order.CustomerReceipt(), "onlinePayment": payment, "onlineRefund": refund,
		"csrfToken": r.Session().Token()})
}
