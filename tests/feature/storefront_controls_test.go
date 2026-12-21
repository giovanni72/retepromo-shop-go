package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/database/factories"
	"app/internal/maintenance"
	"app/models"
	"app/support/adminaccess"
	"app/support/media"
	"app/tests"
)

func TestStorefrontOptInOnlyIndexesPublicCanonicalResponses(t *testing.T) {
	shop := tests.New(t, laraveltest.FakeDisk(media.Disk))
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const identity = "/admin/content/identity"
	const robots, noIndex, index = "X-Robots-Tag", "noindex, nofollow", "index, follow"

	shop.Get("/").AssertOK().AssertHeader(robots, noIndex)
	shop.Get("/robots.txt").AssertOK().AssertSee("Disallow:").AssertDontSee("Sitemap:").AssertHeaderMissing("Set-Cookie")
	shop.Get("/sitemap.xml").AssertNotFound().AssertHeader(robots, noIndex)

	ctx := shop.Context()
	image, err := media.Files.InsertGetID(ctx, db.Values{"folder_id": 1, "name": "seo.png", "storage_key": "seo-fixture", "content_type": "image/png", "width": 64, "height": 64, "byte_size": 5, "created_at": date.Now(ctx)})
	if err != nil {
		t.Fatal(err)
	}
	if err := shop.Disk(media.Disk).Put(ctx, "seo-fixture/original", []byte("image")); err != nil {
		t.Fatal(err)
	}
	admin.PutJSON(identity, map[string]any{"revision": 0, "indexing_enabled": true, "logo_media_id": image}).AssertRedirect(identity)
	admin.Get(identity).AssertProp("store.indexing_enabled", true).AssertHeader(robots, noIndex)
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	product := catalogProductData("pubblico", "P-PUB")
	product["status"], product["price"], product["stock"], product["tax_class_id"] = "published", "10,00", 10, taxClass
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	admin.WithoutRedirects().PostJSON(productsPath, catalogProductData("bozza", "P-DRAFT")).AssertStatus(302)

	const pages = "/admin/content/pages"
	admin.WithoutRedirects().PostJSON(pages, map[string]any{"slug": "negozio", "name": "Negozio", "name_en": "Store",
		"body": "Informazioni sul negozio.", "published": true}).AssertStatus(302)
	admin.WithoutRedirects().PostJSON(pages, map[string]any{"slug": "contatti", "name": "Contatti",
		"body": "Come contattare il negozio.", "published": true}).AssertStatus(302)
	admin.WithoutRedirects().PostJSON(pages, map[string]any{"slug": "privata", "name": "Privata"}).AssertStatus(302)

	shop.Head("/products/pubblico").AssertOK().AssertHeader(robots, index)
	shop.Get("/products?q=pubblico").AssertOK().AssertHeader(robots, noIndex)
	inertia := shop.WithHeader("X-Inertia", "true")
	stale := inertia.WithHeader("X-Inertia-Version", "outdated-for-test").Get("/products").AssertStatus(409).AssertHeader(robots, noIndex)
	inertia.WithHeader("X-Inertia-Version", stale.Header.Get("X-Inertia-Version")).Get("/products").
		AssertOK().AssertHeader(robots, noIndex)
	shop.Get("/products/bozza").AssertNotFound().AssertHeader(robots, noIndex)
	shop.Get("/cart").AssertOK().AssertHeader(robots, noIndex)
	shop.Get("/register").AssertOK().AssertHeader(robots, noIndex)
	shop.Get("/en/pages/negozio").AssertOK().AssertHeader(robots, index)
	shop.Get("/en/pages/contatti").AssertOK().AssertHeader(robots, noIndex)
	shop.Get("/robots.txt").AssertOK().AssertSee("/sitemap.xml").AssertHeader(robots, index)
	shop.Get("/sitemap.xml").AssertOK().AssertHeader("Content-Type", "application/xml; charset=utf-8").
		AssertSee("<sitemapindex").AssertSee("/sitemap-catalog.xml").AssertSee("/sitemap-products.xml?page=1")
	shop.Get("/sitemap-catalog.xml").AssertOK().AssertSee("/pages/negozio").AssertSee("/en/pages/negozio").
		AssertSee("/pages/contatti").AssertDontSee("/en/pages/contatti").AssertDontSee("/pages/privata")
	shop.Get("/sitemap-products.xml?page=1").AssertOK().AssertHeader(robots, index).
		AssertSee("/products/pubblico").AssertDontSee("/products/bozza")
	shop.Get("/sitemap-products.xml?page=2").AssertNotFound().AssertHeader(robots, noIndex)

	imagePath := fmt.Sprintf("/catalog-media/%d/original", image)
	shop.Get(imagePath).AssertOK().AssertHeader(robots, index)
	conditional := shop.WithHeader("If-Modified-Since", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat))
	conditional.Get(imagePath).AssertStatus(304).AssertHeader(robots, index).AssertHeader("Cache-Control", "no-cache")
	shop.Get(fmt.Sprintf("/catalog-media/%d/thumbnail", image)).AssertNotFound().AssertHeader(robots, noIndex)
	admin.PutJSON(identity, map[string]any{"revision": 1, "indexing_enabled": false, "logo_media_id": image}).AssertRedirect(identity)
	conditional.Get(imagePath).AssertStatus(304).AssertHeader(robots, noIndex).AssertHeader("Cache-Control", "no-cache")
	shop.Get("/sitemap.xml").AssertNotFound()
}

func TestStorefrontMaintenanceRunsBeforeSessionsAndLeavesAdminAvailable(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	const identity = "/admin/content/identity"
	const status = maintenance.StatusPath
	shop.Get(status).AssertNoContent().AssertHeader("Cache-Control", "no-store").AssertHeaderMissing("Set-Cookie")
	shop.Head(status).AssertNoContent()
	admin.PutJSON(identity, map[string]any{"revision": 0, "maintenance_enabled": true}).AssertUnauthorized()
	admin = admin.ActingAs(&owner)
	ctx := shop.Context()
	logo, err := media.Files.InsertGetID(ctx, db.Values{"folder_id": 1, "name": "logo.png", "storage_key": "closed-logo", "content_type": "image/png", "width": 64, "height": 64, "byte_size": 4, "created_at": date.Now(ctx)})
	if err != nil {
		t.Fatal(err)
	}
	if err := shop.Disk(media.Disk).Put(ctx, "closed-logo/thumbnail.png", []byte("logo")); err != nil {
		t.Fatal(err)
	}
	admin.PutJSON(identity, map[string]any{"revision": 0, "maintenance_enabled": true, "name": "Moda & Stile",
		"contact_email": "aiuto@example.com", "logo_media_id": logo}).AssertRedirect(identity)

	policy, err := maintenance.ContentSecurityPolicy()
	if err != nil {
		t.Fatal(err)
	}
	shop.Get("/").AssertStatus(503).AssertSee("Negozio in manutenzione").AssertSee("Store under maintenance").
		AssertHeader("X-Robots-Tag", "noindex, nofollow").AssertHeader("Cache-Control", "no-store").
		AssertHeader("Retry-After", "300").AssertHeaderMissing("Set-Cookie").
		AssertHeader("Content-Security-Policy", policy).AssertSee(status).
		AssertSee("<span>Moda &amp; Stile</span>").AssertSee(`href="mailto:aiuto@example.com"`).
		AssertSee("data:image/png;base64,bG9nbw==")
	if body := shop.Head("/").AssertStatus(503).Body; body != "" {
		t.Fatal("maintenance HEAD included a response body")
	}
	closed := shop.Get(status).AssertStatus(503).AssertHeader("Cache-Control", "no-store").
		AssertHeader("Retry-After", "300").AssertHeaderMissing("Set-Cookie")
	if closed.Body != "" {
		t.Fatal("status disclosed the maintenance response body")
	}
	spa := shop.WithHeader("X-Inertia", "true")
	spa.Get("/en/products?q=shirt").AssertStatus(409).AssertHeader("X-Inertia-Location", "/en/products?q=shirt").
		AssertHeaderMissing("Set-Cookie")
	spa.PostJSON("/cart/items", map[string]any{"product_id": 1}).AssertStatus(409).
		AssertHeader("X-Inertia-Location", "/").AssertHeaderMissing("Set-Cookie")
	shop.PostJSON("/cart/items", map[string]any{"product_id": 1}).AssertStatus(503).AssertHeaderMissing("Set-Cookie")
	shop.AssertDatabaseCount("shop_carts", 0)
	shop.Get("/up").AssertOK()
	shop.Get("/robots.txt").AssertOK().AssertHeaderMissing("Set-Cookie")
	admin.Get(identity).AssertOK().AssertProp("store.maintenance_enabled", true)
	admin.PutJSON(identity, map[string]any{"revision": 0, "maintenance_enabled": false}).AssertUnprocessable()
	shop.Get("/products").AssertStatus(503)
	admin.PutJSON(identity, map[string]any{"revision": 1, "maintenance_enabled": false}).AssertRedirect(identity)
	shop.Get(status).AssertNoContent().AssertHeader("Cache-Control", "no-store").AssertHeaderMissing("Set-Cookie")
	shop.Get("/products").AssertOK()
}

func TestMaintenanceStatusStaysClosedIfSettingsCannotBeRead(t *testing.T) {
	shop := tests.New(t)
	if _, err := db.Table("store_identity").WhereEq("id", 1).Delete(shop.Context()); err != nil {
		t.Fatal(err)
	}
	res := shop.Get(maintenance.StatusPath).AssertStatus(http.StatusServiceUnavailable).
		AssertHeader("Cache-Control", "no-store").AssertHeaderMissing("Set-Cookie")
	if res.Body != "" {
		t.Fatal("unavailable status included a response body")
	}
}

func TestStorefrontMaintenancePreviewRequiresLivePanelSession(t *testing.T) {
	for _, encrypted := range []string{"false", "true"} {
		t.Run("encrypted="+encrypted, func(t *testing.T) {
			checkMaintenancePreview(t, encrypted)
		})
	}
}

func checkMaintenancePreview(t *testing.T, encrypted string) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop, laraveltest.Env(map[string]string{"SESSION_DRIVER": "database", "SESSION_ENCRYPT": encrypted, "SESSION_LIFETIME": "10"}))
	panel := admin.Context()
	bootstrap.BindPreview(func(context.Context) context.Context { return panel }, shop.Context())
	owner := admin.Create(factories.User.State(factories.Admin))
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(shop.Context(), db.Values{"maintenance_enabled": true, "indexing_enabled": true}); err != nil {
		t.Fatal(err)
	}
	login := admin.Post("/admin/login", credentials(owner.Email, "password")).AssertRedirect("/admin")
	const name = adminaccess.PreviewCookie
	raw := func(h http.Header) string {
		for _, c := range (&http.Response{Header: h}).Cookies() {
			if c.Name == name && c.HttpOnly && c.Path == "/" && c.Domain == "" {
				return cookie.Unescape(c.Value)
			}
		}
		t.Fatal("missing host-only preview cookie")
		return ""
	}
	token := raw(login.Header)
	operatorName, edit, allowed := adminaccess.CatalogAccess(panel, token)
	_, _, tampered := adminaccess.CatalogAccess(panel, token+"x")
	if operatorName != owner.Name || !edit || !allowed || tampered {
		t.Fatal("invalid central catalog authorization")
	}
	admin.NewBrowser().WithCookie("retepromo_admin_session", token).Get("/admin").AssertRedirect("/admin/login")
	shop.Get("/").AssertStatus(503)
	shop.NewBrowser().ActingAs(&models.Customer{ID: owner.ID}).Get("/products").AssertStatus(503)
	shop.WithCookie(name, token+"x").Get("/").AssertStatus(503)
	preview := shop.NewBrowser().WithCookie(name, token)
	preview.Get("/").AssertOK().AssertGuest().AssertHeader("Cache-Control", "no-store").AssertHeader("X-Robots-Tag", "noindex, nofollow")
	preview.Head("/products").AssertOK().AssertHeader("Cache-Control", "no-store")
	preview.Get(maintenance.StatusPath).AssertNoContent().AssertHeaderMissing("Set-Cookie")
	spa := preview.WithHeader("X-Inertia", "true")
	stale := spa.WithHeader("X-Inertia-Version", "stale").Get("/products").AssertStatus(409)
	spa.WithHeader("X-Inertia-Version", stale.Header.Get("X-Inertia-Version")).Get("/products").AssertOK()
	preview.PostJSON("/cart/items", map[string]any{"product_id": 1}).AssertStatus(503)
	admin.Post("/admin/logout", nil).AssertGuest().AssertCookieExpired(name)
	if _, _, ok := adminaccess.CatalogAccess(panel, token); ok {
		t.Fatal("catalog survived logout")
	}
	preview.Get("/").AssertStatus(503)
	preview.Get(maintenance.StatusPath).AssertStatus(503)
	admin.Post("/admin/login", credentials(owner.Email, "password")).AssertRedirect("/admin")
	renewed := shop.NewBrowser().WithCookie(name, raw(admin.Get("/admin").AssertOK().Header))
	renewed.Get("/products").AssertOK()
	admin.Travel(11 * time.Minute)
	renewed.Get("/products").AssertStatus(503)
	admin.TravelBack()
	renewed.Get("/products").AssertOK()
	if _, err := db.Table("users").WhereEq("id", owner.ID).Update(shop.Context(), db.Values{"admin_access_version": owner.AdminAccessVersion + 1}); err != nil {
		t.Fatal(err)
	}
	renewed.Get("/products").AssertStatus(503)
}
