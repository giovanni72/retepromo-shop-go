package sessions

import (
	"errors"
	"log/slog"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/adminsetup"
	"app/support/operationlog"
)

func Create(r *web.Request) *web.Response {
	if user := models.CurrentUser(r); user.CanAccessAdmin() {
		if adminaccess.CurrentSession(r, user) {
			return web.RedirectRoute("dashboard")
		}
		if err := adminaccess.LogoutInvalidSession(r); err != nil {
			return web.Fail(err)
		}
		inertia.ClearHistory(r)
	}

	available, err := adminsetup.Available(r)
	if err != nil {
		return web.Fail(err)
	}
	if available {
		return web.RedirectRoute("setup")
	}
	return authforms.Page(r, "Admin/Login", inertia.Props{"oldEmail": authforms.OldText(r, "email")})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[authforms.Login]()
	if err != nil {
		return web.Fail(err)
	}

	if err := form.CountAttempt(r); err != nil {
		return web.Fail(err)
	}
	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if errors.Is(err, models.ErrAdminCredentialsChanged) || (err == nil && !user.CanAccessAdmin()) {
		return web.Invalid("email", adminaccess.Text(r, "Email o password non valide.", "The email or password is incorrect."))
	}
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}
	r.Session().Forget(adminaccess.SupportKey)
	form.ClearAttempts(r)
	r.Session().Put(adminaccess.SessionVersionKey, user.AdminAccessVersion)

	return auth.RedirectIntendedRoute("dashboard").WithCookie(adminaccess.LocaleCookie(user.AdminLocale))
}

func Destroy(r *web.Request) *web.Response {
	if grant, ok := adminaccess.CurrentSupport(r); ok {
		r = r.WithContext(operationlog.WithSupport(r.Context(), grant.Actor, services.From(r).ManagedShopID, grant.Session))
		if err := auth.LogoutCurrentDevice(r); err != nil {
			return web.Fail(err)
		}
		inertia.ClearHistory(r)
		slog.InfoContext(r, "assistenza terminata", "central_admin", grant.Actor, "owner", grant.Owner)
		return web.Redirect("/admin/support").WithHeader("X-Internal-Support-Actor", strconv.FormatInt(grant.Actor, 10)).With("support_return", grant.ReturnURL)
	}
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)
	return web.RedirectRoute("login")
}
