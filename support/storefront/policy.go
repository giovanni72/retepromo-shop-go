package storefront

import (
	texts "app/resources/translations"
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/maintenance"
	"app/internal/releaseproxy"
	"app/internal/shopmodules"

	"app/services"
	"app/support/adminaccess"
	"app/support/media"
	"app/support/shoplocale"
	"app/support/storecontent"
)

const (
	index     = "index, follow"
	NoIndex   = "noindex, nofollow"
	robotsTag = "X-Robots-Tag"
)

type Controls struct {
	IndexingEnabled    bool
	MaintenanceEnabled bool
}

type identityKey struct{}

func Current(r *web.Request) Controls {
	identity, _ := r.Value(identityKey{}).(storecontent.Identity)
	return Controls{IndexingEnabled: identity.IndexingEnabled != nil && *identity.IndexingEnabled,
		MaintenanceEnabled: identity.MaintenanceEnabled != nil && *identity.MaintenanceEnabled}
}

func Identity(ctx context.Context) (storecontent.Identity, error) {
	if identity, ok := ctx.Value(identityKey{}).(storecontent.Identity); ok {
		return identity, nil
	}
	return storecontent.LoadIdentity(ctx)
}

func Locale(r *web.Request) string {
	return shoplocale.Current(r)
}

func Origin(ctx context.Context) string {
	u, err := url.Parse(config.From(ctx).App.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
}

func AdminPolicy(r *web.Request, next web.Next) *web.Response {
	return next(r).WithHeader(robotsTag, NoIndex).WithHeader("Cache-Control", "no-store")
}

func Policy(r *web.Request, next web.Next) *web.Response {
	path := r.URL.Path
	if path == "/setup" || path == "/admin" || strings.HasPrefix(path, "/admin/") {
		return AdminPolicy(r, next)
	}
	if paymentWebhook(path) || path == "/health/live" || path == "/health/ready" || path == maintenance.StatusPath {
		return next(r).WithHeader(robotsTag, NoIndex).WithHeader("Cache-Control", "no-store")
	}
	if path == "/favicon.ico" || strings.HasPrefix(path, "/build/") || path == "/up" {
		return next(r).WithHeader(robotsTag, NoIndex)
	}
	identity, err := Identity(db.Writer(r))
	if err != nil {
		return web.Fail(err).WithHeader(robotsTag, NoIndex).WithHeader("Cache-Control", "no-store")
	}
	r = r.WithContext(context.WithValue(shoplocale.With(r.Context(), identity.Languages, path), identityKey{}, identity))
	overrides, err := texts.Load(r, Locale(r), "shop", "configurator", "storefront")
	if err != nil {
		return web.Fail(err)
	}
	if area := r.URL.Query().Get("translation_preview"); area != "" && r.Method == http.MethodGet {
		_, local := shoplocale.Split(path)
		if local != "/" && local != "/login" && local != "/cart" && local != "/products" && !(strings.HasPrefix(local, "/products/") && strings.Count(local, "/") == 2) {
			return web.Abort(404).WithHeader("Cache-Control", "no-store")
		}
		check := services.From(r).TranslationEditor
		if check == nil || (area != "shop" && area != "storefront" && area != "configurator") {
			return web.Abort(404).WithHeader("Cache-Control", "no-store")
		}
		id := check(r.Context(), r.CookieValue(adminaccess.PreviewCookie))
		if id == 0 {
			return web.Abort(404).WithHeader("Cache-Control", "no-store")
		}
		rows, err := db.Table("translation_drafts").WhereEq("actor", id).WhereEq("area", area).WhereEq("locale", Locale(r)).Get[texts.Edition](r)
		if err != nil {
			return web.Fail(err)
		}
		if len(rows) == 0 {
			return web.Abort(404).WithHeader("Cache-Control", "no-store")
		}
		overrides[area] = rows[0].Phrases.V
		return AdminPolicy(r.WithContext(texts.With(r.Context(), overrides)), next).WithHeader("Referrer-Policy", "no-referrer")
	}
	r = r.WithContext(texts.With(r.Context(), overrides))
	controls := Current(r)
	if controls.MaintenanceEnabled && path != "/robots.txt" {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && CanPreview(r) {
			return AdminPolicy(r, next)
		}
		return maintenanceResponse(r)
	}
	res := next(r)
	enabled := controls.IndexingEnabled && Origin(r) != ""
	eligible := res.Status == http.StatusOK || res.Status == http.StatusNotModified
	if enabled && eligible && indexable(r) && res.Header.Get(robotsTag) == "" {
		return res.WithHeader(robotsTag, index)
	}
	return res.WithHeader(robotsTag, NoIndex)
}

func CanPreview(r *web.Request) bool {
	token := r.CookieValue(adminaccess.PreviewCookie)
	check := services.From(r).CanPreview
	return token != "" && check != nil && check(r.Context(), token)
}

func paymentWebhook(path string) bool {
	if tail, ok := strings.CutPrefix(path, "/api/payments/"); ok {
		provider, matches := strings.CutSuffix(tail, "/webhook")
		return matches && shopmodules.Capability(provider) == shopmodules.PaymentGateway
	}
	return false
}

func maintenanceResponse(r *web.Request) *web.Response {
	policy, err := maintenance.ContentSecurityPolicy()
	if err != nil {
		return web.Fail(err).WithHeader("Cache-Control", "no-store").WithHeader(robotsTag, NoIndex)
	}
	body := ""
	if r.Method != http.MethodHead {
		body = maintenancePage(r)
	}
	response := web.HTML(body).WithStatus(http.StatusServiceUnavailable).
		WithHeader("Content-Security-Policy", policy).WithHeader("Referrer-Policy", "no-referrer")
	if r.Header.Get("X-Inertia") != "" {
		target := r.URL.RequestURI()
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
			target = shoplocale.For(r).Path(Locale(r), "/")
		}
		response = inertia.Location(target)
	}
	return response.WithHeader("Retry-After", maintenance.RetryAfter).WithHeader("Cache-Control", "no-store").
		WithHeader("Vary", "X-Inertia").WithHeader(robotsTag, NoIndex).
		WithHeader(releaseproxy.StoreStateHeader, releaseproxy.StoreMaintenance)
}

func maintenancePage(r *web.Request) string {
	identity, err := Identity(r)
	if err != nil {
		return maintenance.Page
	}
	store := maintenance.Store{Locale: Locale(r), Name: identity.Name, Email: identity.ContactEmail}
	if store.Name == "" {
		store.Name = config.From(r).App.Name
	}
	if identity.LogoMediaID != nil {
		store.Logo = media.ReadThumbnail(r, *identity.LogoMediaID)
	}
	return maintenance.StorePage(store)
}

func Localized(r *web.Request, next web.Next) *web.Response {
	languages := shoplocale.For(r)
	locale := Locale(r)
	prefix, path := shoplocale.Split(r.URL.Path)
	// A verification URL is signed over its exact path, including any former language prefix.
	signed := strings.HasPrefix(path, "/verify-email/")
	if !signed && prefix != "" && !(languages.Enabled(prefix) && prefix != languages.Primary) && !languages.PublishedPrefix(prefix) {
		return web.Abort(http.StatusNotFound).WithHeader("Content-Language", locale)
	}
	if !signed && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		target := url.URL{Path: languages.Path(locale, path), RawQuery: r.URL.RawQuery, ForceQuery: r.URL.ForceQuery}
		if strings.HasPrefix(path, "/search/") {
			_, escaped := shoplocale.Split(r.URL.EscapedPath())
			target.RawPath = languages.Path(locale, escaped)
		}
		canonical := target.RequestURI()
		if canonical != r.URL.RequestURI() {
			if r.Header.Get("X-Inertia") != "" {
				return inertia.Location(canonical).WithHeader("Cache-Control", "no-store").WithHeader("Content-Language", locale)
			}
			return web.Redirect(canonical).WithStatus(http.StatusMovedPermanently).
				WithHeader("Cache-Control", "no-store").WithHeader("Content-Language", locale)
		}
	}
	return next(r).WithHeader("Content-Language", locale)
}

func indexable(r *web.Request) bool {
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || r.Header.Get("X-Inertia") != "" {
		return false
	}
	_, route := shoplocale.Split(r.Route().URI)
	switch route {
	case "/catalog-media/{file}/{size}":
		// ServeContent determines range and precondition failures when writing.
		return r.Header.Get("Range") == "" && r.Header.Get("If-Match") == "" && r.Header.Get("If-Unmodified-Since") == ""
	case "/sitemap-products.xml":
		number, err := strconv.Atoi(r.URL.Query().Get("page"))
		return err == nil && number > 0 && r.URL.RawQuery == "page="+strconv.Itoa(number)
	case "/products", "/catalog/{slug}", "/brands", "/brands/{slug}":
		if r.URL.RawQuery != "" {
			p, err := strconv.Atoi(r.URL.Query().Get("page"))
			return err == nil && p > 1 && r.URL.RawQuery == "page="+strconv.Itoa(p)
		}
		return !r.URL.ForceQuery
	case "/", "/products/{slug}",
		"/pages/{slug}", "/robots.txt", "/sitemap.xml", "/sitemap-catalog.xml":
		return r.URL.RawQuery == "" && !r.URL.ForceQuery
	default:
		return false
	}
}

func Paginated(r *web.Request, res *web.Response, current int) *web.Response {
	if r.URL.RawQuery != "" && r.URL.RawQuery != "page="+strconv.Itoa(current) {
		return res.WithHeader(robotsTag, NoIndex)
	}
	return res
}
