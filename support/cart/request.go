package cart

import (
	"context"
	"errors"

	"go.laravel.com/cookie"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
)

const guestSessionKey = "shop_cart_token"
const GuestCookieName = "retepromo_guest_cart"

func RequestOwner(r *web.Request) Owner {
	owner := Owner{GuestToken: GuestToken(r)}
	if customer := models.CurrentCustomer(r); customer != nil {
		owner.CustomerID = customer.ID
	}
	return owner
}

func ResolveRequestOwner(r *web.Request) (Owner, bool, error) {
	current := RequestOwner(r)
	if current.CustomerID == 0 {
		return current, false, nil
	}
	guest := current.GuestToken
	current.GuestToken = ""
	if guest != "" {
		_, err := Merge(r, current.CustomerID, guest, nil)
		if errors.Is(err, ErrMergeLimit) {
			return current, true, nil
		}
		if err != nil {
			return Owner{}, false, err
		}
		ForgetGuest(r)
	}
	return current, false, nil
}

func GuestToken(r *web.Request) string {
	if _, ok := adminaccess.AssistedCustomer(r); ok {
		return ""
	}
	if saved, err := r.Cookie(GuestCookieName); err == nil && saved.Value != "" {
		return saved.Value
	}
	legacy, _ := r.Session().Value[string](guestSessionKey)
	return legacy
}

type Counts struct {
	Quantity int64
	Lines    int64
}

func RequestCounts(r *web.Request) (Counts, error) {
	owner := RequestOwner(r)
	if owner.CustomerID == 0 && owner.GuestToken == "" {
		return Counts{}, nil
	}
	return Items.WhereIn("cart_id", owner.carts(r).Select("id")).
		SelectRaw(`COALESCE(SUM(quantity), 0) AS quantity,
            COUNT(*) FILTER (WHERE configuration_id = '') +
            COUNT(DISTINCT NULLIF(configuration_id, '')) AS lines`).First[Counts](r)
}

type guestCookieKey struct{}

type guestCookieChange struct {
	cart   Cart
	forget bool
}

func GuestCookies(r *web.Request, next web.Next) *web.Response {
	legacy, _ := r.Session().Value[string](guestSessionKey)
	_, cookieErr := r.Cookie(GuestCookieName)
	change := &guestCookieChange{}
	r = r.WithContext(context.WithValue(r.Context(), guestCookieKey{}, change))
	response := next(r)
	switch {
	case change.forget:
		return response.WithoutCookie(GuestCookieName)
	case change.cart.ID != 0:
		return attachGuestCookie(r, response, change.cart)
	case cookieErr != nil && legacy != "" && response.Status < 400:
		current, err := (Owner{GuestToken: legacy}).Find(r, false)
		if err != nil {
			return web.Fail(err)
		}
		return attachGuestCookie(r, response, current)
	}
	return response
}

func RememberGuest(r *web.Request, current Cart) {
	if current.GuestToken != nil {
		r.Session().Put(guestSessionKey, *current.GuestToken)
	}
	if change, ok := r.Context().Value(guestCookieKey{}).(*guestCookieChange); ok {
		change.cart = current
	}
}

func ForgetGuest(r *web.Request) {
	r.Session().Forget(guestSessionKey)
	if change, ok := r.Context().Value(guestCookieKey{}).(*guestCookieChange); ok {
		change.forget = true
	}
}

func attachGuestCookie(r *web.Request, response *web.Response, current Cart) *web.Response {
	if current.ExpiresAt == nil || current.GuestToken == nil {
		return response
	}
	lifetime := current.ExpiresAt.Sub(date.Now(r))
	if lifetime <= 0 {
		return response.WithoutCookie(GuestCookieName)
	}
	saved := cookie.New(GuestCookieName, *current.GuestToken, min(lifetime, guestLifetime))
	saved.Path = "/"
	return response.WithCookie(saved)
}
