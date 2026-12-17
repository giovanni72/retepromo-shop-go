package cartitems

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/support/cart"
	"app/support/catalog"
	"app/support/coupons"
	"app/support/shoplocale"
)

func UpdateCoupon(r *web.Request) *web.Response {
	var input struct {
		Code     string `json:"code"`
		Country  string `json:"country"`
		Revision *int64 `json:"revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	currentOwner, _, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return web.Fail(err)
	}
	country, err := destination(r, input.Country)
	if err != nil {
		return web.Fail(err)
	}
	var rejected error
	err = db.Transaction(r, func(ctx context.Context) error {
		current, err := currentOwner.Find(ctx, true)
		if err != nil {
			return err
		}
		if current.ID == 0 || input.Revision == nil || *input.Revision != current.Revision {
			return catalog.Invalid("revision", shoplocale.Text(ctx, "Il carrello è cambiato. Ricaricalo e riprova.", "The cart has changed. Reload it and try again."))
		}
		hasItems, err := cart.Items.WhereEq("cart_id", current.ID).Exists(ctx)
		if err != nil {
			return err
		}
		if input.Code != "" && !hasItems {
			return catalog.Invalid("code", shoplocale.Text(ctx, "Aggiungi almeno un articolo al carrello.", "Add at least one item to the cart."))
		}
		var code *string
		var couponID *int64
		if input.Code != "" {
			key := fmt.Sprintf("coupon-failures:cart:%d", current.ID)
			limit := rate.PerMinute(5)
			if _, err := rate.Check(ctx, key, limit); err != nil {
				if blocked, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
					return blocked.On("code", shoplocale.Text(ctx, "Troppi codici errati. Riprova tra :seconds secondi.", "Too many invalid codes. Try again in :seconds seconds."))
				}
				return err
			}
			// Commit the failed attempt in the database cache before returning the form error.
			reject := func(message string) error {
				rejected = catalog.Invalid("code", message)
				return rate.Hit(ctx, key, limit)
			}
			normalized, valid := coupons.Normalize(input.Code)
			if !valid {
				return reject(shoplocale.Text(ctx, "Inserisci un codice coupon valido.", "Enter a valid coupon code."))
			}
			coupon, err := coupons.Available(ctx, normalized)
			if errors.Is(err, coupons.ErrUnavailable) {
				return reject(shoplocale.Text(ctx, "Il coupon non è disponibile.", "This coupon is unavailable."))
			}
			if err != nil {
				return err
			}
			code, couponID = &coupon.Code, &coupon.ID
		}
		if _, err := cart.Carts.WhereEq("id", current.ID).Update(ctx, db.Values{"coupon_id": couponID, "coupon_code": code}); err != nil {
			return err
		}
		return current.Change(ctx)
	})
	if err != nil {
		return web.Fail(err)
	}
	if rejected != nil {
		return web.Fail(rejected)
	}
	return web.Redirect(shoplocale.For(r).Path(shoplocale.Current(r), "/cart?country="+country))
}
