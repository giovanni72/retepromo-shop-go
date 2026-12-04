package customerrecords

import (
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/support/shoplocale"
)

const accessVersionKey = "customer.access_version"
const localizedDestination = "customer.localized_destination"

func Login(r *web.Request, customer *models.Customer) error {
	if err := auth.Login(r, customer, false); err != nil {
		return err
	}
	r.Session().Put(accessVersionKey, customer.AccessVersion)
	return nil
}

func Logout(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)
	return shoplocale.Redirect(r, "login")
}

func CheckAccess(r *web.Request, next web.Next) *web.Response {
	if customer := models.CurrentCustomer(r); customer != nil {
		version, _ := r.Session().Value[int64](accessVersionKey)
		if version != customer.AccessVersion {
			if err := auth.Logout(r); err != nil {
				return web.Fail(err)
			}
			inertia.ClearHistory(r)
		}
	}
	return next(r)
}

func RequireAccountAccess(r *web.Request, next web.Next) *web.Response {
	if models.CurrentCustomer(r).CanUseAccount() {
		return next(r)
	}
	if !r.ExpectsJSON() && auth.Check(r) {
		rememberDestination(r)
		return shoplocale.Redirect(r, "verification.notice")
	}
	return (auth.RequireVerifiedEmail{}).Handle(r, next)
}

func RequireSignIn(r *web.Request, next web.Next) *web.Response {
	if !r.ExpectsJSON() && !auth.Check(r) {
		rememberDestination(r)
		return shoplocale.Redirect(r, "login")
	}
	return (auth.Authenticate{}).Handle(r, next)
}

func GuestOnly(r *web.Request, next web.Next) *web.Response {
	if auth.Check(r) {
		return shoplocale.Redirect(r, "dashboard")
	}
	return (auth.RedirectIfAuthenticated{}).Handle(r, next)
}

func rememberDestination(r *web.Request) {
	if r.Method == http.MethodGet && r.HasSession() && strings.HasPrefix(r.URL.Path, "/") && !strings.HasPrefix(r.URL.Path, "//") {
		r.Session().Put(localizedDestination, r.URL.RequestURI())
	}
}

func RedirectAfterAccountAccess(r *web.Request) *web.Response {
	if destination, ok := r.Session().Pull[string](localizedDestination); ok {
		_, path := shoplocale.Split(destination)
		if strings.HasPrefix(path, "/verify-email/") {
			return web.Redirect(destination)
		}
		return web.Redirect(shoplocale.For(r).Path(shoplocale.Current(r), destination))
	}
	return auth.RedirectIntendedRoute(shoplocale.RouteName(r, "dashboard"))
}
