package bootstrap

import (
	texts "app/resources/translations"
	"context"
	"fmt"
	"mime"
	"net/http"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"

	"go.laravel.com/queue"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/admin/modulepackages"
	"app/internal/buildidentity"
	"app/internal/releaseproxy"
	"app/internal/shops"
	"app/models"
	"app/routes"
	"app/services"
	"app/support/adminaccess"
	"app/support/appsecrets"
	"app/support/cart"
	"app/support/catalog"
	"app/support/customerrecords"
	"app/support/shoplocale"
	"app/support/storecontent"
	"app/support/storefront"
	"go.laravel.com/db"
)

func BindPreview(adminContext func(context.Context) context.Context, shop context.Context) {
	services.From(shop).CustomerAccess = func(ctx context.Context, token, grant string, start bool) (adminaccess.CustomerAccess, bool) {
		return adminaccess.CheckCustomerAccess(adminContext(ctx), token, grant, start)
	}
	services.From(shop).TranslationEditor = func(ctx context.Context, token string) int64 {
		return adminaccess.TranslationEditor(adminContext(ctx), token)
	}
	services.From(shop).CanPreview = func(ctx context.Context, token string) bool {
		return adminaccess.CanPreview(adminContext(ctx), token)
	}
}

// Admin has its own cache. Koala dispatches must use the same unique locks as the scheduler and workers.
func BindKoalaQueue(admin, shop context.Context) {
	services.From(admin).KoalaQueue = queue.From(shop)
}

func MountAdmin(app *laravel.Options, admin http.Handler) {
	bare := app.Routes.Bare
	app.Routes.Bare = func(route *routing.Router, cfg *config.Config) {
		if bare != nil {
			bare(route, cfg)
		}
		route = route.Middleware(web.MiddlewareFunc(forwardAdminUploads))
		route.Handle("/admin", admin)
		route.Handle("POST /admin/suppliers", admin).Limits(web.Limits{Uploads: 193 << 20, Files: 2})
		route.Handle("POST /admin/modules/packages", admin).Limits(modulepackages.UploadLimits())
		// Forward live validation to the admin kernel, which enforces opt-in on each route.
		route.Handle("/admin/{path...}", admin).Precognitive()
	}
}

// The outer kernel forwards a raw stream. Only the admin kernel parses the form.
func forwardAdminUploads(r *web.Request, next web.Next) *web.Response {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err == nil && mediaType == "multipart/form-data" {
		limits := r.Limits()
		limits.Body = limits.Uploads
		r.SetLimits(limits)
	}
	return next(r)
}

func TrustReleaseProxy(app *laravel.Options) {
	configure := app.Middleware
	app.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
		configure(m, cfg)
		m.TrustedProxies = []string{"127.0.0.1", "::1"}
	}
}

func ShopOptions() laravel.Options {
	app := options()
	app.Routes.Bare = routes.ShopBare
	app.Users = []laravel.UserProvider{laravel.Users[models.Customer](models.CustomerUsers{})}
	app.Configure = func(cfg *config.Config, env *config.Env) {
		cfg.App.Locale = env.String("APP_LOCALE", "it")
		configureMediaDisk(cfg, env)
		cfg.App.PreviousKeys = nil
		cfg.App.Key = env.String("SHOP_APP_KEY")
		cfg.Session.Cookie = "retepromo_shop_session"
		cfg.Session.Domain = ""
		cfg.Session.Path = "/"
		cfg.Session.Table = "shop_sessions"
		cfg.Cache.Prefix = "retepromo_shop:"
		cfg.Cache.Table = "shop_cache"
		cfg.Cache.LockTable = "shop_cache_locks"

		if cfg.App.Key == "" {
			if baseKey := env.String("APP_KEY"); baseKey != "" {
				cfg.App.Key = appsecrets.ShopKey(baseKey, cfg.App.Cipher.KeySize())
			}
		}
	}
	app.Register = func(registrar *laravel.Registrar) error {
		env := registrar.Env()
		key := registrar.Config().App.Key
		if key != "" && key == env.String("APP_KEY") {
			return fmt.Errorf("set SHOP_APP_KEY to a key distinct from APP_KEY")
		}
		return registerMailers(registrar)
	}
	configureMiddleware := inertiaMiddleware[models.Customer](func(r *web.Request) (inertia.Props, error) {
		props := sharedProps(r)
		if op := shops.CurrentCatalogOperator(r); op != nil {
			props["catalogOperator"] = op
		}
		props["storeBuildVersion"] = inertia.Lazy(func(context.Context) (string, error) {
			build, err := buildidentity.Current()
			if err != nil {
				return "", nil
			}
			return build.DisplayVersion(), nil
		})
		if models.CurrentCustomer(r) != nil {
			props["customer"] = true
			if access, ok := adminaccess.AssistedCustomer(r); ok {
				customer := models.CurrentCustomer(r)
				props["assistance"] = inertia.Props{"name": customer.MailAddress().Name, "email": customer.Email, "admin": access.AdminName, "csrf": r.Session().Token()}
			}
		}
		counts := sync.OnceValues(func() (cart.Counts, error) { return cart.RequestCounts(r) })
		props["cartQuantity"] = inertia.Lazy(func(context.Context) (int64, error) {
			totals, err := counts()
			return totals.Quantity, err
		})
		props["cartLineCount"] = inertia.Lazy(func(context.Context) (int64, error) {
			totals, err := counts()
			return totals.Lines, err
		})
		navigation, err := storecontent.Navigation(r)
		if err != nil {
			return nil, err
		}
		identity, err := storefront.Identity(r)
		if err != nil {
			return nil, err
		}
		if identity.Name != "" {
			props["name"] = identity.Name
		}
		branding, err := identity.Branding(r)
		if err != nil {
			return nil, err
		}
		props["storeBranding"] = branding
		props["siteIcon"] = branding.Favicon
		props["storeStyle"] = identity.Style()
		if services.From(r).AISearch || shops.CurrentCatalogOperator(r) != nil && services.From(r).ModuleAI != nil {
			props["aiSearch"] = true
		}
		props["storeLocale"] = storefront.Locale(r)
		overrides := texts.From(r)
		props["phrases"] = texts.Overrides{"shop": overrides["shop"], "configurator": overrides["configurator"]}
		props["catalogNavigation"] = inertia.Lazy(func(ctx context.Context) (catalog.StoreNavigation, error) {
			return catalog.LoadNavigation(ctx, storefront.Locale(r))
		})
		props["storeLanguages"] = identity.Languages
		props["languageNames"] = identity.Languages.Names(false, true)
		d := identity.Languages.Definitions()[storefront.Locale(r)]
		props["languageRTL"] = d.RTL
		props["languageFallback"] = d.Fallback
		props["storeContact"] = map[string]string{"legalName": identity.LegalName, "email": identity.ContactEmail, "phone": identity.Phone,
			"address": identity.Address, "postalCode": identity.PostalCode, "city": identity.City, "region": identity.Region, "country": identity.Country}
		props["contentNavigation"] = navigation
		props["popups"] = inertia.Lazy(func(ctx context.Context) ([]storecontent.StorefrontPopup, error) {
			var id int64
			if c := models.CurrentCustomer(r); c != nil {
				id = c.ID
			}
			return storecontent.PublicPopups(ctx, r.URL.Path, storefront.Locale(r), id)
		})
		return props, nil
	}, web.MiddlewareFunc(customerrecords.CheckAccess))
	app.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
		configureMiddleware(m, cfg)
		m.Web.Append(errorContext("shop"))
		m.Web.Append(web.MiddlewareFunc(cart.GuestCookies))
		m.Web.Append(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
			inertia.ViewData(r, "locale", storefront.Locale(r))
			response := next(r)
			guest := cart.GuestToken(r)
			if (guest != "" || models.CurrentCustomer(r) != nil) && response.Header.Get("Cache-Control") == "" {
				response.WithHeader("Cache-Control", "private, no-store")
			}
			return response
		}))
		m.Global.Append(web.MiddlewareFunc(attestProxyProbe), web.MiddlewareFunc(storefront.Policy))
	}
	return app
}

func attestProxyProbe(r *web.Request, next web.Next) *web.Response {
	response := next(r)
	challenge := r.Header.Get(releaseproxy.ChallengeHeader)
	if !releaseproxy.AttestsRequest(r.Method, r.URL.Path, r.RemoteAddr, challenge) {
		return response
	}
	running, err := buildidentity.Current()
	if err != nil {
		return response
	}
	return response.WithHeader(releaseproxy.ProofHeader, releaseproxy.Proof(running.SHA256, challenge)).
		WithHeader("Cache-Control", "no-store")
}

func QueueWorkerOptions() laravel.Options {
	app := ShopOptions()
	configure := app.Configure
	app.Configure = func(cfg *config.Config, env *config.Env) {
		configure(cfg, env)
		// The shared queue also holds mail sealed by the admin application.
		if key := env.String("APP_KEY"); key != "" {
			cfg.App.PreviousKeys = append(cfg.App.PreviousKeys, key)
		}
		cfg.App.PreviousKeys = append(cfg.App.PreviousKeys, env.List("APP_PREVIOUS_KEYS")...)
		if env.String("MANAGED_SHOP") != "" {
			for _, key := range env.List("SHOP_DECRYPT_KEYS") {
				cfg.App.PreviousKeys = append(cfg.App.PreviousKeys, key, appsecrets.ShopKey(key, cfg.App.Cipher.KeySize()))
			}
		}
	}
	return app
}

func RouteListOptions() laravel.Options {
	app := ShopOptions()
	app.Middleware = nil
	app.Routes.Web = func(route *routing.Router, cfg *config.Config) {
		shop := route.Middleware(auth.Session[models.Customer]{}, inertia.Middleware{})
		routes.Shop(shop, cfg)
		admin := route.Name("admin.").Middleware(auth.Session[models.User]{}, inertia.Middleware{})
		routes.AdminEndpoints(admin)
	}
	return app
}

func AdminOptions() laravel.Options {
	app := options()
	app.Configure = func(cfg *config.Config, env *config.Env) {
		cfg.App.Locale = env.String("APP_LOCALE", "it")
		configureMediaDisk(cfg, env)
		if env.String("MANAGED_SHOP") != "" {
			cfg.App.PreviousKeys = nil
		}
		cfg.Session.Cookie = "retepromo_admin_session"
		cfg.Session.Domain = ""
		cfg.Session.Path = "/admin"
	}
	app.Register = func(registrar *laravel.Registrar) error {
		cfg := registrar.Config()
		if cfg.Session.Table == "shop_sessions" ||
			cfg.Cache.Table == "shop_cache" || cfg.Cache.LockTable == "shop_cache_locks" ||
			cfg.Cache.Prefix == "retepromo_shop:" {
			return fmt.Errorf("admin session and cache settings must be distinct from the shop settings")
		}
		return registerMailers(registrar)
	}
	app.Routes.Web = routes.Admin
	app.Users = []laravel.UserProvider{laravel.Users[models.User](models.AdminUsers{})}
	configureMiddleware := inertiaMiddleware[models.User](func(r *web.Request) (inertia.Props, error) {
		props := sharedProps(r)
		languages, err := shoplocale.Load(r)
		if err != nil {
			return nil, err
		}
		code := adminaccess.Locale(r)
		props["adminLocale"] = code
		props["adminLanguages"] = languages.AdminNames()
		d := languages.Definitions()[code]
		props["languageFallback"] = d.Fallback
		props["languageRTL"] = d.RTL
		overrides, err := texts.Load(r, code, "admin", "configurator")
		if err != nil {
			return nil, err
		}
		props["phrases"] = overrides
		svc := services.From(r)
		var brand storecontent.Branding
		if svc.Network != nil {
			props["name"] = shops.Name
			props["centralSite"] = svc.Network.PublicSiteURL()
			brand = storecontent.Branding{Logo: "/retepromo/logo", Favicon: "/retepromo/favicon"}
		} else {
			identity, err := storecontent.LoadIdentity(r)
			if err != nil {
				return nil, err
			}
			if identity.Name != "" {
				props["name"] = identity.Name
			}
			if identity.LogoMediaID != nil {
				brand.Logo = "/admin/branding/logo"
			}
			if identity.FaviconMediaID != nil {
				brand.Favicon = "/admin/branding/favicon"
			}
		}
		props["storeBranding"] = brand
		props["siteIcon"] = brand.Favicon
		if user := models.CurrentUser(r); user.CanAccessAdmin() && adminaccess.CurrentSession(r, user) {
			props["languageNames"] = languages.Names(false, false)
			props["admin"] = map[string]any{"name": user.Name, "avatar": adminaccess.AvatarURL(user), "owner": *user.AdminRoleID == models.OwnerRoleID}
			props["centralCatalogEnabled"] = svc.CentralEnabled()
			props["koalaEnabled"] = svc.Koala.ModuleEnabled()
			props["suppliersEnabled"] = !svc.Managed && svc.Suppliers != nil
			props["managedShop"] = svc.Managed
			if svc.Managed {
				steps, err := services.LoadFirstSteps(r)
				if err != nil {
					return nil, err
				}
				if steps != nil {
					props["firstSteps"] = steps
				}
			}
			props["shopNetwork"] = svc.Network != nil && *user.AdminRoleID == models.OwnerRoleID
			if _, ok := adminaccess.CurrentSupport(r); ok {
				props["supportShop"] = svc.StoreName
			}
			props["adminCsrfToken"] = r.Session().Token()
			state := services.From(r).ConfiguratorState(r)
			props["configuratorState"] = state
			if state == "ready" {
				props["configuratorViews"] = services.From(r).ConfiguratorViews()
			}
			props["errorJournalEnabled"] = services.From(r).ErrorJournal.Enabled()
			props["returnCount"] = inertia.Lazy(func(ctx context.Context) (int, error) {
				if !adminaccess.Current(ctx).Has(adminaccess.ReturnsRead) {
					return 0, nil
				}
				return db.Table("shop_returns").WhereIn("stage", []string{"new", "refund", "review", "approved"}).Count(ctx)
			})
			props["adminPermissions"] = inertia.Lazy(func(ctx context.Context) ([]adminaccess.Permission, error) {
				role := adminaccess.Current(ctx)
				if role.ID == 0 {
					var err error
					role, err = adminaccess.Load(ctx, user)
					if err != nil {
						return nil, err
					}
				}
				return role.Keys(), nil
			})
		}
		return props, nil
	}, web.MiddlewareFunc(adminaccess.LocaleMiddleware), web.MiddlewareFunc(adminaccess.PreviewCookieMiddleware))
	app.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
		m.Web.Append(web.MiddlewareFunc(adminaccess.RestoreSupport))
		configureMiddleware(m, cfg)
		m.Web.Append(errorContext("admin"))
		m.Web.Append(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
			inertia.ViewData(r, "locale", adminaccess.Locale(r))
			return next(r)
		}))
		m.Global.Prepend(web.MiddlewareFunc(storefront.AdminPolicy))
	}
	return app
}

func configureMediaDisk(cfg *config.Config, env *config.Env) {
	cfg.Filesystems.Disks["catalog_media"] = config.LocalDisk{
		Root: env.String("CATALOG_MEDIA_ROOT", "storage/app/private/catalog-media"),
	}
}
