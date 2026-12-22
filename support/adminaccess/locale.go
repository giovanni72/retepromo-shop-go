package adminaccess

import (
	"context"
	"net/http"

	"go.laravel.com/cookie"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminlocale"
	"app/support/shoplocale"
)

const localeCookie = "retepromo_admin_locale"

// GuestLocaleContext also works before the authentication middleware, e.g. on CSRF expiry.
func GuestLocaleContext(r *web.Request) context.Context {
	return adminlocale.With(r.Context(), r.CookieValue(localeCookie))
}

func LocaleMiddleware(r *web.Request, next web.Next) *web.Response {
	locale := r.CookieValue(localeCookie)
	if user := models.CurrentUser(r); user.CanAccessAdmin() && CurrentSession(r, user) {
		locale = user.AdminLocale
	}
	if shoplocale.Dynamic(locale) {
		l, err := shoplocale.Load(r)
		if err != nil {
			return web.Fail(err)
		}
		if l.AdminNames()[locale] != "" {
			return next(r.WithContext(adminlocale.Resolved(r.Context(), locale, l.Definitions()[locale].Fallback)))
		}
	}
	return next(r.WithContext(adminlocale.With(r.Context(), locale)))
}

func Locale(ctx context.Context) string {
	return adminlocale.Current(ctx)
}

func Text(ctx context.Context, italian, english string) string {
	return adminlocale.Text(ctx, italian, english)
}

func LocaleCookie(locale string) *http.Cookie {
	if !shoplocale.Known(locale) {
		locale = "it"
	}
	c := cookie.Forever(localeCookie, locale)
	c.Path = "/admin"
	c.HttpOnly = true
	return c
}

func AvatarURL(user *models.User) string {
	if user.AdminAvatarVersion == nil {
		return ""
	}
	return "/admin/account/avatar?v=" + *user.AdminAvatarVersion
}
