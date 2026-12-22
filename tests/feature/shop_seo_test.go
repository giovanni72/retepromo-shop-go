package feature_test

import (
	"os"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/tests"
)

func TestShopSEOSettingsAndPublicMetadata(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const settings = "/admin/marketing/seo"
	admin.NewBrowser().PutJSON(settings, map[string]any{}).AssertUnauthorized()
	admin.Get(settings).AssertInertia("Admin/SEO").AssertProp("record.revision", 0)
	model := map[string]any{"kind": "products", "locale": "it", "title": "Compra {prodotto}", "description": "Scopri {nome}", "revision": 0, "target": 0}
	admin.WithoutRedirects().PutJSON(settings, model).AssertStatus(302)
	admin.PutJSON(settings, model).AssertStatus(422)
	admin.Get(settings).AssertProp("record.revision", 1)
	model["revision"] = 1
	model["title"] = "Compra {nome}"
	admin.WithoutRedirects().PutJSON(settings, model).AssertStatus(302)
	admin.Get(settings).AssertProp("record.revision", 2)
	admin.PutJSON(settings, model).AssertStatus(422)
	model["title"] = "{nonprevista}"
	model["revision"] = 2
	admin.PutJSON(settings, model).AssertStatus(422)
	product := catalogProductData("penna", "PEN")
	product["status"], product["stock"], product["price"], product["tax_class_id"], product["image_key"] = "published", 8, "10,00", catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT"), "/catalog/penna.jpg"
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	admin.Get(settings).AssertProp("diagnostics.products", 1).AssertProp("diagnostics.missing", 1)
	shop.Get("/products/penna").AssertOK().AssertSeeHTML(`id="load-help"`).AssertTitle("Compra penna").AssertMeta("description", "Scopri penna").AssertMeta("og:type", "product").AssertMeta("twitter:card", "summary_large_image").AssertSchema("Product").AssertSchema("BreadcrumbList").AssertSee("priceCurrency")
	admin.WithoutRedirects().PutJSON("/admin/content/identity", map[string]any{"revision": 0, "indexing_enabled": true}).AssertStatus(302)
	shop.Get("/sitemap-products.xml?page=1&extra=x").AssertHeader("X-Robots-Tag", "noindex, nofollow")
	shop.Get("/sitemap-products.xml?page=1").AssertOK().AssertSee("image:loc").AssertSee("/catalog/penna.jpg")
	ctx := shop.Context()
	for _, action := range []string{"INSERT", "UPDATE"} {
		count, err := db.Table("operation_events").WhereEq("resource", "store_seo").WhereEq("resource_key", "products/it/0").WhereEq("administrator_id", owner.ID).WhereEq("action", action).Count(ctx)
		if err != nil || count != 1 {
			t.Fatalf("registro SEO %s: %d %v", action, count, err)
		}
	}
	id := catalogID(t, admin, "catalog_products", "slug", "penna")
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"seo_title": "Titolo IT", "seo_description": "Descrizione IT"}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/en/products/penna").AssertTitle("Titolo IT").AssertMeta("description", "Descrizione IT")
	admin.WithoutRedirects().PutJSON(settings, map[string]any{"kind": "products", "locale": "en", "title": "Buy {nome}", "description": "Discover {nome}", "revision": 0, "target": 0}).AssertStatus(302)
	shop.Get("/en/products/penna").AssertTitle("Buy penna").AssertMeta("description", "Discover penna")
	admin.WithoutRedirects().PutJSON(settings, map[string]any{"kind": "products", "locale": "en", "slug": "penna", "title": "Single EN", "description": "", "revision": 0, "target": id}).AssertStatus(302)
	shop.Get("/en/products/penna").AssertTitle("Single EN").AssertMeta("description", "Discover penna")
	shop.Get("/products/penna").AssertTitle("Titolo IT").AssertMeta("description", "Descrizione IT")
	if _, err := db.Exec(ctx, "UPDATE store_identity SET primary_locale='en',italian_enabled=true,english_enabled=true,italian_prefix_published=true WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO catalog_products_translations(entity_id,locale,name,seo_title,seo_description) VALUES (?,'en','Pen','Manual EN','Description EN') ON CONFLICT(entity_id,locale) DO UPDATE SET seo_title='Manual EN',seo_description='Description EN'", id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"seo_title": "", "seo_description": ""}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/it/products/penna").AssertTitle("Compra penna").AssertMeta("description", "Scopri penna")
	shop.Get("/products/penna").AssertTitle("Manual EN").AssertMeta("description", "Description EN")
	if _, err := db.Exec(ctx, "UPDATE store_identity SET primary_locale='it' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"penna-2", "penna-3"} {
		if _, err := db.Table("catalog_products").WhereEq("model", "PEN").Update(ctx, db.Values{"slug": slug, "seo_title": "Titolo dedicato"}); err != nil {
			t.Fatal(err)
		}
	}
	shop.NewBrowser().WithoutRedirects().Get("/products/penna").AssertStatus(301).AssertHeader("Cache-Control", "no-store").AssertRedirect("/products/penna-3")
	shop.Get("/products/penna-3").AssertTitle("Titolo dedicato")
	if _, err := db.Table("catalog_products").WhereEq("model", "PEN").Update(ctx, db.Values{"status": "draft"}); err != nil {
		t.Fatal(err)
	}
	shop.WithoutRedirects().Get("/products/penna").AssertNotFound()
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"status": "published", "slug": "penna"}); err != nil {
		t.Fatal(err)
	}
	shop.NewBrowser().WithoutRedirects().Get("/products/penna-3").AssertStatus(301).AssertHeader("Cache-Control", "no-store").AssertRedirect("/products/penna")
	shop.NewBrowser().WithoutRedirects().Get("/products/penna").AssertOK()
}

func TestShopSEOTaxonomyAndTranslations(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.WithoutRedirects().PutJSON("/admin/content/identity", map[string]any{"revision": 0, "indexing_enabled": true}).AssertStatus(302)
	for path, table := range map[string]string{"brands": "catalog_brands", "catalog": "catalog_categories"} {
		id, err := db.Table(table).InsertGetID(shop.Context(), db.Values{"slug": "tessuti", "name": "Tessuti"})
		if err != nil {
			t.Fatal(err)
		}
		const settings = "/admin/marketing/seo"
		admin.Get(settings+"?kind="+path+"&locale=en&slug=tessuti").AssertProp("target", id)
		admin.WithoutRedirects().PutJSON(settings, map[string]any{"kind": path, "locale": "en", "slug": "tessuti", "target": id, "revision": 0, "title": "Buy {nome}"}).AssertStatus(302)
		shop.Get("/en/" + path + "/tessuti").AssertTitle("Buy Tessuti")
		shop.Get("/" + path + "/tessuti").AssertTitle("Tessuti")
		shop.Get("/sitemap-catalog.xml").AssertSee("/en/" + path + "/tessuti")
		if _, err := db.Table(table).WhereEq("id", id).Update(shop.Context(), db.Values{"slug": "tessuti-nuovi"}); err != nil {
			t.Fatal(err)
		}
		shop.WithoutRedirects().Get("/en/" + path + "/tessuti").AssertStatus(301).AssertRedirect("/en/" + path + "/tessuti-nuovi")
		shop.Get("/en/" + path + "/tessuti-nuovi").AssertTitle("Buy Tessuti")
	}
}

func TestShopSEOWithNode(t *testing.T) {
	port := os.Getenv("TEST_SHOP_SSR_PORT")
	if port == "" {
		t.Skip("Richiede il renderer SSR locale di prova")
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		t.Fatal(err)
	}
	env := laraveltest.Env(map[string]string{"INERTIA_SSR": "true", "INERTIA_SSR_URL": "http://127.0.0.1:" + port})
	shop := tests.New(t, env)
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	product := catalogProductData("prova-render", "TEST-SSR")
	product["status"], product["stock"], product["price"], product["tax_class_id"] = "published", 8, "10,00", catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	product["seo_title"] = "Titolo pubblico"
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	shop.Get("/products/prova-render").AssertOK().AssertTitle("Titolo pubblico").AssertSeeText("prova-render").AssertSchema("Product").AssertSeeHTML(`data-server-rendered="true"`).AssertDontSeeHTML(`id="load-help"`).AssertSeeHTML("<h1")
	shop.Get("/products").AssertOK().AssertSeeHTML(`data-server-rendered="true"`).AssertDontSeeHTML(`id="load-help"`).AssertSeeHTML("<h1").AssertTitle("Prodotti")
	admin.Get("/admin/marketing/seo").AssertOK().AssertSeeText("Modelli e singole pagine")
}

func TestLocalizedProductPermalinks(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	admin.PutJSON(presentationPath+"/languages", map[string]any{"order": "it,en,fr", "primary": "it", "italian": true, "english": true, "revision": 0}).AssertRedirect(presentationPath)
	admin.WithoutRedirects().PutJSON("/admin/content/identity", map[string]any{"revision": 0, "indexing_enabled": true}).AssertStatus(302)
	item := catalogProductData("penna", "PEN")
	item["status"], item["stock"], item["tax_class_id"] = "published", 8, catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "penna")
	const settings = "/admin/marketing/seo"
	admin.WithoutRedirects().PutJSON(settings, map[string]any{"kind": "products", "locale": "fr", "target": 0, "exclude_missing": true}).AssertStatus(302)
	shop.Get("/fr/products/penna").AssertHeader("X-Robots-Tag", "noindex, nofollow")
	shop.Get("/sitemap-products.xml").AssertDontSee("/fr/products/penna")
	if _, err := db.Exec(shop.Context(), "INSERT INTO catalog_products_translations(entity_id,locale,name) VALUES (?,'fr','Stylo')", id); err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"kind": "products", "locale": "fr", "target": id, "slug": "penna", "local_slug": "stylo", "title": "Stylo bleu"}
	admin.WithoutRedirects().PutJSON(settings, input).AssertStatus(302)
	shop.WithoutRedirects().Get("/fr/products/penna?quantity=2").AssertStatus(301).AssertRedirect("/fr/products/stylo?quantity=2")
	shop.Get("/fr/products/stylo").AssertTitle("Stylo bleu").AssertMeta("og:locale", "fr_FR")
	shop.Get("/sitemap-products.xml").AssertSee("/fr/products/stylo")
	input["revision"], input["local_slug"] = 1, "stylo-bleu"
	admin.WithoutRedirects().PutJSON(settings, input).AssertStatus(302)
	shop.WithoutRedirects().Get("/fr/products/stylo").AssertStatus(301).AssertRedirect("/fr/products/stylo-bleu")
}
