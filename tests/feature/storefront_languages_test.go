package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/tests"
)

func TestStorefrontLanguageSettingsApplyToCanonicalURLsAndShopping(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	setting := presentationPath + "/languages"
	admin.Get(presentationPath).AssertProp("languages.primary", "it").AssertProp("languages.english", true)
	shop.Get("/it/products").AssertNotFound()
	const identity = "/admin/content/identity"
	admin.PutJSON(identity, map[string]any{"revision": 0, "indexing_enabled": true}).AssertRedirect(identity)
	data := catalogProductData("borsa-lingua", "BORSA-LINGUA")
	data["status"], data["price"], data["stock"] = "published", "12,20", 10
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	data["english"] = map[string]any{"name": "Canvas bag", "description": "Reinforced handle"}
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "borsa-lingua")
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": false})).AssertRedirect(methods)
	admin.PutJSON(setting, map[string]any{"primary": "en", "english": false, "italian": true, "revision": 0}).AssertUnprocessable()
	admin.PutJSON(setting, map[string]any{"primary": "en", "english": true, "italian": true, "revision": 0}).AssertRedirect(presentationPath)
	admin.PutJSON(setting, map[string]any{"primary": "it", "english": true, "italian": true, "revision": 0}).AssertUnprocessable()
	admin.Get(presentationPath).AssertProp("languages.primary", "en").AssertProp("languages.revision", 1)
	const pages = "/admin/content/pages"
	admin.WithoutRedirects().PostJSON(pages, map[string]any{"slug": "negozio-lingua", "name": "Informazioni", "name_en": "Information",
		"body_en": "Delivery information", "published": true}).AssertStatus(302)

	shop.Get("/").AssertHeader("Content-Language", "en").AssertProp("storeLocale", "en").
		AssertProp("storeLanguages.primary", "en")
	shop.Get("/it").AssertHeader("Content-Language", "it").AssertProp("storeLocale", "it")
	shop.Get("/products/borsa-lingua").AssertProp("product.name", "Canvas bag")
	shop.Get("/it/products/borsa-lingua").AssertProp("product.name", "borsa-lingua").AssertProp("product.description", "Reinforced handle")
	shop.Get("/it/products?q=reinforced").AssertProp("products.data.0.name", "borsa-lingua")
	shop.Get("/pages/negozio-lingua").AssertProp("name", "Information")
	shop.Get("/it/pages/negozio-lingua").AssertProp("name", "Informazioni").AssertProp("body", "Delivery information")
	shop.WithoutRedirects().Get("/en/products?q=bag").AssertStatus(301).AssertRedirect("/products?q=bag").
		AssertHeader("Cache-Control", "no-store")
	shop.WithoutRedirects().Get("/en/search/bag%2Fcase?per_page=42").AssertStatus(301).
		AssertRedirect("/search/bag%2Fcase?per_page=42")
	shop.Get("/search/bag%2Fcase").AssertProp("filters.q", "bag/case").AssertProp("storeLocale", "en")
	inertia := shop.WithHeader("X-Inertia", "true")
	refresh := inertia.WithHeader("X-Inertia-Version", "stale").Get("/products").AssertStatus(409)
	inertia.WithHeader("X-Inertia-Version", refresh.Header.Get("X-Inertia-Version")).Get("/en/products?q=bag").AssertStatus(409).
		AssertHeader("X-Inertia-Location", "/products?q=bag")
	shop.Get("/en/unknown").AssertNotFound()
	shop.Get("/sitemap-catalog.xml").AssertSee("/it/pages/negozio-lingua").AssertDontSee("/en/pages/negozio-lingua")
	shop.Get("/sitemap-products.xml").AssertSee("/it/products/borsa-lingua").AssertDontSee("/en/products/borsa-lingua")

	shop.PostJSON("/it/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/it/cart?country=IT")
	shop.Get("/cart").AssertProp("quote.lines.0.quantity", 2)
	shop.Get("/it/checkout?country=IT").AssertRedirect("/it/login")
	admin.PutJSON(setting, map[string]any{"primary": "en", "english": true, "italian": false, "revision": 1}).AssertRedirect(presentationPath)
	shop.WithoutRedirects().Get("/it/cart?country=IT").AssertStatus(301).AssertRedirect("/cart?country=IT")
	shop.Get("/cart").AssertProp("quote.lines.0.quantity", 2).AssertProp("storeLanguages.italian", false)
	shop.Get("/sitemap-catalog.xml").AssertDontSee("/it/pages/negozio-lingua")
	shop.Get("/sitemap-products.xml").AssertDontSee("/it/products/borsa-lingua")
}

func TestStorefrontLanguageSwitchPreservesIssuedVerificationAndCheckoutReturn(t *testing.T) {
	shop := tests.New(t)
	emails := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	data := catalogProductData("checkout-cambio-lingua", "CHECKOUT-CAMBIO-LINGUA")
	data["status"], data["stock"] = "published", 8
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "checkout-cambio-lingua")
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": false})).AssertRedirect(methods)
	shop.PostJSON("/en/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/en/cart?country=IT")
	shop.Get("/en/checkout?country=IT").AssertRedirect("/en/login")
	email := "language-switch@example.test"
	password := "Language-switch-test-password"
	register := url.Values{
		"first_name": {"Ada"}, "last_name": {"Rossi"}, "email": {email},
		"password": {password}, "password_confirmation": {password},
	}
	shop.Post("/en/register", register).AssertRedirect("/en/verify-email").AssertAuthenticated()
	queued := emails.Queued[mails.CustomerVerification]()
	if len(queued) != 1 {
		t.Fatal("attesa una conferma email")
	}
	previous := mustParseLink(t, queued[0].Mailable.URL)
	if !strings.HasPrefix(previous.Path, "/en/verify-email/") {
		t.Fatalf("percorso firmato inatteso: %q", previous.Path)
	}
	setting := presentationPath + "/languages"
	admin.PutJSON(setting, map[string]any{"primary": "en", "english": true, "italian": true, "revision": 0}).AssertRedirect(presentationPath)
	shop.Get(previous.RequestURI() + "&modified=1").AssertForbidden()
	shop.Get(previous.RequestURI()).AssertRedirect("/checkout?country=IT")
	shop.Get("/checkout?country=IT").AssertProp("signedIn", true).AssertProp("verified", true).
		AssertProp("quote.cart.lines.0.quantity", 2)
	shop.Post("/it/logout", nil).AssertRedirect("/it/login").AssertGuest()
	shop.PostJSON("/it/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/it/cart?country=IT")
	shop.Get("/it/checkout?country=IT").AssertRedirect("/it/login")
	shop.Post("/it/login", credentials(email, password)).AssertRedirect("/it/checkout?country=IT").AssertAuthenticated()
}

func TestAdditionalStoreLanguages(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	path := presentationPath + "/languages"
	shop.Get("/fr/login").AssertNotFound()
	for _, order := range []string{"fr,fr", "fr,bad", "fr,../"} {
		admin.PutJSON(path, map[string]any{"order": order, "primary": "fr", "revision": 0}).AssertUnprocessable()
	}
	admin.PutJSON(path, map[string]any{"italian": true, "english": true, "primary": "it", "order": "fr,en,de,it", "revision": 0}).AssertRedirect(presentationPath)
	shop.Get("/fr/login").AssertProp("storeLocale", "fr").AssertHeader("Content-Language", "fr")
	shop.Get("/de/products").AssertProp("storeLocale", "de")
	shop.Get("/es/login").AssertNotFound()
	admin.PutJSON(path, map[string]any{"primary": "fr", "order": "fr", "revision": 1}).AssertRedirect(presentationPath)
	shop.Get("/login").AssertProp("storeLocale", "fr")
	shop.WithoutRedirects().Get("/fr/login").AssertStatus(301).AssertRedirect("/login")
	shop.WithoutRedirects().Get("/de/products?q=test").AssertStatus(301).AssertRedirect("/products?q=test")
}
