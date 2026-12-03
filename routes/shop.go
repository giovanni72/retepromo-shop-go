package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/home"
	"app/handlers/promotions"
	"app/handlers/shop/customeraddresses"
	"app/handlers/shop/customerbilling"
	"app/handlers/shop/customers"
	"app/handlers/shop/passwordresetlinks"
	"app/handlers/shop/passwordresets"
	"app/handlers/shop/products"
	"app/handlers/shop/sessions"
	"app/handlers/shop/verification"
)

func Shop(route *routing.Router, _ *config.Config) {
	route.Get("/", home.Show).Name("home")
	route.Get("/products", products.Index)
	route.Get("/products/{slug}", products.Show)
	route.Get("/catalog-media/{file}/{size}", products.Image)
	route.Get("/promotions", promotions.Index)

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/register", customers.Create).Name("register")
		route.Post("/register", customers.Store).
			Middleware(middleware.ThrottlePerMinute(5).WithBucket("shop-register"))
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("shop-login"))
		route.Get("/forgot-password", passwordresetlinks.Create).Name("password.request")
		route.Post("/forgot-password", passwordresetlinks.Store).
			Middleware(middleware.ThrottlePerMinute(5).WithBucket("shop-password-link"))
		route.Get("/reset-password/{token}", passwordresets.Create).Name("password.reset")
		route.Post("/reset-password", passwordresets.Store).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("shop-password-reset"))
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", sessions.Destroy).Name("logout")
		route.Get("/verify-email", verification.Create).Name("verification.notice").
			Middleware(web.MiddlewareFunc(privateCustomerPage))
		route.Get("/verify-email/{id}/{hash}", verification.Store).Name("verification.verify").
			Middleware(middleware.ThrottlePerMinute(6).WithBucket("shop-email-verification"),
				web.MiddlewareFunc(privateCustomerPage))
		route.Post("/verify-email", verification.Resend).
			Middleware(middleware.ThrottlePerMinute(3).WithBucket("shop-email-verification-link"))
		route.Prefix("/account").Middleware(auth.RequireVerifiedEmail{}, web.MiddlewareFunc(privateCustomerPage)).Group(func(route *routing.Router) {
			route.Get("/", customers.Show).Name("dashboard")
			route.Get("/profile", customers.Edit)
			route.Put("/profile", customers.Update)
			route.Get("/addresses", customeraddresses.Index).Name("customer.addresses")
			route.Get("/addresses/create", customeraddresses.Create)
			route.Post("/addresses", customeraddresses.Store)
			route.Get("/addresses/{address}/edit", customeraddresses.Edit)
			route.Put("/addresses/{address}", customeraddresses.Update)
			route.Delete("/addresses/{address}", customeraddresses.Destroy)
			route.Get("/billing", customerbilling.Edit)
			route.Put("/billing", customerbilling.Update)
		})
	})

	route.Fallback(func(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) })
}

func privateCustomerPage(r *web.Request, next web.Next) *web.Response {
	inertia.EncryptHistory(r)
	return next(r).WithHeader("Cache-Control", "no-store").WithHeader("Referrer-Policy", "same-origin")
}
