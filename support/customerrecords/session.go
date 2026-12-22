package customerrecords

import (
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/cookie"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/operationlog"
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

const AssistanceKey = "customer.assistance"

func CheckAssistance(r *web.Request, grant string, start bool) (adminaccess.CustomerAccess, bool) {
	// The storefront cookie middleware cannot decrypt the panel's preview cookie.
	raw, err := r.Request.Cookie(adminaccess.PreviewCookie)
	check := services.From(r).CustomerAccess
	if err != nil || check == nil {
		return adminaccess.CustomerAccess{}, false
	}
	return check(r.Context(), cookie.Unescape(raw.Value), grant, start)
}

func Logout(r *web.Request) *web.Response {
	if access, ok := adminaccess.AssistedCustomer(r); ok {
		if err := auth.LogoutCurrentDevice(r); err != nil {
			return web.Fail(err)
		}
		inertia.ClearHistory(r)
		if err := operationlog.CustomerAssistance(r, "customer_assistance_end", access.CustomerID); err != nil {
			return web.Fail(err)
		}
		const directory = "/admin/catalog/customers"
		if r.Header.Get("X-Inertia") != "" {
			return inertia.Location(directory)
		}
		return web.Redirect(directory)
	}
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)
	return shoplocale.Redirect(r, "login")
}

func CheckAccess(r *web.Request, next web.Next) *web.Response {
	customer := models.CurrentCustomer(r)
	if grant, assisted := r.Session().Value[string](AssistanceKey); assisted && r.Route().URI != "/customer-access/{grant}" {
		access, valid := CheckAssistance(r, grant, false)
		if !valid || customer == nil || customer.ID != access.CustomerID || customer.AccessVersion != access.Version {
			if err := auth.LogoutCurrentDevice(r); err != nil {
				return web.Fail(err)
			}
			inertia.ClearHistory(r)
			return web.Abort(403)
		}
		_, path := shoplocale.Split(r.Route().URI)
		if r.Method != http.MethodGet && (path == "/account/password" || path == "/account/email") {
			return web.Abort(403)
		}
		r = r.WithContext(adminaccess.WithAssistance(r.Context(), access, services.From(r).ManagedShopID))
	}
	if customer != nil {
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
		RememberDestination(r)
		return shoplocale.Redirect(r, "verification.notice")
	}
	return (auth.RequireVerifiedEmail{}).Handle(r, next)
}

func RequireSignIn(r *web.Request, next web.Next) *web.Response {
	if !r.ExpectsJSON() && !auth.Check(r) {
		RememberDestination(r)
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

// RememberDestination brings the customer back to the current page after signing in.
func RememberDestination(r *web.Request) {
	if r.Method == http.MethodGet && r.HasSession() && strings.HasPrefix(r.URL.Path, "/") && !strings.HasPrefix(r.URL.Path, "//") {
		r.Session().Put(localizedDestination, r.URL.RequestURI())
	}
}

// ForgetDestination drops a remembered page that no longer makes sense to return to.
func ForgetDestination(r *web.Request) {
	r.Session().Forget(localizedDestination)
}

func RedirectAfterAccountAccess(r *web.Request) *web.Response {
	if destination, ok := r.Session().Pull[string](localizedDestination); ok {
		_, path := shoplocale.Split(destination)
		if strings.HasPrefix(path, "/verify-email/") {
			return web.Redirect(destination)
		}
		return web.Redirect(shoplocale.For(r).Path(shoplocale.Current(r), destination))
	}
	if c := models.CurrentCustomer(r); c != nil && shoplocale.For(r).Enabled(c.PreferredLocale) && shoplocale.Current(r) == shoplocale.For(r).Primary {
		r = r.WithContext(shoplocale.With(r.Context(), shoplocale.For(r), shoplocale.For(r).Path(c.PreferredLocale, "/")))
	}
	return auth.RedirectIntendedRoute(shoplocale.RouteName(r, "dashboard"), shoplocale.RouteParams(r)...)
}
