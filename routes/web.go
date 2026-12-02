package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/admin/components"
	"app/handlers/admin/dashboard"
	"app/handlers/admin/passwordresetlinks"
	"app/handlers/admin/passwordresets"
	"app/handlers/admin/sessions"
	"app/handlers/promotions"
	"app/handlers/welcome"
	"app/models"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show)
	route.Get("/promotions", promotions.Index)

	route.Prefix("/admin").Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("admin-login"))
		route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
			route.Get("/forgot-password", passwordresetlinks.Create).Name("password.request")
			route.Post("/forgot-password", passwordresetlinks.Store).
				Middleware(middleware.ThrottlePerMinute(5).WithBucket("admin-password-link"))
			route.Get("/reset-password/{token}", passwordresets.Create).Name("password.reset")
			route.Post("/reset-password", passwordresets.Store).
				Middleware(middleware.ThrottlePerMinute(10).WithBucket("admin-password-reset"))
		})
		route.Post("/logout", sessions.Destroy).Middleware(auth.Authenticate{}).Name("admin.logout")
		route.Middleware(auth.Authenticate{}, web.MiddlewareFunc(requireAdmin)).Group(func(route *routing.Router) {
			route.Get("/", dashboard.Show).Name("dashboard")
			route.Get("/components", components.Index).Name("admin.components")
		})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

func requireAdmin(r *web.Request, next web.Next) *web.Response {
	if err := auth.Authorize(r, models.AccessAdmin); err != nil {
		return web.Fail(err)
	}

	inertia.EncryptHistory(r)
	return next(r).WithHeader("Cache-Control", "no-store")
}
