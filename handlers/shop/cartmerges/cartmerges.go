package cartmerges

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/support/cart"
	"app/support/fiscal"
	"app/support/shoplocale"
)

func Store(r *web.Request) *web.Response {
	owner := cart.RequestOwner(r)
	if owner.CustomerID == 0 || owner.GuestToken == "" {
		return web.Abort(404)
	}
	var input struct {
		GuestRevision *int64 `json:"guest_revision"`
		Country       string `json:"country" transform:"uppercase"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Country != "" && !fiscal.ValidCountry(input.Country) {
		return web.Invalid("merge", shoplocale.Text(r, "Scegli un paese esistente.", "Select a valid country."))
	}
	changed := shoplocale.Text(r, "Il carrello ospite è cambiato. Ricarica il carrello e riprova.", "The guest cart has changed. Reload the cart and try again.")
	if input.GuestRevision == nil || *input.GuestRevision < 0 {
		return web.Invalid("merge", changed)
	}
	merged, err := cart.Merge(r, owner.CustomerID, owner.GuestToken, input.GuestRevision)
	switch {
	case errors.Is(err, cart.ErrMergeChanged):
		return web.Invalid("merge", changed)
	case errors.Is(err, cart.ErrMergeLimit):
		return web.Invalid("merge", shoplocale.Text(r,
			"Riduci le quantità o rimuovi qualche articolo da uno dei carrelli, poi riprova.",
			"Reduce quantities or remove some items from either cart, then try again."))
	case err != nil:
		return web.Fail(err)
	}
	cart.ForgetGuest(r)
	if merged {
		inertia.Flash(r, "toast", map[string]string{
			"type": "success", "message": shoplocale.Text(r, "Unione dei carrelli completata.", "Cart merge complete."),
		})
	}
	if input.Country == "" {
		return shoplocale.Redirect(r, "cart")
	}
	return shoplocale.Redirect(r, "cart", "country", input.Country)
}
