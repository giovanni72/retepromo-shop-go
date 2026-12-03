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
	"app/handlers/admin/customerfields"
	"app/handlers/admin/dashboard"
	"app/handlers/admin/mediafiles"
	"app/handlers/admin/mediafolders"
	"app/handlers/admin/passwordresetlinks"
	"app/handlers/admin/passwordresets"
	"app/handlers/admin/sessions"
	"app/models"
	"app/support/media"
)

func Admin(route *routing.Router, _ *config.Config) {
	AdminEndpoints(route)
	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

func AdminEndpoints(route *routing.Router) {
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
		route.Post("/logout", sessions.Destroy).Middleware(auth.Authenticate{}).Name("logout")
		route.Middleware(auth.Authenticate{}, web.MiddlewareFunc(requireAdmin)).Group(func(route *routing.Router) {
			route.Get("/", dashboard.Show).Name("dashboard")
			route.Get("/components", components.Index).Name("components")
			route.Get("/settings/customer-fields", customerfields.Edit).Name("settings.customer-fields")
			route.Put("/settings/customer-fields", customerfields.Update)
			adminCatalog(route)
			route.Prefix("/media").Group(func(route *routing.Router) {
				route.Get("/", mediafiles.Index).Name("media")
				route.Get("/files", mediafiles.List)
				route.Post("/files", mediafiles.Store).Limits(web.Limits{Uploads: media.MaxBytes + 64<<10, Files: 1})
				route.Get("/files/{file}", mediafiles.Show)
				route.Put("/files/{file}", mediafiles.Update)
				route.Delete("/files/{file}", mediafiles.Destroy)
				route.Post("/files/{file}/restore", mediafiles.Restore)
				route.Post("/files/{file}/purge", mediafiles.Purge)
				route.Get("/files/{file}/preview", mediafiles.Preview)
				route.Get("/files/{file}/download", mediafiles.Download)
				route.Post("/folders", mediafolders.Store)
				route.Put("/folders/{folder}", mediafolders.Update)
				route.Delete("/folders/{folder}", mediafolders.Destroy)
			})
		})
	})
}

func requireAdmin(r *web.Request, next web.Next) *web.Response {
	if err := auth.Authorize(r, models.AccessAdmin); err != nil {
		return web.Fail(err)
	}

	inertia.EncryptHistory(r)
	return next(r).WithHeader("Cache-Control", "no-store")
}
