package sessions

import (
	"log/slog"
	"net/http"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/operationlog"
)

type Support struct{}

type supportInput struct {
	Token string `json:"token"`
}

func (f *supportInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Token, rule.Required, rule.Max(128)))
}

func (Support) Create(r *web.Request) *web.Response {
	if !services.From(r).Managed {
		return web.Abort(http.StatusNotFound)
	}
	return inertia.Render("Admin/Support", inertia.Props{
		"csrfToken": r.Session().Token(),
		"returnUrl": r.Session().Get("support_return"),
	}).
		WithHeader("Cache-Control", "no-store").
		WithHeader("Referrer-Policy", "no-referrer")
}

func (Support) Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.Managed {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Validate[supportInput]()
	if err != nil {
		return web.Fail(err)
	}
	grant, owner, err := adminaccess.RedeemSupport(r, input.Token)
	if err != nil {
		return web.Fail(err)
	}
	if owner == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.LogoutCurrentDevice(r); err != nil {
		return web.Fail(err)
	}
	r = r.WithContext(operationlog.WithSupport(r.Context(), grant.Actor, services.From(r).ManagedShopID, grant.Session))
	if err := auth.Login(r, owner, false); err != nil {
		return web.Fail(err)
	}
	r.Session().Put(adminaccess.SessionVersionKey, owner.AdminAccessVersion)
	r.Session().Put(adminaccess.SupportKey, grant)
	inertia.ClearHistory(r)
	slog.InfoContext(r, "assistenza avviata", "central_admin", grant.Actor, "shop", svc.ManagedShopID, "owner", owner.ID)
	return web.JSON(map[string]bool{"ok": true}).WithHeader("X-Internal-Support-Actor", strconv.FormatInt(grant.Actor, 10)).
		WithHeader("Cache-Control", "no-store")
}
