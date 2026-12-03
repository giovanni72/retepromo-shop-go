package bootstrap

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/models"
	"app/routes"
)

func MountAdmin(app *laravel.Options, admin http.Handler) {
	app.Routes.Bare = func(route *routing.Router, _ *config.Config) {
		route.Handle("/admin", admin)
		route.Handle("/admin/{path...}", admin)
	}
}

func ShopOptions() laravel.Options {
	app := options()
	app.Users = []laravel.UserProvider{laravel.Users[models.Customer](models.CustomerUsers{})}
	app.Configure = func(cfg *config.Config, env *config.Env) {
		configureMediaDisk(cfg, env)
		cfg.App.PreviousKeys = nil
		cfg.App.Key = env.String("SHOP_APP_KEY", "")
		cfg.Session.Cookie = "retepromo_shop_session"
		cfg.Session.Domain = ""
		cfg.Session.Path = "/"
		cfg.Session.Table = "shop_sessions"
		cfg.Cache.Prefix = "retepromo_shop:"
		cfg.Cache.Table = "shop_cache"
		cfg.Cache.LockTable = "shop_cache_locks"

		if cfg.App.Key == "" {
			if baseKey := env.String("APP_KEY", ""); baseKey != "" {
				mac := hmac.New(sha256.New, []byte(baseKey))
				mac.Write([]byte("retepromo-shop-local-key"))
				cfg.App.Key = "base64:" + base64.StdEncoding.EncodeToString(mac.Sum(nil)[:cfg.App.Cipher.KeySize()])
			}
		}
	}
	app.Register = func(registrar *laravel.Registrar) error {
		env := registrar.Env()
		key := registrar.Config().App.Key
		if key != "" && key == env.String("APP_KEY", "") {
			return fmt.Errorf("set SHOP_APP_KEY to a key distinct from APP_KEY")
		}
		return registerMailers(registrar)
	}
	app.Middleware = inertiaMiddleware[models.Customer](func(r *web.Request) (inertia.Props, error) {
		props := sharedProps(r)
		if models.CurrentCustomer(r) != nil {
			props["customer"] = true
		}
		return props, nil
	})
	return app
}

func QueueWorkerOptions() laravel.Options {
	app := ShopOptions()
	configure := app.Configure
	app.Configure = func(cfg *config.Config, env *config.Env) {
		configure(cfg, env)
		// The shared queue also holds mail sealed by the admin application.
		if key := env.String("APP_KEY", ""); key != "" {
			cfg.App.PreviousKeys = append(cfg.App.PreviousKeys, key)
		}
		cfg.App.PreviousKeys = append(cfg.App.PreviousKeys, env.List("APP_PREVIOUS_KEYS")...)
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
		configureMediaDisk(cfg, env)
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
	app.Middleware = inertiaMiddleware[models.User](func(r *web.Request) (inertia.Props, error) {
		props := sharedProps(r)
		if user := models.CurrentUser(r); user != nil && user.IsAdmin {
			props["admin"] = map[string]string{"name": user.Name}
		}
		return props, nil
	})
	return app
}

func configureMediaDisk(cfg *config.Config, env *config.Env) {
	cfg.Filesystems.Disks["catalog_media"] = config.LocalDisk{
		Root: env.String("CATALOG_MEDIA_ROOT", "storage/app/private/catalog-media"),
	}
}
