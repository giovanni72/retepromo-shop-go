package assistedresets

import (
	"errors"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/operationlog"
)

func GuestOrHandover(r *web.Request, next web.Next) *web.Response {
	if !auth.Check(r) {
		return next(r)
	}
	// The invitation code stays in the URL fragment until the form is submitted.
	if services.From(r).Managed {
		pending, err := db.Table("shop_first_steps").Join("users", "users.id", "=", "shop_first_steps.owner_id").
			WhereEq("assisted", true).WhereEq("users.admin_access_version", 0).Exists(db.Writer(r))
		if err != nil {
			return web.Fail(err)
		}
		if pending {
			return next(r)
		}
	}
	return web.RedirectRoute("dashboard")
}

func Create(r *web.Request) *web.Response {
	return authforms.Page(r, "Admin/AssistedReset", inertia.Props{"codeLength": adminaccess.RecoveryCodeLength})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[authforms.AssistedPassword]()
	if err != nil {
		return web.Fail(err)
	}
	userID, err := adminaccess.ConsumeRecovery(r, form.Token, form.Password)
	if errors.Is(err, adminaccess.ErrRecoveryExpired) || errors.Is(err, models.ErrAdminCredentialsChanged) {
		return web.Invalid("token", adminaccess.Text(r, "Il codice di recupero non è valido o è scaduto.", "The recovery code is invalid or has expired."))
	}
	if err != nil {
		return web.Fail(err)
	}
	if err := operationlog.AdminAccess(r, "admin_assisted_reset", userID); err != nil {
		r.Report(err)
	}
	r.Session().DestroyOtherSessions(strconv.FormatInt(userID, 10))
	if auth.Check(r) {
		if err := auth.LogoutCurrentDevice(r); err != nil {
			return web.Fail(err)
		}
	}
	inertia.ClearHistory(r)
	return web.RedirectRoute("login").With("status", adminaccess.Text(r,
		"Password aggiornata. Accedi con la nuova password.", "Password updated. Sign in with your new password."))
}
