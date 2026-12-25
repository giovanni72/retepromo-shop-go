package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/tests"
)

func TestStorefrontSearchCarriesTheLiteralTermAndFiltersThroughPagination(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	add := func(table string, values db.Values) int64 {
		t.Helper()
		id, err := db.Table(table).InsertGetID(ctx, values)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	parent := add("catalog_categories", db.Values{"name": "Borse", "slug": "borse"})
	child := add("catalog_categories", db.Values{"name": "Tessuto", "slug": "tessuto", "parent_id": parent})
	add("catalog_categories", db.Values{"name": "Categoria vuota", "slug": "vuota"})
	brand := add("catalog_brands", db.Values{"name": "Marca prova", "slug": "marca-prova"})
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(ctx, `
		INSERT INTO catalog_products (name,model,slug,brand_id,tax_class_id,price_cents,stock,status,created_at,updated_at)
		SELECT 'Campione '||lpad(n::text,2,'0'), 'RICERCA-'||n, 'campione-ricerca-'||n, ?, ?, 1200, 5, 'published', now(), now()
		FROM generate_series(1,45) n`, brand, tax); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_product_categories(product_id,category_id) SELECT id,? FROM catalog_products WHERE model LIKE 'RICERCA-%'`, child); err != nil {
		t.Fatal(err)
	}
	const term = "Caffè & tè / 50% +"
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products_translations (entity_id,locale,description)
		SELECT id, 'en', ? FROM catalog_products WHERE model LIKE 'RICERCA-%'`, term); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(ctx, db.Values{"indexing_enabled": true}); err != nil {
		t.Fatal(err)
	}

	const start = "/en/search"
	const search = start + "/Caff%C3%A8%20%26%20t%C3%A8%20%2F%2050%25%20%2B"
	const filters = "available=true&brand=marca-prova&category=borse&per_page=42"
	shop.WithoutRedirects().Get(start+"?q="+url.QueryEscape(" "+term+" ")+"&"+filters+"&page=3").
		AssertStatus(303).AssertRedirect(search+"?"+filters).AssertCookie("retepromo_catalog_page_size", "42")
	first := shop.Get(search+"?"+filters).AssertInertia("Shop/Products/Index").
		AssertHeader("Content-Language", "en").AssertHeader("X-Robots-Tag", "noindex, nofollow").
		AssertProp("scope", "search").AssertProp("basePath", search[len("/en"):]).
		AssertProp("filters.q", term).AssertProp("products.total", 45).AssertProp("products.to", 42).
		AssertProp("categories.0.slug", "borse").AssertProp("categories.1.slug", "tessuto").AssertPropMissing("categories.2")
	next, err := url.Parse(first.Prop[string]("products.next_page_url"))
	if err != nil || next.EscapedPath() != search || next.Query().Has("q") || next.Query().Get("page") != "2" ||
		next.Query().Get("per_page") != "42" || next.Query().Get("brand") != "marca-prova" ||
		next.Query().Get("category") != "borse" || next.Query().Get("available") != "true" {
		t.Fatalf("il collegamento alla seconda pagina ha perso il contesto della ricerca: %v, %v", next, err)
	}
	shop.Get(next.RequestURI()).AssertProp("filters.q", term).AssertProp("products.from", 43).AssertProp("products.to", 45)
	shop.Get(search+"?"+filters+"&page=999").AssertProp("products.current_page", 2)
	shop.Get(search+"?q=altro").AssertProp("filters.q", term).AssertProp("products.total", 45)
	shop.Get("/en/products?q="+url.QueryEscape(term)).AssertProp("products.total", 45)
	shop.Get(search).AssertHeader("X-Robots-Tag", "noindex, nofollow")
}

func TestStorefrontSearchValidatesAndRedirectsNativeGetRequests(t *testing.T) {
	shop := tests.New(t)
	if _, err := db.Exec(shop.Context(), `
		INSERT INTO catalog_categories (name,slug,active) VALUES ('Borse','borse',true),('Nascosta','nascosta',false);
		INSERT INTO catalog_brands (name,slug,active) VALUES ('Marchio prova','marchio-prova',true),('Marchio nascosto','marchio-nascosto',false)`); err != nil {
		t.Fatal(err)
	}
	shop.WithoutRedirects().Get("/search?q=+").AssertStatus(303).AssertRedirect("/products")
	shop.WithoutRedirects().Get("/en/search?category=borse&brand=marchio-prova&available=true").
		AssertStatus(303).AssertRedirect("/en/catalog/borse?available=true&brand=marchio-prova")
	shop.WithoutRedirects().Get("/en/search?category=borse&brand=marchio-prova&scope=brand").
		AssertStatus(303).AssertRedirect("/en/brands/marchio-prova?category=borse")
	shop.WithoutRedirects().Get("/search?brand=marchio-prova").AssertStatus(303).AssertRedirect("/brands/marchio-prova")
	shop.Get("/search?category=nascosta").AssertNotFound()
	shop.Get("/search?brand=marchio-nascosto").AssertNotFound()
	for _, invalid := range []string{
		"/search?q=%00", "/search?q=a%0Ab", "/search?q=" + strings.Repeat("x", 121), "/search?q=a&per_page=43",
		"/search?q=a&category=due%2Fcategorie", "/search/a?page=0", "/search/a?page=1000001", "/search/%20", "/search/a%00b", "/search/%FF",
	} {
		shop.Get(invalid).AssertStatus(400)
	}
	for _, pair := range []struct{ term, path string }{
		{".", "/search/.%20"}, {"..", "/search/..%20"}, {"%2F", "/search/%252F"}, {"a?b#c", "/search/a%3Fb%23c"},
	} {
		shop.WithoutRedirects().Get("/search?q=" + url.QueryEscape(pair.term)).AssertStatus(303).AssertRedirect(pair.path)
		shop.Get(pair.path).AssertProp("filters.q", pair.term).AssertProp("products.data", []any{})
	}
}

func TestSearchKeepsWildcardsLiteralAndClampsTheLastPage(t *testing.T) {
	shop := tests.New(t)
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(shop.Context(), `INSERT INTO catalog_products (name,model,slug,tax_class_id,status)
 SELECT CASE WHEN n<=22 THEN 'Promo!_50%' ELSE 'Promo!X500' END,'LIT-'||n,'lit-'||n,?,'published'
 FROM generate_series(1,23) n`, tax); err != nil {
		t.Fatal(err)
	}
	shop.Get("/search/promo!_50%25?page=200").AssertInertia("Shop/Products/Index").
		AssertProp("products.total", 22).AssertProp("products.current_page", 2).
		AssertProp("products.data.0.slug", "lit-22").AssertPropMissing("products.data.1")
}

func TestSearchKeepsOnlyVisibleMatchesAndLinkedCategories(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products (id,name,model,slug,status,tax_class_id,image_key)
   VALUES (801,'Pubblico','PROVA-1','prova-1','published',?,'/public.jpg'),
          (802,'Privato','PROVA-2','prova-2','draft',?,'/private.jpg')`, tax, tax); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO catalog_categories(id,name,slug) VALUES(801,'Accessori','accessori')`,
		`INSERT INTO catalog_categories(id,name,slug,parent_id) VALUES(802,'Cappelli','cappelli',801)`,
		`INSERT INTO catalog_product_categories(product_id,category_id) VALUES(801,802),(802,802)`,
		`INSERT INTO catalog_options(id,name) VALUES(801,'Misura')`,
		`INSERT INTO catalog_option_values(id,option_id,name) VALUES(801,801,'S'),(802,801,'M')`,
		`INSERT INTO catalog_product_options(product_id,option_id,position) VALUES(801,801,1)`,
		`INSERT INTO catalog_variants(product_id,value_ids,sku,price_cents,active)
 VALUES(801,'[801]','PROVA-S',200,true),(801,'[802]','PROVA-M',100,false)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	shop.Get("/search/prova").AssertProp("products.total", 1).AssertProp("products.data.0.slug", "prova-1").
		AssertProp("products.data.0.sizes.values", []string{"S"}).
		AssertProp("categories.1.slug", "cappelli").AssertProp("catalogNavigation.category_photos.cappelli.image", "/public.jpg")
	shop.Get("/search/prova-s").AssertProp("products.total", 1)
	shop.Get("/search/prova-m").AssertProp("products.total", 0)
	if _, err := db.Exec(ctx, "UPDATE catalog_variants SET active=false WHERE product_id=801"); err != nil {
		t.Fatal(err)
	}
	shop.Get("/search/prova").AssertProp("products.total", 0).AssertPropMissing("categories.0").
		AssertPropMissing("catalogNavigation.category_photos.cappelli")
}
