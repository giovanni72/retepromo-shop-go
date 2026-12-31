package routes

import (
	"app/handlers/admin/paymentconnections"
	"app/handlers/admin/shops"
	"app/handlers/configurator/mockups"
	"app/handlers/moduleassets"
	"app/handlers/orderdocuments"
	"app/services"
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/admin/accesslanguage"
	"app/handlers/admin/accountavatars"
	"app/handlers/admin/accountlocales"
	"app/handlers/admin/accountpasswords"
	"app/handlers/admin/accounts"
	"app/handlers/admin/administrators"
	"app/handlers/admin/artworksettings"
	"app/handlers/admin/assistedresets"
	"app/handlers/admin/components"
	"app/handlers/admin/customerfields"
	"app/handlers/admin/dashboard"
	"app/handlers/admin/diagnostics"
	"app/handlers/admin/emailsettings"
	"app/handlers/admin/errorlogs"
	"app/handlers/admin/homebanners"
	"app/handlers/admin/homepages"
	"app/handlers/admin/informationpages"
	"app/handlers/admin/koalaftpsettings"
	"app/handlers/admin/koalasettings"
	"app/handlers/admin/mediacopies"
	"app/handlers/admin/mediafiles"
	"app/handlers/admin/mediafolders"
	"app/handlers/admin/mediamaintenance"
	"app/handlers/admin/moduleoperations"
	"app/handlers/admin/modulepackageapprovals"
	"app/handlers/admin/modulepackages"
	"app/handlers/admin/modulepublishers"
	"app/handlers/admin/modulereadiness"
	"app/handlers/admin/moduleretries"
	"app/handlers/admin/modules"
	"app/handlers/admin/operationevents"
	"app/handlers/admin/orderdraftconfigurations"
	"app/handlers/admin/orderdraftimages"
	"app/handlers/admin/orderdrafts"
	"app/handlers/admin/ordernotes"
	"app/handlers/admin/orderpayments"
	"app/handlers/admin/orderprogress"
	"app/handlers/admin/orders"
	"app/handlers/admin/orderstatuses"
	"app/handlers/admin/passwordresetlinks"
	"app/handlers/admin/passwordresets"
	"app/handlers/admin/popups"
	"app/handlers/admin/regionalsettings"
	"app/handlers/admin/registrationsettings"
	"app/handlers/admin/roles"
	"app/handlers/admin/searchsettings"
	"app/handlers/admin/seo"
	"app/handlers/admin/sessions"
	"app/handlers/admin/setup"
	"app/handlers/admin/storeidentity"
	"app/handlers/admin/storelanguages"
	"app/handlers/admin/storepresentation"
	"app/handlers/admin/storesettings"
	"app/handlers/admin/suppliers"
	"app/handlers/admin/translations"
	"app/handlers/admin/updatechecks"
	"app/handlers/admin/updaterequests"
	"app/handlers/admin/updates"
	"app/handlers/returns"
	"app/handlers/shop/productcustomizations"
	"app/handlers/shop/products"

	"app/models"
	"app/support/adminaccess"
	"app/support/media"
	"app/support/operationlog"
)

func Admin(route *routing.Router, _ *config.Config) {
	AdminEndpoints(route)
	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

func AdminEndpoints(route *routing.Router) {
	route.Prefix("/admin").Group(func(route *routing.Router) {
		route.Get("/support", sessions.Support{}.Create)
		route.Post("/support", sessions.Support{}.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("admin-support"))
		route.Get("/branding/{asset}", storeidentity.BrandImage{}.Show)
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("admin-login"))
		route.Get("/setup", setup.Create).Name("setup")
		route.Post("/setup", setup.Store).
			Middleware(middleware.ThrottlePerMinute(10).WithBucket("admin-setup"))
		route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
			route.Post("/language", accesslanguage.Store)
			route.Get("/forgot-password", passwordresetlinks.Create).Name("password.request")
			route.Post("/forgot-password", passwordresetlinks.Store).
				Middleware(middleware.ThrottlePerMinute(5).WithBucket("admin-password-link"))
			route.Get("/reset-password/{token}", passwordresets.Create).Name("password.reset")
			route.Post("/reset-password", passwordresets.Store).
				Middleware(middleware.ThrottlePerMinute(10).WithBucket("admin-password-reset"))
		})
		route.Middleware(web.MiddlewareFunc(assistedresets.GuestOrHandover)).Group(func(route *routing.Router) {
			route.Get("/reset", assistedresets.Create).Name("password.assisted")
			route.Post("/reset", assistedresets.Store).
				Middleware(middleware.ThrottlePerMinute(10).WithBucket("admin-assisted-reset"))
		})
		route.Post("/logout", sessions.Destroy).Middleware(auth.Authenticate{}).Name("logout")
		route.Middleware(auth.Authenticate{}, web.MiddlewareFunc(requireAdmin)).Group(func(route *routing.Router) {
			owner := web.MiddlewareFunc(adminaccess.RequireOwner)
			route.Get("/payment-connections", paymentconnections.Index).Middleware(owner)
			route.Post("/payment-connections", paymentconnections.Store).Middleware(owner, middleware.ThrottlePerMinute(10).WithBucket("owner-payments"))
			route.Middleware(owner, web.MiddlewareFunc(requireNetwork)).Group(func(route *routing.Router) {
				route.Get("/settings/ai", shops.AI{}.Edit)
				route.Get("/content/templates", informationpages.Templates{}.Index)
				route.Post("/content/templates", informationpages.Templates{}.Store).Limits(web.Limits{Body: 512 << 10})
				route.Get("/plans", shops.Plans{}.Index)
				route.Get("/plans/history", shops.PlanHistory{}.Index)
				route.Post("/plans", shops.Plans{}.Store).Limits(web.Limits{Body: 128 << 10}).Middleware(middleware.ThrottlePerMinute(30).WithBucket("central-plans"))
				createLimit := middleware.ThrottlePerMinute(5).WithBucket("central-store")
				route.Get("/shops", shops.Index)
				route.Get("/shops/guide", shops.Guide{}.Show)
				route.Get("/shops/recommendation", shops.Recommendations{}.Index).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-recommendation"))
				route.Post("/shops/remote", shops.RemoteOperations{}.Store).Middleware(middleware.ThrottlePerMinute(12).WithBucket("central-remote"))
				route.Get("/shops/directory", shops.Directory{}.Index)
				route.Get("/shops/samples", shops.Samples{}.Index)
				route.Get("/shops/archives", shops.Archives{}.Index)
				route.Post("/shops/archives/purge", shops.Archives{}.Destroy).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-purge"))
				route.Post("/shops/node-updates", shops.NodeUpdates{}.Store).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-node-updates"))
				route.Post("/shops/placement-checks", shops.PlacementChecks{}.Store).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-placement-checks"))
				route.Post("/shops/transfers", shops.Transfers{}.Store).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-transfers"))
				route.Get("/shops/installations", shops.Installations{}.Index)
				route.Post("/shops/installations", shops.Installations{}.Store).Timeout(2 * time.Minute).Limits(web.Limits{Body: 32 << 10}).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-installations"))
				route.Post("/shops/nodes", shops.Nodes{}.Store).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-nodes"))
				route.Put("/shops/nodes", shops.Nodes{}.Update).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-nodes"))
				route.Delete("/shops/nodes", shops.Nodes{}.Destroy).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-nodes"))
				route.Post("/shops/offer", shops.Offers{}.Store).Limits(web.Limits{Body: 128 << 10})
				route.Get("/shops/contract-history", shops.ContractRecords{}.Index)
				route.Post("/shops/contracts", shops.Contracts{}.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-contract"))
				route.Get("/shops/media-space", shops.MediaUsage{}.Index)
				route.Get("/shops/resources", shops.ResourceUsage{}.Show).Middleware(middleware.ThrottlePerMinute(30).WithBucket("central-resources"))
				route.Get("/shops/usage", shops.MediaUsage{}.Show).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-usage"))
				route.Get("/shops/ai", shops.AI{}.Show)
				route.Put("/shops/ai", shops.AI{}.Update).Limits(web.Limits{Body: 8 << 10}).Middleware(middleware.ThrottlePerMinute(6).WithBucket("central-ai"))
				route.Post("/shops/ai/preview", shops.AIPreview{}.Store).Limits(web.Limits{Body: 8 << 10}).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-ai-preview"))
				route.Put("/shops/ssr", shops.Rendering{}.Update).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-ssr"))
				route.Put("/shops/storefront", shops.Storefront{}.Update).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-storefront"))
				route.Post("/shops/health", shops.Health{}.Store).Middleware(middleware.ThrottlePerMinute(30).WithBucket("central-health"))
				route.Post("/shops/storage-connections", shops.StorageConnections{}.Store).Timeout(16 * time.Minute).Limits(web.Limits{Body: 8 << 10}).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-storage-connections"))
				route.Post("/shops/storage-authorizations", shops.StorageAuthorizations{}.Store).Timeout(6 * time.Minute).Limits(web.Limits{Body: 8 << 10}).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-storage-authorizations"))
				route.Post("/shops/storage-accounts", shops.StorageAccounts{}.Store).Timeout(6 * time.Minute).Limits(web.Limits{Body: 8 << 10}).Middleware(middleware.ThrottlePerMinute(12).WithBucket("central-storage-accounts"))
				route.Put("/shops/backup-policy", shops.BackupPolicies{}.Update).Limits(web.Limits{Body: 8 << 10}).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-backup-policy"))
				route.Get("/shops/backups", shops.Backups{}.Show)
				route.Delete("/shops/backups", shops.Backups{}.Destroy).Limits(web.Limits{Body: 1024})
				route.Post("/shops/backups", shops.Backups{}.Store).Limits(web.Limits{Body: 8192}).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-backup"))
				route.Get("/shops/activity", shops.Activity{}.Index)
				route.Get("/shops/integrity", shops.Integrity{}.Index)
				route.Get("/shops/database-history", shops.DatabaseHistory{}.Index)
				route.Get("/shops/modules", shops.Modules{}.Index)
				route.Post("/shops/modules", shops.Modules{}.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-shop-modules"))
				route.Post("/shops/deletions", shops.Deletions{}.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-shop-deletions"))
				route.Post("/shops/catalog", shops.Catalog{}.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-catalog-access"))
				route.Post("/shops", shops.Store).Middleware(createLimit)
				route.Post("/shops/progress", shops.Provisions{}.Show)
				route.Post("/shops/restarts", shops.Restarts{}.Store).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-restart"))
				route.Post("/shops/support", shops.Support{}.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-support"))
				route.Post("/shops/setup-access", shops.SetupAccess{}.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("central-setup-access"))
				route.Post("/shops/handovers", shops.Handovers{}.Store).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-handover"))
				route.Post("/shops/setup-codes", shops.SetupCodes{}.Store).Middleware(middleware.ThrottlePerMinute(5).WithBucket("central-setup-code"))
			})
			route.Get("/", dashboard.Show).Name("dashboard")
			route.Get("/first-steps", dashboard.FirstSteps{}.Show).Middleware(owner)
			route.Post("/first-steps", dashboard.FirstSteps{}.Store).Middleware(owner)
			accountCredentials := middleware.ThrottlePerMinute(6).WithBucket("admin-account-credentials")
			route.Get("/account", accounts.Edit).Name("account")
			route.Put("/account", accounts.Update).Middleware(accountCredentials)
			route.Put("/account/password", accountpasswords.Update).Middleware(accountCredentials)
			route.Put("/account/language", accountlocales.Update)
			route.Get("/account/avatar", accountavatars.Show)
			route.Post("/account/avatar", accountavatars.Store).
				Limits(web.Limits{Uploads: media.AdminAvatarMaxBytes + 64<<10, Files: 1})
			route.Post("/account/avatar/media", accountavatars.StoreMedia)
			route.Delete("/account/avatar", accountavatars.Destroy)
			route.Get("/settings/administrators", administrators.Index).Middleware(adminaccess.RequireAny(adminaccess.UsersRead)).Name("settings.administrators")
			route.Post("/settings/administrators", administrators.Store).Middleware(adminaccess.RequireAny(adminaccess.UsersWrite))
			route.Put("/settings/administrators/{administrator}", administrators.Update).Middleware(adminaccess.RequireAny(adminaccess.UsersWrite))
			route.Get("/settings/roles", roles.Index).Middleware(adminaccess.RequireAny(adminaccess.RolesRead)).Name("settings.roles")
			route.Post("/settings/roles", roles.Store).Middleware(adminaccess.RequireAny(adminaccess.RolesWrite))
			route.Put("/settings/roles/{role}", roles.Update).Middleware(adminaccess.RequireAny(adminaccess.RolesWrite))
			route.Delete("/settings/roles/{role}", roles.Destroy).Middleware(adminaccess.RequireAny(adminaccess.RolesWrite))
			route.Get("/components", components.Index).Middleware(adminaccess.RequireAny(adminaccess.OperationsRead)).Name("components")
			route.Get("/module-assets/product-configurator/{digest}/{file}", moduleassets.Admin).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead, adminaccess.OperationsRead, adminaccess.ProductsRead, adminaccess.SettingsRead))
			route.Middleware(web.MiddlewareFunc(localManagement)).Group(func(route *routing.Router) {
				route.Get("/modules", modules.Index).Middleware(adminaccess.RequireAny(adminaccess.OperationsRead)).Name("modules")
				route.Post("/modules/operations", moduleoperations.Store).
					Middleware(web.MiddlewareFunc(adminaccess.RequireOwner), middleware.ThrottlePerMinute(6).WithBucket("admin-module-operation"))
				route.Post("/modules/operations/retry", moduleretries.Store).
					Middleware(web.MiddlewareFunc(adminaccess.RequireOwner), middleware.ThrottlePerMinute(6).WithBucket("admin-module-retry"))
				route.Post("/modules/packages", modulepackages.Store).
					Middleware(web.MiddlewareFunc(adminaccess.RequireOwner), middleware.ThrottlePerMinute(4).WithBucket("admin-module-package")).
					Limits(modulepackages.UploadLimits())
				route.Post("/modules/packages/approval", modulepackageapprovals.Store).
					Middleware(web.MiddlewareFunc(adminaccess.RequireOwner), middleware.ThrottlePerMinute(6).WithBucket("admin-module-approval"))
				route.Post("/modules/publishers", modulepublishers.Store).
					Middleware(web.MiddlewareFunc(adminaccess.RequireOwner), middleware.ThrottlePerMinute(6).WithBucket("admin-module-publisher"))
				route.Delete("/modules/publishers/{fingerprint}", modulepublishers.Destroy).
					Middleware(web.MiddlewareFunc(adminaccess.RequireOwner), middleware.ThrottlePerMinute(6).WithBucket("admin-module-publisher"))
				route.Put("/modules/readiness", modulereadiness.Update).
					Middleware(web.MiddlewareFunc(adminaccess.RequireOwner), middleware.ThrottlePerMinute(6).WithBucket("admin-module-readiness"))
			})
			route.Get("/diagnostics", diagnostics.Show).Middleware(adminaccess.RequireAny(adminaccess.OperationsRead)).Name("diagnostics")
			route.Post("/diagnostics/purchases", diagnostics.Purchases{}.Store).Middleware(adminaccess.RequireAny(adminaccess.OperationsRead), middleware.ThrottlePerMinute(6).WithBucket("admin-purchase-check"))
			route.Get("/diagnostics/products", diagnostics.Products{}.Index).Middleware(adminaccess.RequireAny(adminaccess.OperationsRead), adminaccess.RequireAny(adminaccess.ProductsRead))
			route.Post("/diagnostics/preview", diagnostics.Preview{}.Store).Middleware(adminaccess.RequireAny(adminaccess.OperationsRead), adminaccess.RequireAny(adminaccess.ProductsRead), middleware.ThrottlePerMinute(60).WithBucket("admin-purchase-preview"))
			route.Get("/operations", operationevents.Index).Middleware(adminaccess.RequireAny(adminaccess.OperationsRead)).Name("operations")
			route.Get("/error-logs", errorlogs.Index).Middleware(web.MiddlewareFunc(adminaccess.RequireOwner)).Name("error-logs")
			route.Middleware(web.MiddlewareFunc(localManagement)).Group(func(route *routing.Router) {
				route.Get("/updates", updates.Show).Middleware(web.MiddlewareFunc(adminaccess.RequireOwner)).Name("updates")
				route.Post("/updates/checks", updatechecks.Store).
					Middleware(web.MiddlewareFunc(adminaccess.RequireOwner), middleware.ThrottlePerMinute(6).WithBucket("admin-update-check"))
				route.Post("/updates/requests", updaterequests.Store).
					Middleware(web.MiddlewareFunc(adminaccess.RequireOwner), middleware.ThrottlePerMinute(6).WithBucket("admin-update-request"))
			})
			route.Get("/marketing/seo", seo.Edit).Middleware(adminaccess.RequireAny(adminaccess.SettingsRead))
			route.Put("/marketing/seo", seo.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite))
			route.Get("/settings", storesettings.Edit).Middleware(adminaccess.RequireAny(adminaccess.SettingsRead, adminaccess.TaxesRead)).Name("settings.index")
			route.Put("/settings", storesettings.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite, adminaccess.TaxesWrite),
				middleware.ThrottlePerMinute(12).WithBucket("admin-store-settings"))
			route.Put("/settings/artwork", artworksettings.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite), web.MiddlewareFunc(requireConfigurator), middleware.ThrottlePerMinute(12).WithBucket("admin-store-settings"))
			route.Get("/settings/customer-fields", customerfields.Edit).Middleware(adminaccess.RequireAny(adminaccess.RegistrationRead)).Name("settings.customer-fields")
			route.Put("/settings/customer-fields", customerfields.Update).Middleware(adminaccess.RequireAny(adminaccess.RegistrationWrite))
			route.Put("/settings/customer-fields/registration", registrationsettings.Update).
				Middleware(adminaccess.RequireAny(adminaccess.RegistrationWrite))
			route.Get("/settings/search", searchsettings.Edit).Middleware(adminaccess.RequireAny(adminaccess.SettingsRead)).Name("settings.search")
			route.Put("/settings/search", searchsettings.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite), middleware.ThrottlePerMinute(12).WithBucket("admin-search-settings")).Limits(web.Limits{Body: 128 << 10, Fields: 1024})
			route.Get("/settings/regional", regionalsettings.Edit).Middleware(adminaccess.RequireAny(adminaccess.SettingsRead)).Name("settings.regional")
			route.Put("/settings/regional", regionalsettings.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite))
			route.Get("/settings/translations", translations.Index).Middleware(adminaccess.RequireAny(adminaccess.SettingsRead))
			route.Get("/settings/translations/home", translations.Home{}.Index).Middleware(adminaccess.RequireAny(adminaccess.SettingsRead), adminaccess.RequireAny(adminaccess.PagesRead))
			route.Put("/settings/translations/home", translations.Home{}.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite), adminaccess.RequireAny(adminaccess.PagesWrite)).Limits(web.Limits{Body: 512 << 10, Fields: 8192})
			route.Get("/settings/translations/entries", translations.Entries{}.Index).Middleware(adminaccess.RequireAny(adminaccess.SettingsRead))
			route.Put("/settings/translations/entries", translations.Entries{}.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite))
			route.Put("/settings/translations/registry", translations.Registry{}.Update).Middleware(owner)
			route.Put("/settings/translations", translations.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite))
			route.Get("/settings/storefront", storepresentation.Edit).Middleware(adminaccess.RequireAny(adminaccess.SettingsRead)).Name("settings.storefront")
			route.Put("/settings/storefront", storepresentation.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite))
			route.Put("/settings/storefront/languages", storelanguages.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite))
			route.Get("/suppliers/toptex/products.json", suppliers.TopTex).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Get("/suppliers/siggi/dispo.csv", suppliers.Siggi).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Get("/suppliers/image", suppliers.Image).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Get("/suppliers", suppliers.Index).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Post("/suppliers", suppliers.Store).Middleware(web.MiddlewareFunc(suppliers.Guard)).Limits(web.Limits{Uploads: 193 << 20, Files: 2})
			route.Post("/suppliers/connections", suppliers.Connections).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Post("/suppliers/settings", suppliers.Settings).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Post("/suppliers/brands", suppliers.Brands).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Post("/suppliers/profiles", suppliers.Profiles).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Post("/suppliers/products", suppliers.Products).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Post("/suppliers/transfers", suppliers.Transfers).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Post("/suppliers/controls", suppliers.Controls).Middleware(web.MiddlewareFunc(suppliers.Guard))
			route.Get("/settings/koala", koalasettings.Edit).Middleware(web.MiddlewareFunc(requireKoala), adminaccess.RequireAny(adminaccess.IntegrationsRead)).Name("settings.koala")
			route.Put("/settings/koala", koalasettings.Update).Middleware(web.MiddlewareFunc(requireKoala), adminaccess.RequireAny(adminaccess.IntegrationsWrite))
			route.Put("/settings/koala/ftp", koalaftpsettings.Update).Middleware(web.MiddlewareFunc(requireKoala), adminaccess.RequireAny(adminaccess.IntegrationsWrite))
			route.Get("/settings/email", emailsettings.Index).Middleware(adminaccess.RequireAny(adminaccess.EmailRead)).Name("settings.email")
			route.Put("/settings/email", emailsettings.Update).Middleware(adminaccess.RequireAny(adminaccess.EmailWrite))
			route.Put("/settings/email/template", emailsettings.Template{}.Update).Middleware(adminaccess.RequireAny(adminaccess.EmailWrite))
			route.Post("/settings/email/template/preview", emailsettings.Preview{}.Store).Middleware(adminaccess.RequireAny(adminaccess.EmailRead))
			route.Put("/settings/email/transport", emailsettings.UpdateTransport).Middleware(adminaccess.RequireAny(adminaccess.EmailWrite))
			route.Post("/settings/email/check", emailsettings.CheckTransport).
				Middleware(adminaccess.RequireAny(adminaccess.EmailWrite), middleware.ThrottlePerMinute(3).WithBucket("admin-smtp-check"))
			route.Post("/settings/email/test", emailsettings.SendTest).
				Middleware(adminaccess.RequireAny(adminaccess.EmailWrite), middleware.ThrottlePerMinute(5).WithBucket("admin-smtp-test"))
			route.Post("/settings/email/notifications/{notification}/retry", emailsettings.Retry).Middleware(adminaccess.RequireAny(adminaccess.EmailWrite))
			route.Get("/settings/order-statuses", orderstatuses.Index).Middleware(adminaccess.RequireAny(adminaccess.StatusesRead)).Name("settings.order-statuses")
			route.Get("/settings/order-statuses/new", orderstatuses.Create).Middleware(adminaccess.RequireAny(adminaccess.StatusesWrite))
			route.Post("/settings/order-statuses/new", orderstatuses.StoreFromEditor).Middleware(adminaccess.RequireAny(adminaccess.StatusesWrite))
			route.Post("/settings/order-statuses", orderstatuses.Store).Middleware(adminaccess.RequireAny(adminaccess.StatusesWrite))
			route.Get("/settings/order-statuses/{status}", orderstatuses.Edit).Middleware(adminaccess.RequireAny(adminaccess.StatusesRead))
			route.Post("/settings/order-statuses/{status}", orderstatuses.UpdateFromEditor).Middleware(adminaccess.RequireAny(adminaccess.StatusesWrite))
			route.Post("/settings/order-statuses/{status}/delete", orderstatuses.DestroyFromEditor).Middleware(adminaccess.RequireAny(adminaccess.StatusesWrite))
			route.Put("/settings/order-statuses/{status}", orderstatuses.Update).Middleware(adminaccess.RequireAny(adminaccess.StatusesWrite))
			route.Delete("/settings/order-statuses/{status}", orderstatuses.Destroy).Middleware(adminaccess.RequireAny(adminaccess.StatusesWrite))
			route.Get("/content/identity", storeidentity.Edit).Middleware(adminaccess.RequireAny(adminaccess.SettingsRead)).Name("content.identity")
			route.Put("/content/identity", storeidentity.Update).Middleware(adminaccess.RequireAny(adminaccess.SettingsWrite))
			route.Get("/content/home", homepages.Edit).Middleware(adminaccess.RequireAny(adminaccess.PagesRead)).Name("content.home")
			route.Get("/content/home/products", homepages.Products{}.Index).Middleware(adminaccess.RequireAny(adminaccess.PagesRead))
			route.Post("/content/home/preview", homepages.Preview{}.Store).Middleware(adminaccess.RequireAny(adminaccess.PagesRead)).Limits(web.Limits{Body: 512 << 10, Fields: 8192})
			route.Get("/content/home/versions", homepages.Versions{}.Index).Middleware(adminaccess.RequireAny(adminaccess.PagesRead))
			route.Delete("/content/home/archive", homepages.Archive{}.Destroy).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Get("/content/home/versions/{version}", homepages.Versions{}.Show).Middleware(adminaccess.RequireAny(adminaccess.PagesRead))
			route.Post("/content/home/versions", homepages.Versions{}.Store).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite)).Limits(web.Limits{Body: 512 << 10, Fields: 8192})
			route.Delete("/content/home/versions/{version}", homepages.Versions{}.Destroy).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Get("/content/banners", homebanners.Index).Middleware(adminaccess.RequireAny(adminaccess.PagesRead)).Name("content.banners")
			route.Get("/content/popups", popups.Index).Middleware(adminaccess.RequireAny(adminaccess.PagesRead))
			route.Post("/content/popups", popups.Store).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Put("/content/popups/{popup}", popups.Update).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Delete("/content/popups/{popup}", popups.Destroy).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Get("/content/banners/new", homebanners.Create).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Post("/content/banners/new", homebanners.StoreFromEditor).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Post("/content/banners", homebanners.Store).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Get("/content/banners/{banner}", homebanners.Edit).Middleware(adminaccess.RequireAny(adminaccess.PagesRead))
			route.Post("/content/banners/{banner}", homebanners.UpdateFromEditor).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Post("/content/banners/{banner}/delete", homebanners.DestroyFromEditor).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Put("/content/banners/{banner}", homebanners.Update).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Delete("/content/banners/{banner}", homebanners.Destroy).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Get("/content/pages", informationpages.Index).Middleware(adminaccess.RequireAny(adminaccess.PagesRead)).Name("content.pages")
			route.Post("/content/pages/assignments", informationpages.Assignments{}.Store).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Post("/content/pages/drafts", informationpages.Drafts{}.Store).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Get("/content/pages/new", informationpages.Create).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Post("/content/pages/new", informationpages.StoreFromEditor).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite)).
				Limits(web.Limits{Body: 2 << 20})
			route.Post("/content/pages", informationpages.Store).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Get("/content/pages/{page}", informationpages.Edit).Middleware(adminaccess.RequireAny(adminaccess.PagesRead)).Name("content.pages.edit")
			route.Post("/content/pages/{page}", informationpages.UpdateFromEditor).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite)).
				Limits(web.Limits{Body: 2 << 20})
			route.Post("/content/pages/{page}/delete", informationpages.DestroyFromEditor).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Put("/content/pages/{page}", informationpages.Update).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			route.Delete("/content/pages/{page}", informationpages.Destroy).Middleware(adminaccess.RequireAny(adminaccess.PagesWrite))
			adminCatalog(route)
			route.Get("/returns", returns.Index).Middleware(adminaccess.RequireAny(adminaccess.ReturnsRead))
			route.Get("/returns/photos/{event}", returns.Admin.Photo).Middleware(adminaccess.RequireAny(adminaccess.ReturnsRead))
			route.Get("/returns/{return}", returns.Show).Middleware(adminaccess.RequireAny(adminaccess.ReturnsRead))
			route.Post("/returns/{return}", returns.Admin.Update).Middleware(adminaccess.RequireAny(adminaccess.ReturnsRead))
			route.Post("/orders/{order}/returns", returns.Admin.Store).Middleware(adminaccess.RequireAny(adminaccess.ReturnsWrite))
			route.Get("/orders", orders.Index).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead)).Name("orders")
			route.Get("/orders/drafts", orderdrafts.Index).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite)).Name("orders.drafts")
			route.Post("/orders/drafts", orderdrafts.Store).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite))
			route.Get("/orders/drafts/items", orderdrafts.Items).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite))
			route.Get("/orders/drafts/images/{file}", orderdraftimages.Show).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite))
			route.Post("/orders/drafts/{draft}/products/{product}/configure", products.DraftConfigurator).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite), web.MiddlewareFunc(requireConfigurator))
			route.Post("/orders/drafts/{draft}/products/{product}/quote", productcustomizations.DraftQuote).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite), web.MiddlewareFunc(requireConfigurator))
			route.Post("/orders/drafts/{draft}/configurations", orderdraftconfigurations.Store).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite), web.MiddlewareFunc(requireConfigurator)).Limits(web.Limits{Uploads: 26 << 20})
			route.Get("/orders/drafts/customers", orderdrafts.Customers).
				Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite), adminaccess.RequireAny(adminaccess.CustomersRead))
			route.Get("/orders/drafts/customers/{customer}", orderdrafts.Customer).
				Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite), adminaccess.RequireAny(adminaccess.CustomersRead))
			route.Get("/orders/drafts/{draft}", orderdrafts.Edit).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite)).Name("orders.drafts.edit")
			route.Put("/orders/drafts/{draft}", orderdrafts.Update).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite))
			route.Delete("/orders/drafts/{draft}", orderdrafts.Destroy).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite))
			route.Post("/orders/drafts/{draft}/publication", orderdrafts.Publish).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite))
			route.Get("/orders/{order}/mockup/{file}", mockups.Download).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead), web.MiddlewareFunc(requireConfigurator))
			route.Post("/orders/{order}/mockup", mockups.Store).Middleware(adminaccess.RequireAny(adminaccess.MockupsManage, adminaccess.MockupsApprove), web.MiddlewareFunc(requireConfigurator), middleware.ThrottlePerMinute(30).WithBucket("admin-mockup")).Limits(web.Limits{Uploads: media.MaxDocumentBytes + 64<<10, Files: 1})
			route.Get("/orders/{order}/artwork/{file}", orders.DownloadArtwork).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead))
			route.Post("/orders/{order}/documents", orderdocuments.Store).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite), middleware.ThrottlePerMinute(30).WithBucket("admin-order-document")).Limits(web.Limits{Uploads: media.MaxDocumentBytes + 64<<10, Files: 1})
			route.Get("/orders/{order}/documents/{document}", orderdocuments.Admin.Show).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead))
			route.Delete("/orders/{order}/documents/{document}", orderdocuments.Destroy).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite))
			route.Get("/orders/{order}/documents/pdf", orderdocuments.Admin.PDF).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead))
			route.Get("/orders/{order}", orders.Show).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead)).Name("orders.show")
			route.Post("/orders/{order}/events", orders.StoreEvent).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite, adminaccess.OrdersStatus, adminaccess.PaymentsCollect))
			route.Post("/orders/{order}/notes", ordernotes.Store).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite))
			route.Post("/orders/{order}/receipt", orders.StoreReceipt).Middleware(adminaccess.RequireAny(adminaccess.OrdersWrite))
			route.Get("/orders/{order}/history/{revision}/pdf", orderdocuments.Admin.PDF).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead))
			route.Get("/orders/{order}/history/{revision}", orders.ShowRevision).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead))
			route.Get("/orders/{order}/status/history", orderprogress.Index).Middleware(adminaccess.RequireAny(adminaccess.OrdersRead))
			route.Post("/orders/{order}/attempts/{attempt}/session", orderpayments.RecoverSession).Middleware(adminaccess.RequireAny(adminaccess.PaymentsManage))
			route.Post("/orders/{order}/payment/reconcile", orderpayments.Update).Middleware(adminaccess.RequireAny(adminaccess.PaymentsManage))
			route.Post("/orders/{order}/payment/cancel", orderpayments.Cancel).Middleware(adminaccess.RequireAny(adminaccess.PaymentsManage))
			route.Post("/orders/{order}/payment/refund", orderpayments.Refund).Middleware(adminaccess.RequireAny(adminaccess.PaymentsRefund))
			route.Put("/orders/{order}/status/current", orderprogress.Update).Middleware(adminaccess.RequireAny(adminaccess.OrdersStatus))
			route.Prefix("/media").Middleware(adminaccess.RequireAny(adminaccess.MediaRead)).
				Group(func(route *routing.Router) {
					mediaRoutes(route, "media", adminaccess.RequireAny(adminaccess.MediaWrite))
				})
			route.Prefix("/account/media").Middleware(web.MiddlewareFunc(personalMedia)).
				Group(func(route *routing.Router) { mediaRoutes(route, "account.media") })
		})
	})
}

func personalMedia(r *web.Request, next web.Next) *web.Response {
	return next(r.WithContext(media.WithLibraryOwner(r.Context(), models.CurrentUser(r).ID)))
}

func mediaRoutes(route *routing.Router, name string, write ...web.Middleware) {
	purge := write
	if len(write) > 0 {
		purge = []web.Middleware{adminaccess.RequireAny(adminaccess.MediaPurge)}
	}
	route.Get("/", mediafiles.Index).Name(name)
	route.Get("/files", mediafiles.List)
	route.Get("/maintenance", mediamaintenance.Index).Middleware(purge...)
	route.Post("/maintenance", mediamaintenance.Store).Middleware(purge...)
	route.Post("/files", mediafiles.Store).Middleware(write...).Limits(web.Limits{Uploads: media.MaxDocumentBytes + 64<<10, Files: 1})
	route.Get("/files/{file}", mediafiles.Show)
	route.Put("/files/{file}", mediafiles.Update).Middleware(write...)
	route.Post("/files/{file}/copies", mediacopies.Store).Middleware(write...)
	route.Delete("/files/{file}", mediafiles.Destroy).Middleware(write...)
	route.Post("/files/{file}/restore", mediafiles.Restore).Middleware(write...)
	route.Post("/files/{file}/purge", mediafiles.Purge).Middleware(purge...)
	route.Get("/files/{file}/preview", mediafiles.Preview)
	route.Get("/files/{file}/download", mediafiles.Download)
	route.Post("/folders", mediafolders.Store).Middleware(write...)
	route.Put("/folders/{folder}", mediafolders.Update).Middleware(write...)
	route.Delete("/folders/{folder}", mediafolders.Destroy).Middleware(write...)
}

func requireAdmin(r *web.Request, next web.Next) *web.Response {
	if err := auth.Authorize(r, models.AccessAdmin); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if !adminaccess.CurrentSession(r, user) {
		if err := adminaccess.LogoutInvalidSession(r); err != nil {
			return web.Fail(err)
		}
		inertia.ClearHistory(r)
		if r.ExpectsJSON() {
			return web.Abort(http.StatusUnauthorized)
		}
		return web.RedirectRoute("login")
	}
	role, err := adminaccess.Load(r, user)
	if err != nil {
		return web.Fail(err)
	}
	inertia.EncryptHistory(r)
	ctx := adminaccess.WithRole(r.Context(), role)
	ctx = operationlog.WithActor(ctx, user.ID)
	if grant, ok := adminaccess.CurrentSupport(r); ok && grant.Owner == user.ID && grant.Version == user.AdminAccessVersion && role.Owner() {
		ctx = operationlog.WithSupport(ctx, grant.Actor, services.From(r).ManagedShopID, grant.Session)
	}
	return next(r.WithContext(ctx)).WithHeader("Cache-Control", "no-store")
}

func requireNetwork(r *web.Request, next web.Next) *web.Response {
	svc := services.From(r)
	if svc.Managed || svc.Network == nil {
		return web.Abort(http.StatusNotFound)
	}
	return next(r)
}

func localManagement(r *web.Request, next web.Next) *web.Response {
	if services.From(r).Managed {
		return web.Abort(http.StatusNotFound)
	}
	return next(r)
}

func requireKoala(r *web.Request, next web.Next) *web.Response {
	if !services.From(r).Koala.ModuleEnabled() {
		return web.Abort(http.StatusNotFound)
	}
	return next(r)
}
