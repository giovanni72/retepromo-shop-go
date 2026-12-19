package cartitems

import (
	"app/support/cart"
	"app/support/documents"
	"app/support/fiscal"
	"app/support/shoplocale"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go.laravel.com/web"
)

func documentVersion(c cart.Cart, q cart.Quote) string {
	h := sha256.New()
	if err := json.NewEncoder(h).Encode([]any{c.ID, c.Revision, q}); err != nil {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func Document(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Country  string `json:"country"`
		Version  string `json:"version"`
		Currency string `json:"currency"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	country, err := destination(r, input.Country)
	if err != nil {
		return cartError(r, err)
	}
	owner, pending, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return web.Fail(err)
	}
	if pending {
		return web.Abort(409)
	}
	current, err := owner.Find(r, false)
	if err != nil {
		return web.Fail(err)
	}
	quote, err := current.Quote(r, country)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := fiscal.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(quote.Lines) == 0 || quote.CouponError != "" || input.Version == "" || settings.Currency != input.Currency || documentVersion(current, quote) != input.Version {
		return web.Abort(409)
	}
	for _, line := range quote.Lines {
		if line.Issue != "" || line.Totals == nil {
			return web.Abort(422)
		}
	}
	d := documents.Lines(r, shoplocale.Text(r, "Riepilogo carrello", "Cart summary"), settings.Currency, quote.Lines, quote.Totals)
	d.Notes = append(d.Notes, shoplocale.Text(r, "Spedizione e costi di pagamento esclusi.", "Shipping and payment fees excluded."))
	documents.AddCoupon(&d, quote.Coupon, settings.PriceMode)
	return documents.Download(r, d, "cart.pdf")
}
