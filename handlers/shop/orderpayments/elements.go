package orderpayments

import (
	"net/http"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/support/checkout"
	"app/support/shoplocale"
)

func (audience Audience) Create(r *web.Request) *web.Response {
	order, attempt, err := audience.load(r)
	if err != nil {
		return web.Fail(err)
	}
	if attempt == nil || !attempt.UsesElements() {
		return web.Abort(404)
	}
	if !attempt.CanStart(r, order) {
		return shoplocale.Redirect(r, string(audience), "order", order.Reference)
	}
	return inertia.Render("Shop/Orders/Payment", inertia.Props{
		"reference": order.Reference, "currency": order.Snapshot.V.Currency, "amount": strconv.FormatInt(order.GrossCents, 10),
		"revision": order.StatusRevision, "elementsKey": checkout.ElementsKey(r, *attempt),
		"csrfToken": r.Session().Token(), "guest": audience == Guest,
	})
}

func (audience Audience) Session(r *web.Request) *web.Response {
	order, attempt, err := audience.load(r)
	if err != nil {
		return web.Fail(err)
	}
	if attempt == nil || !attempt.UsesElements() {
		return web.Abort(404)
	}
	var input struct {
		Revision *int64 `json:"revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Revision == nil {
		return web.Invalid("revision", shoplocale.Text(r, "Ricarica la pagina per pagare.", "Reload the page to pay."))
	}
	if *input.Revision != order.StatusRevision || !attempt.CanStart(r, order) {
		return web.JSON(checkout.ElementsSession{})
	}
	session, err := checkout.OpenElementsSession(r, order, *attempt)
	if err != nil {
		r.Report(err)
		return web.JSON(map[string]string{"message": shoplocale.Text(r,
			"Il servizio di pagamento è temporaneamente indisponibile.", "The payment service is temporarily unavailable.")}).
			WithStatus(http.StatusServiceUnavailable)
	}
	if session.Pending {
		return web.JSON(session).WithStatus(http.StatusAccepted)
	}
	return web.JSON(session)
}
