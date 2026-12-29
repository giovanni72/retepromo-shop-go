package routes

import (
	"app/handlers/configurator/mockups"
	"app/handlers/moduleassets"
	"app/handlers/orderdocuments"
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/home"
	"app/handlers/promotions"
	"app/handlers/returns"
	"app/handlers/shop/brands"
	"app/handlers/shop/cartitems"
	"app/handlers/shop/cartmerges"
	"app/handlers/shop/checkoutaddresses"
	"app/handlers/shop/customeraccess"
	"app/handlers/shop/customeractivation"
	"app/handlers/shop/customeraddresses"
	"app/handlers/shop/customerbilling"
	"app/handlers/shop/customeremails"
	"app/handlers/shop/customerpasswords"
	"app/handlers/shop/customers"
	"app/handlers/shop/discovery"
	"app/handlers/shop/health"
	"app/handlers/shop/informationpages"
	"app/handlers/shop/maintenancestatus"
	"app/handlers/shop/orderpayments"
	"app/handlers/shop/orders"
	"app/handlers/shop/passwordresetlinks"
	"app/handlers/shop/passwordresets"
	"app/handlers/shop/paymentstatuses"
	"app/handlers/shop/popupviews"
	"app/handlers/shop/productcustomizations"
	"app/handlers/shop/productprices"
	"app/handlers/shop/products"
	"app/handlers/shop/sessions"
	"app/handlers/shop/verification"
	"app/internal/maintenance"
	"app/internal/shops"
	"app/services"
	"app/support/customerrecords"
	"app/support/customization"
	"app/support/shoplocale"
	"app/support/storefront"
)

func ShopBare(route *routing.Router, _ *config.Config) {
	route.Get("/setup", func(*web.Request) *web.Response { return web.Redirect("/admin/setup") })
	route.Get("/health/live", health.Live).Name("health.live")
	route.Get("/health/ready", health.Ready).Name("health.ready")
	route.Get(maintenance.StatusPath, maintenancestatus.Show)
	route.Get("/robots.txt", discovery.Robots)
	route.Get("/sitemap.xml", discovery.Index)
	route.Get("/sitemap-catalog.xml", discovery.Catalog)
	route.Get("/sitemap-products.xml", discovery.Products)
}

func Shop(route *routing.Router, _ *config.Config) {
	route.Get("/customer-access/{grant}", customeraccess.Show).Middleware(web.MiddlewareFunc(privateNoReferrerPage))
	route.Get("/ai-search", products.SearchVocabulary{}.Index)
	route.Post("/ai-search", products.SearchVocabulary{}.Store).Middleware(middleware.ThrottlePerMinute(12).WithBucket("ai-search"))
	route.Post(shops.ConversationPath, products.AssistantConversation{}.Store).Middleware(middleware.ThrottlePerMinute(12).WithBucket("assistant-conversation"))
	route.Post("/assistant/recommendations", products.AssistantRecommendations{}.Store).Middleware(web.MiddlewareFunc(privateCustomerPage), middleware.ThrottlePerMinute(12).WithBucket("assistant-recommendations"))
	route.Post("/popup-views", popupviews.Store).Middleware(middleware.ThrottlePerMinute(60).WithBucket("popup-views"))
	route.Get("/mockup", mockups.Show).Middleware(web.MiddlewareFunc(privateNoReferrerPage), web.MiddlewareFunc(requireConfigurator))
	route.Get("/mockup/files/{file}", mockups.Download).Middleware(web.MiddlewareFunc(privateNoReferrerPage), web.MiddlewareFunc(requireConfigurator))
	route.Post("/mockup", mockups.Respond).Middleware(web.MiddlewareFunc(privateNoReferrerPage), middleware.ThrottlePerMinute(20).WithBucket("mockup-review"), web.MiddlewareFunc(configuratorAvailable))
	route.Get("/module-assets/product-configurator/{digest}/{file}", moduleassets.Show)
	route.Get("/catalog-media/{file}/{size}", products.Image)
	surfaces := []*routing.Router{route}
	for _, code := range shoplocale.Codes() {
		surfaces = append(surfaces, route.Prefix("/"+code).Name(code+"."))
	}
	surfaces = append(surfaces, route.Prefix("/l/{language}").Where("language", shoplocale.Dynamic).Name("regional."))
	for _, surface := range surfaces {
		surface.Middleware(web.MiddlewareFunc(storefront.Localized)).Group(shopPublicRoutes)
	}

	route.Fallback(func(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) })
}

func shopPublicRoutes(route *routing.Router) {
	route.Get("/", home.Show).Name("home")
	route.Get("/products", products.Index)
	route.Get("/assistant/products", products.AssistantProducts{}.Index).Middleware(web.MiddlewareFunc(privateCustomerPage), middleware.ThrottlePerMinute(40).WithBucket("assistant-catalog"))
	route.Get("/assistant/products/{slug}", products.AssistantProducts{}.Show).Middleware(web.MiddlewareFunc(privateCustomerPage), middleware.ThrottlePerMinute(40).WithBucket("assistant-variants"))
	route.Get("/search-suggestions", products.SearchSuggestions{}.Index).Middleware(web.MiddlewareFunc(privateCustomerPage), middleware.ThrottlePerMinute(90).WithBucket("search-suggestions"))
	route.Get("/search", products.StartSearch)
	route.Get("/search/{term...}", products.SearchResults)
	route.Get("/catalog", products.RedirectCatalog)
	route.Get("/catalog/{slug}", products.Category)
	route.Get("/brands", brands.Index)
	route.Get("/brands/{slug}", products.Brand)
	route.Get("/products/{slug}", products.Show)
	route.Get("/products/{slug}/configure/{digest}", products.Configure).Middleware(web.MiddlewareFunc(privateCustomerPage), web.MiddlewareFunc(requireConfigurator))
	route.Post("/products/{slug}/configure/{digest}", products.Configure).Middleware(web.MiddlewareFunc(privateCustomerPage), web.MiddlewareFunc(requireConfigurator))
	route.Post("/cart/configurations/{digest}", cartitems.StoreConfiguration).Middleware(web.MiddlewareFunc(requireConfigurator)).Limits(web.Limits{Uploads: 26 << 20})
	route.Post("/products/{slug}/quote.pdf", productcustomizations.Document).Middleware(web.MiddlewareFunc(privateCustomerPage), middleware.ThrottlePerMinute(30).WithBucket("product-document"))
	route.Post("/products/{slug}/quote", productcustomizations.Quote).Middleware(web.MiddlewareFunc(privateCustomerPage), web.MiddlewareFunc(requireConfigurator))
	route.Get("/products/{slug}/customizations", productcustomizations.Show).Middleware(web.MiddlewareFunc(privateCustomerPage), web.MiddlewareFunc(requireConfigurator))
	route.Get("/products/{slug}/price", productprices.Show).Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Post("/products/{slug}/price", productprices.Store).Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Get("/pages/{slug}", informationpages.Show)
	route.Get("/promotions", promotions.Index)
	shopCustomerRoutes(route)
}

func shopCustomerRoutes(route *routing.Router) {
	route.Post("/cart/document", cartitems.Document).Middleware(web.MiddlewareFunc(privateCustomerPage), middleware.ThrottlePerMinute(30).WithBucket("cart-document"))
	route.Get("/cart", cartitems.Index).Name("cart")
	route.Get("/checkout", cartitems.Checkout).Name("checkout").Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Post("/checkout", cartitems.SubmitDetailsForm).Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Post("/checkout/methods", cartitems.SaveMethods).Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Post("/checkout/guest-details", cartitems.SaveGuest).Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Post("/checkout/guest-orders", cartitems.PlaceGuest).Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Post("/checkout/receipt/{order}/returns", returns.Guest.Store).Middleware(web.MiddlewareFunc(privateCustomerPage), middleware.ThrottlePerMinute(10).WithBucket("open-returns"))
	route.Post("/checkout/receipt/{order}/returns/{return}", returns.Guest.Update).Middleware(web.MiddlewareFunc(privateCustomerPage), middleware.ThrottlePerMinute(20).WithBucket("return-replies"))
	route.Get("/checkout/receipt/{order}/returns/photos/{event}", returns.Guest.Photo).Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Get("/checkout/receipt/{order}/proof/{file}", mockups.Guest.Show).Middleware(web.MiddlewareFunc(privateNoReferrerPage), web.MiddlewareFunc(requireConfigurator))
	route.Post("/checkout/receipt/{order}/proof", mockups.Guest.Store).Middleware(web.MiddlewareFunc(privateNoReferrerPage), middleware.ThrottlePerMinute(20).WithBucket("mockup-review"), web.MiddlewareFunc(configuratorAvailable))
	route.Get("/checkout/receipt/{order}/documents/{document}", orderdocuments.Guest.Show).Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Get("/checkout/receipt/{order}/pdf", orderdocuments.Guest.PDF).Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Get("/checkout/receipt/{order}", cartitems.GuestReceipt).Name("checkout.receipt").Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Post("/checkout/receipt/{order}/payment", orderpayments.Guest.Store).Middleware(web.MiddlewareFunc(privateCustomerPage))
	route.Get("/checkout/receipt/{order}/payment", orderpayments.Guest.Create).Name("checkout.receipt.payment").Middleware(web.MiddlewareFunc(privateNoReferrerPage))
	route.Post("/checkout/receipt/{order}/payment/session", orderpayments.Guest.Session).Middleware(
		web.MiddlewareFunc(privateNoReferrerPage), middleware.ThrottlePerMinute(16).WithBucket("shop-payment-session"))
	route.Get("/checkout/receipt/{order}/payment-status", paymentstatuses.ShowGuest).Middleware(web.MiddlewareFunc(privateCustomerPage))

	route.Post("/cart/items", cartitems.Store)
	route.Post("/cart/configurations", cartitems.StoreConfiguration).Middleware(web.MiddlewareFunc(requireConfigurator)).Limits(web.Limits{Uploads: 26 << 20})
	route.Put("/cart/coupon", cartitems.UpdateCoupon)
	route.Put("/cart/items/{item}", cartitems.Update)
	route.Delete("/cart/items/{item}", cartitems.Destroy)
	route.Middleware(web.MiddlewareFunc(customerrecords.GuestOnly)).Group(func(route *routing.Router) {
		registrationLimit := middleware.ThrottlePerMinute(5).WithBucket("shop-register")
		registrationValidationLimit := middleware.ThrottlePerMinute(30).WithBucket("shop-register-validation")
		route.Get("/register", customers.Create).Name("register")
		route.Post("/register", customers.Store).Precognitive().
			Middleware(web.MiddlewareFunc(privateCustomerPage), web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
				if r.IsPrecognitive() {
					return registrationValidationLimit.Handle(r, next)
				}
				return registrationLimit.Handle(r, next)
			}))
		route.Post("/register/fields", customers.RefreshFields).Middleware(web.MiddlewareFunc(privateCustomerPage))
		route.Get("/register/confirmation", customeractivation.Create).Name("registration.confirmation").
			Middleware(web.MiddlewareFunc(privateCustomerPage))
		route.Post("/register/confirmation", customeractivation.Resend).
			Middleware(middleware.ThrottlePerMinute(5).WithBucket("shop-activation-resend"), web.MiddlewareFunc(privateCustomerPage))
		route.Get("/register/activation/{token}", customeractivation.Show).
			Middleware(web.MiddlewareFunc(privateNoReferrerPage))
		route.Post("/register/activation", customeractivation.Store).
			Middleware(middleware.ThrottlePerMinute(8).WithBucket("shop-activation"), web.MiddlewareFunc(privateNoReferrerPage))
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("shop-login"))
		route.Get("/forgot-password", passwordresetlinks.Create).Name("password.request")
		route.Post("/forgot-password", passwordresetlinks.Store).
			Middleware(middleware.ThrottlePerMinute(5).WithBucket("shop-password-link"))
		route.Get("/reset-password/{token}", passwordresets.Create).Name("password.reset")
		route.Post("/reset-password", passwordresets.Store).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("shop-password-reset"))
		route.Get("/account/reset", passwordresets.CreateAssisted).Name("password.assisted").
			Middleware(web.MiddlewareFunc(privateNoReferrerPage))
		route.Post("/account/reset", passwordresets.StoreAssisted).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("shop-password-reset"), web.MiddlewareFunc(privateNoReferrerPage))
	})

	route.Middleware(web.MiddlewareFunc(customerrecords.RequireSignIn)).Group(func(route *routing.Router) {
		accountCredentials := middleware.ThrottlePerMinute(6).WithBucket("shop-account-credentials")
		route.Post("/cart/merge", cartmerges.Store).Middleware(web.MiddlewareFunc(privateCustomerPage))
		route.Post("/logout", sessions.Destroy).Name("logout")
		route.Post("/checkout/details", cartitems.SaveAccountDetails).
			Middleware(web.MiddlewareFunc(customerrecords.RequireAccountAccess), web.MiddlewareFunc(privateCustomerPage))
		route.Get("/checkout/addresses/{address}", cartitems.AddressDetails).
			Middleware(web.MiddlewareFunc(customerrecords.RequireAccountAccess), web.MiddlewareFunc(privateCustomerPage))
		route.Post("/checkout/orders", orders.Store).
			Middleware(web.MiddlewareFunc(customerrecords.RequireAccountAccess), web.MiddlewareFunc(privateCustomerPage))
		route.Get("/verify-email", verification.Create).Name("verification.notice").
			Middleware(web.MiddlewareFunc(privateCustomerPage))
		route.Get("/verify-email/{id}/{hash}", verification.Store).Name("verification.verify").
			Middleware(middleware.ThrottlePerMinute(6).WithBucket("shop-email-verification"),
				web.MiddlewareFunc(privateCustomerPage))
		route.Post("/verify-email", verification.Resend).
			Middleware(middleware.ThrottlePerMinute(3).WithBucket("shop-email-verification-link"))
		route.Get("/account/email", customeremails.Create).Middleware(web.MiddlewareFunc(privateCustomerPage))
		route.Post("/account/email", customeremails.Store).Middleware(accountCredentials, web.MiddlewareFunc(privateCustomerPage))
		route.Prefix("/account").Middleware(web.MiddlewareFunc(customerrecords.RequireAccountAccess), web.MiddlewareFunc(privateCustomerPage)).Group(func(route *routing.Router) {
			route.Get("/", customers.Show).Name("dashboard")
			route.Get("/orders", orders.Index).Name("customer.orders")
			route.Post("/orders/{order}/returns", returns.Account.Store).Middleware(web.MiddlewareFunc(privateCustomerPage), middleware.ThrottlePerMinute(10).WithBucket("open-returns"))
			route.Post("/orders/{order}/returns/{return}", returns.Account.Update).Middleware(web.MiddlewareFunc(privateCustomerPage), middleware.ThrottlePerMinute(20).WithBucket("return-replies"))
			route.Get("/orders/{order}/returns/photos/{event}", returns.Account.Photo).Middleware(web.MiddlewareFunc(privateCustomerPage))
			route.Get("/orders/{order}/proof/{file}", mockups.Account.Show).Middleware(web.MiddlewareFunc(privateNoReferrerPage), web.MiddlewareFunc(requireConfigurator))
			route.Post("/orders/{order}/proof", mockups.Account.Store).Middleware(web.MiddlewareFunc(privateNoReferrerPage), middleware.ThrottlePerMinute(20).WithBucket("mockup-review"), web.MiddlewareFunc(configuratorAvailable))
			route.Get("/orders/{order}/documents/{document}", orderdocuments.Account.Show).Middleware(web.MiddlewareFunc(privateCustomerPage))
			route.Get("/orders/{order}/pdf", orderdocuments.Account.PDF).Middleware(web.MiddlewareFunc(privateCustomerPage))
			route.Get("/orders/{order}", orders.Show).Name("customer.orders.show")
			route.Post("/orders/{order}/payment", orderpayments.Account.Store)
			route.Get("/orders/{order}/payment", orderpayments.Account.Create).Name("customer.orders.show.payment").Middleware(web.MiddlewareFunc(privateNoReferrerPage))
			route.Post("/orders/{order}/payment/session", orderpayments.Account.Session).Middleware(
				web.MiddlewareFunc(privateNoReferrerPage), middleware.ThrottlePerMinute(16).WithBucket("shop-payment-session"))
			route.Get("/orders/{order}/payment-status", paymentstatuses.ShowAccount)
			route.Get("/profile", customers.Edit).Name("customer.profile")
			route.Put("/profile", customers.Update)
			route.Put("/profile/fields", customers.RefreshProfileFields)
			route.Get("/password", customerpasswords.Create)
			route.Post("/password", customerpasswords.Store).Middleware(accountCredentials)
			route.Get("/addresses", customeraddresses.Index).Name("customer.addresses")
			route.Get("/addresses/create", customeraddresses.Create)
			route.Post("/addresses", customeraddresses.Store).Precognitive()
			route.Get("/addresses/{address}/edit", customeraddresses.Edit)
			route.Post("/addresses/{address}/use", checkoutaddresses.Store)
			route.Put("/addresses/{address}", customeraddresses.Update).Precognitive()
			route.Delete("/addresses/{address}", customeraddresses.Destroy)
			route.Get("/billing", customerbilling.Edit)
			route.Put("/billing", customerbilling.Update)
		})
	})

}

func configuratorAvailable(r *web.Request, next web.Next) *web.Response {
	switch services.From(r).ConfiguratorState(r) {
	case customization.Ready:
		return next(r)
	case customization.Incompatible, customization.Unreachable:
		return web.Abort(http.StatusServiceUnavailable)
	default:
		return web.Abort(http.StatusNotFound)
	}
}

func requireConfigurator(r *web.Request, next web.Next) *web.Response {
	return configuratorAvailable(r, func(r *web.Request) *web.Response {
		if digest := r.PathValue("digest"); digest != "" {
			views := services.From(r).ConfiguratorViews()
			if views == nil || digest != views.Digest {
				return web.Abort(http.StatusConflict)
			}
		} else if r.Method != http.MethodGet && r.Method != http.MethodHead {
			views := services.From(r).ConfiguratorViews()
			requested := r.Header.Get("X-Configurator-Version")
			if views != nil && requested != views.Digest || views == nil && requested != "" {
				return web.Abort(http.StatusConflict)
			}
		}
		return next(r)
	})
}

func privateCustomerPage(r *web.Request, next web.Next) *web.Response {
	inertia.EncryptHistory(r)
	response := next(r).WithHeader("Cache-Control", "no-store")
	if response.Header.Get("Referrer-Policy") == "" {
		response.WithHeader("Referrer-Policy", "same-origin")
	}
	return response
}

func privateNoReferrerPage(r *web.Request, next web.Next) *web.Response {
	return privateCustomerPage(r, next).WithHeader("Referrer-Policy", "no-referrer")
}
