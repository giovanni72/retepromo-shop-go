package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/services"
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

func TestHeaderSearchRanksReferencesAndRecoversOnlyInferredCategories(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	brand, err := db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": "Russell", "slug": "russell"})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Table("catalog_categories").Insert(ctx, db.Values{"name": "Abbigliamento", "slug": "abbigliamento"}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO catalog_products (name,model,slug,brand_id,tax_class_id,price_cents,stock,status,created_at,updated_at)
 SELECT CASE WHEN n=25 THEN 'Z' ELSE 'A' END || ' T-shirt', CASE WHEN n=25 THEN 'JE180' ELSE 'JE180-'||n END, 'shirt-'||n, ?, ?, 1200, 5, CASE WHEN n=26 THEN 'draft' ELSE 'published' END, now(), now()
 FROM generate_series(1,26) n`, brand, tax); err != nil {
		t.Fatal(err)
	}
	shop.Get("/search/je180").AssertProp("products.data.0.model", "JE180").AssertProp("products.total", 25)
	shop.Get("/search-suggestions?q=je180").AssertStatus(200).AssertHeader("Cache-Control", "no-store").AssertJSONCount("", 5).AssertJSONPath("0.model", "JE180")
	shop.Get("/search-suggestions?q=JE180-26").AssertJSONCount("", 0)
	shop.Get("/search-suggestions?q=je").AssertStatus(400)
	if _, err = db.Exec(ctx, `INSERT INTO catalog_variants (product_id,sku,price_cents,stock,value_ids,created_at,updated_at)
 SELECT id,CASE WHEN model='JE180' THEN 'SKU-9' ELSE 'SKU-90' END,1200,5,'[1]',now(),now() FROM catalog_products WHERE model IN ('JE180','JE180-1')`); err != nil {
		t.Fatal(err)
	}
	shop.Get("/search/sku-9").AssertProp("products.data.0.model", "JE180").AssertProp("products.total", 2)
	shop.Get("/search-suggestions?q=sku-9").AssertJSONPath("0.model", "JE180")
	shop.Get("/en/search-suggestions?q=magliete").AssertStatus(200).AssertJSONPath("0.name", "A T-shirt")
	const query = "/search?header=true&q=t-shirt&category=abbigliamento&available=true&brand=russell"
	shop.WithoutRedirects().Get(query).AssertRedirect("/search/t-shirt?available=true&brand=russell&category=abbigliamento")
	shop.WithoutRedirects().Get(query + "&inferred=true").AssertRedirect("/search/t-shirt?available=true&brand=russell")
	shop.WithoutRedirects().Get(query + "&inferred=true&color=red").AssertRedirect("/search/t-shirt?available=true&brand=russell&category=abbigliamento&color=red")
	for _, term := range []string{"magliette", "maglietta", "magliete", "magliettee", "magliettaa", "magilette", "tshirt"} {
		shop.WithoutRedirects().Get("/search?header=true&q=" + term).AssertRedirect("/search/t-shirt")
	}
	shop.WithoutRedirects().Get("/search?header=true&q=maglietta1").AssertRedirect("/search/maglietta1")
	shop.WithoutRedirects().Get("/search?q=magliette").AssertRedirect("/search/magliette")
}

func TestHeaderSearchProbesPublicMatchesBeforeInference(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products (name,model,slug,tax_class_id,status)
	VALUES ('T-shirt','MODEL A','shirt-a',?,'published'),('Biro','TEST PRIVATE','test-private',?,'draft')`, tax, tax); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`INSERT INTO catalog_variants (product_id,sku,price_cents,stock,value_ids,active)
		SELECT id, 'SKU '||n, 1200, 5, ('['||n||']')::jsonb, n=1 FROM catalog_products CROSS JOIN generate_series(1,2) n WHERE model='MODEL A'`,
		`INSERT INTO catalog_products_translations (entity_id,locale,name) SELECT id,'en','Jersey' FROM catalog_products WHERE model='MODEL A'`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	const probe = "/search-suggestions?probe=true&q="
	for _, term := range []string{"shirt", "t-shirt", "magliete", "model a", "sku 1", "T"} {
		shop.GetJSON(probe+url.QueryEscape(term)).AssertOK().AssertHeader("Cache-Control", "no-store").AssertJSONPath("direct", true)
	}
	for _, term := range []string{"biro", "test private", "sku 2", "jersey", "cerco magliette", "shirt rossa", "%_"} {
		shop.GetJSON(probe+url.QueryEscape(term)).AssertOK().AssertJSONPath("direct", false)
	}
	shop.GetJSON("/en"+probe+"jersey").AssertOK().AssertJSONPath("direct", true)
	shop.GetJSON(probe).AssertStatus(400)
	shop.GetJSON(probe + strings.Repeat("x", 121)).AssertStatus(400)
}

func TestStorefrontTitleRelevancePrecedesAccessoriesAcrossPages(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products (name,description,model,slug,tax_class_id,status,sort_order)
	SELECT 'PENNE - Zenith '||lpad(n::text,2,'0'), 'Penna a sfera', 'P-'||n, 'pen-'||n, ?, 'published', 100
	FROM generate_series(1,22) n`, tax); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products(name,description,model,slug,tax_class_id,status)
	VALUES ('Astuccio per penne','Per una penna','CASE','case',?,'published'),
	('A portapenne','Portapenna','HOLDER','holder',?,'published'),
	('Agenda','Con penne e penna a sfera','DIARY','diary',?,'published'),
	('Zaino','', 'PENNE','exact-code',?,'published'),
	('Penne','', 'P-0','exact-name',?,'published'),
	('A [x]+','', 'RX','literal',?,'published')`, tax, tax, tax, tax, tax, tax); err != nil {
		t.Fatal(err)
	}
	shop.GetJSON("/search-suggestions?q=penne").AssertJSONPath("0.slug", "exact-code").AssertJSONPath("1.slug", "exact-name").AssertJSONPath("2.slug", "pen-1")
	shop.Get("/search/penne").AssertProp("products.total", 27).AssertProp("products.data.0.slug", "exact-code").
		AssertProp("products.data.1.slug", "exact-name").AssertProp("products.data.20.slug", "pen-19")
	shop.Get("/search/penne?page=2").AssertProp("products.data.0.slug", "pen-20").AssertProp("products.data.2.slug", "pen-22").
		AssertProp("products.data.3.slug", "case").AssertProp("products.data.4.slug", "holder").AssertProp("products.data.5.slug", "diary")
	shop.Get("/search/penna").AssertProp("products.data.0.slug", "pen-1")
	shop.GetJSON("/search-suggestions?q=penna+a+sfera").AssertJSONPath("0.slug", "pen-1")
	shop.Get("/search/%5Bx%5D%2B").AssertProp("products.total", 1).AssertProp("products.data.0.slug", "literal")
}

func TestHeaderProductSearchKeepsReferencesAndManualCategories(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	services.From(ctx).AISearch = true
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	category, err := db.Table("catalog_categories").InsertGetID(ctx, db.Values{"name": "Borracce", "slug": "borracce"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products (name,description,model,slug,status,stock,tax_class_id,sort_order)
	SELECT name,description,model,slug,'published',10,?,0 FROM (VALUES
	('BORRACCE - PORTABICCHIERE','Lanyard in poliestere','HOLDER','holder'),
	('BORRACCE - LIME','Portaborraccia in neoprene','CASE','case'),
	('Borraccia con porta bicchiere','Borraccia in acciaio','SET','set'),
	('SPRING','Borraccia termica','SPRING','spring'),
	('Astuccio per tazze','Astuccio per tazza','BOX','box'),
	('Borsa','Con tasca per borraccia','BAG','bag'),
	('Tazza con astuccio','Tazza in ceramica','MUG-1','mug-1'),
	('TAZZE - SUBLI MUG BOX', 'Tazza in ceramica','MUG-2','mug-2'),
	('BORSA TERMICA - Outdoor','Zaino con rivestimento termico','OUT','out'),
	('NOTES - Pocket Pen','160 pagine a righe','NOTES','notes'),
	('Custodia','Ricambio','bottles','exact-model')
	) t(name,description,model,slug)`, tax); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_product_categories(product_id,category_id) SELECT id,? FROM catalog_products WHERE model IN ('HOLDER','CASE','SET')`, category); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products(name,model,slug,status,stock,tax_class_id,sort_order)
	SELECT 'Borraccia '||n, 'W-'||n,'water-'||n,'published',10,?,20 FROM generate_series(1,20) n`, tax); err != nil {
		t.Fatal(err)
	}

	shop.Get("/catalog/borracce").AssertProp("products.total", 3)
	shop.Get("/search?header=true&q=HOLDER").AssertProp("products.data.0.model", "HOLDER")
	shop.Get("/search?header=true&q=portabicchiere").AssertProp("products.total", 1).AssertProp("products.data.0.model", "HOLDER")
	shop.Get("/search?header=true&q=tazze").AssertProp("products.total", 2)
	shop.Get("/search?header=true&q=penne").AssertProp("products.total", 0)
	shop.Get("/search?header=true&q=zaini").AssertProp("products.total", 1).AssertProp("products.data.0.model", "OUT")
	shop.GetJSON("/search-suggestions?q=portabicchiere").AssertJSONCount("", 1).AssertJSONPath("0.model", "HOLDER")
	shop.Get("/search?header=true&q=astucci+per+tazze").AssertProp("products.total", 1).AssertProp("products.data.0.model", "BOX")
	shop.Get("/en/search?header=true&q=bottles").AssertProp("products.data.0.model", "bottles")
	shop.Get("/search?header=true&q=borracce&category=borracce").AssertProp("products.total", 1).AssertProp("products.data.0.model", "SET")
	first := shop.Get("/search?header=true&q=borracce&available=true").AssertProp("products.total", 22).AssertProp("filters.product", true)
	next, err := url.Parse(first.Prop[string]("products.next_page_url"))
	if err != nil || next.Query().Get("product") != "true" {
		t.Fatal(next, err)
	}
	shop.Get(next.RequestURI()).AssertProp("products.from", 22).AssertProp("products.total", 22)
	shop.Get("/search/borracce?product=true&q=holder").AssertProp("products.total", 22)
	shop.Get("/search/HOLDER?product=true").AssertProp("products.total", 1).AssertProp("products.data.0.model", "HOLDER")
}
