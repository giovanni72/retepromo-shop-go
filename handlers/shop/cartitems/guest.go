package cartitems

import (
	"app/handlers/configurator/mockups"
	"app/handlers/orderdocuments"
	"app/handlers/returns"
	"app/handlers/shop/orderpayments"
	texts "app/resources/translations"
	"go.laravel.com/crypt"
	"go.laravel.com/inertia"

	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/cart"
	"app/support/checkout"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func SaveGuest(r *web.Request) *web.Response {
	if models.CurrentCustomer(r) != nil {
		return web.Abort(403)
	}
	var input detailsInput
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	currentOwner, _, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := checkout.SaveDetails(r, currentOwner, input.Value(), input.Revision); err != nil {
		return web.Fail(err)
	}
	return shoplocale.Redirect(r, "checkout")
}

func PlaceGuest(r *web.Request) *web.Response {
	if models.CurrentCustomer(r) != nil {
		return web.Abort(403)
	}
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
	token := cart.GuestToken(r)
	if token == "" || review.CustomerID != 0 {
		return web.Abort(404)
	}
	review.AcceptTerms = input.AcceptTerms
	reference, err := checkout.Place(r, review, token)
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Put("shop_guest_receipt", token)
	customerrecords.ForgetDestination(r)
	return orderpayments.Guest.AfterPlacement(r, reference)
}

func GuestReceipt(r *web.Request) *web.Response {
	token, _ := r.Session().Value[string]("shop_guest_receipt")
	if token == "" {
		return web.Abort(404)
	}
	query := checkout.Orders.WhereNull("customer_id").WhereEq("guest_token", token).Select("shop_orders.*")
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
	files, err := orderdocuments.Guest.List(r, order.Order)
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
	panel, err := returns.Guest.Panel(r, order.Order)
	if err != nil {
		return web.Fail(err)
	}
	terms, err := checkout.OrderTerms(r, order.ID)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Shop/Orders/Show", inertia.Props{"acceptedTerms": terms, "afterSales": panel, "history": history, "proof": proof, "documents": files, "order": order.CustomerReceipt(), "guest": true, "onlinePayment": payment, "onlineRefund": refund,
		"csrfToken": r.Session().Token()})
}
