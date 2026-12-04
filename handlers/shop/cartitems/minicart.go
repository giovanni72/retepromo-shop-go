package cartitems

import (
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/support/cart"
)

func miniCart(r *web.Request, current cart.Cart, pending bool, country string) *web.Response {
	quote, err := current.Quote(db.Writer(r), country)
	if err != nil {
		return web.Fail(err)
	}
	quantity, ready := 0, !pending && quote.CouponError == "" && len(quote.Lines) != 0
	for _, line := range quote.Lines {
		quantity += line.Quantity
		ready = ready && line.Issue == ""
	}
	return web.JSON(map[string]any{
		"quote": quote, "quantity": quantity, "revision": current.Revision, "canCheckout": ready,
		"mergePending": pending,
	}).WithHeader("Cache-Control", "private, no-store")
}
