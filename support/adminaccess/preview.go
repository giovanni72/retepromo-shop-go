package adminaccess

import (
	"context"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/cookie"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"app/models"
)

const PreviewCookie = "retepromo_store_preview"

// EncryptCookies binds the encrypted value to its name, so it cannot be
// replayed as the panel's session cookie, which stays scoped to /admin.
func PreviewCookieMiddleware(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	cfg := config.From(r).Session
	if cfg.Driver != "database" {
		return res
	}
	user := models.CurrentUser(r)
	var c *http.Cookie
	if user.CanAccessAdmin() && CurrentSession(r, user) {
		c = cookie.New(PreviewCookie, r.Session().ID(), cfg.Lifetime)
		if cfg.ExpireOnClose {
			c.MaxAge = 0
		}
	} else if r.CookieValue(PreviewCookie) != "" {
		c = cookie.Forget(PreviewCookie)
	} else {
		return res
	}
	c.Path = "/"
	c.SameSite = http.SameSiteLaxMode
	return res.WithCookie(c)
}

// Read the panel session without extending it, saving changes or importing
// the panel's identity into the customer's request.
func CanPreview(ctx context.Context, token string) bool {
	return checkPanel(ctx, token, nil)
}

func TranslationEditor(ctx context.Context, token string) int64 {
	var id int64
	checkPanel(ctx, token, func(r *web.Request, user *models.User) bool {
		role, err := Load(r, user)
		if err == nil && role.Has(SettingsWrite) && role.Has(SettingsRead) {
			id = user.ID
		}
		return id != 0
	})
	return id
}

func checkPanel(ctx context.Context, token string, authorize func(*web.Request, *models.User) bool) bool {
	cfg := config.From(ctx).Session
	if cfg.Driver != "database" || token == "" {
		return false
	}
	key, err := crypt.From(ctx)
	if err != nil {
		return false
	}
	id, ok := cookie.Decrypt(key, PreviewCookie, token)
	if !ok || !session.ValidID(id) {
		return false
	}
	data, err := session.NewDatabaseStore(db.From(ctx), cfg.Table, cfg.Lifetime).Read(ctx, id)
	if err != nil || len(data) == 0 {
		return false
	}
	if cfg.Encrypt {
		plain, err := key.DecryptString(string(data))
		if err != nil {
			return false
		}
		data = []byte(plain)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "/admin", nil)
	if err != nil {
		return false
	}
	// A replica may still report the old access version after revocation.
	check := web.NewRequest(req).WithContext(db.Writer(ctx))
	check.SetSession(session.New(id, data))
	allowed := false
	RestoreSupport(check, func(r *web.Request) *web.Response {
		return auth.Session[models.User]{}.Handle(r, func(r *web.Request) *web.Response {
			user := models.CurrentUser(r)
			allowed = user.CanAccessAdmin() && CurrentSession(r, user) && (authorize == nil || authorize(r, user))
			return web.NoContent()
		})
	})
	return allowed
}

func CatalogAccess(ctx context.Context, token string) (name string, edit, allowed bool) {
	allowed = checkPanel(ctx, cookie.Unescape(token), func(r *web.Request, user *models.User) bool {
		role, err := Load(r, user)
		if err != nil || !role.Has(ProductsRead) {
			return false
		}
		name, edit = user.Name, role.Has(ProductsWrite)
		return true
	})
	return
}
