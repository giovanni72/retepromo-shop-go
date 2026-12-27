package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestStorefrontTaxonomyPagesKeepLocalizedContentAndScopedFilters(t *testing.T) {
	shop := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "http://localhost:8000"}))
	ctx := shop.Context()
	insert := func(table string, values db.Values) int64 {
		t.Helper()
		id, err := db.Table(table).InsertGetID(ctx, values)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	top := insert("catalog_categories", db.Values{"name": "Abbigliamento", "slug": "abbigliamento", "description": "Catalogo tessile."})
	if err := db.Table("catalog_categories_translations").Insert(ctx, db.Values{"entity_id": top, "locale": "en", "name": "Clothing", "description": "Textile catalogue."}); err != nil {
		t.Fatal(err)
	}
	child := insert("catalog_categories", db.Values{"name": "Polo", "slug": "polo", "parent_id": top})
	hidden := insert("catalog_categories", db.Values{"name": "Livello nascosto", "slug": "nascosto", "parent_id": top, "active": false})
	belowHidden := insert("catalog_categories", db.Values{"name": "Gilet", "slug": "gilet", "parent_id": hidden})
	extra := insert("catalog_categories", db.Values{"name": "Accessori", "slug": "accessori"})
	foreign := insert("catalog_categories", db.Values{"name": "Ufficio", "slug": "ufficio"})
	brand := insert("catalog_brands", db.Values{"name": "Marca uno", "slug": "marca-uno", "description": "Una marca."})
	if err := db.Table("catalog_brands_translations").Insert(ctx, db.Values{"entity_id": brand, "locale": "en", "name": "Brand one", "description": "A brand description."}); err != nil {
		t.Fatal(err)
	}
	other := insert("catalog_brands", db.Values{"name": "Marca due", "slug": "marca-due"})
	insert("catalog_brands", db.Values{"name": "Marchio senza prodotti", "slug": "marchio-vuoto"})
	insert("catalog_brands", db.Values{"name": "Marchio inattivo", "slug": "marchio-inattivo", "active": false})
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(ctx, `
		INSERT INTO catalog_products (name,model,slug,brand_id,tax_class_id,price_cents,stock,status,created_at,updated_at)
		SELECT 'Campione '||lpad(n::text,2,'0'), 'LANDING-'||n, 'campione-tassonomia-'||n, ?::bigint, ?::bigint, 1200, 5, 'published', now(), now()
		FROM generate_series(1,23) n
		UNION ALL SELECT 'Gilet marca uno', 'GILET-UNO', 'gilet-marca-uno', ?, ?, 1200, 5, 'published', now(), now()
		UNION ALL SELECT 'Quaderno marca due', 'QUADERNO-DUE', 'quaderno-marca-due', ?, ?, 1200, 5, 'published', now(), now()`,
		brand, tax, brand, tax, other, tax); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_product_categories(product_id,category_id)
 SELECT id, CASE model WHEN 'GILET-UNO' THEN ?::bigint WHEN 'QUADERNO-DUE' THEN ?::bigint ELSE ?::bigint END FROM catalog_products`, belowHidden, foreign, child); err != nil {
		t.Fatal(err)
	}
	first := catalogID(t, shop, "catalog_products", "slug", "campione-tassonomia-1")
	if err := db.Table("catalog_product_categories").Insert(ctx, db.Values{"product_id": first, "category_id": extra}); err != nil {
		t.Fatal(err)
	}

	const categoryPath = "/catalog/abbigliamento"
	const brandPath = "/brands/marca-uno"
	const robots, noIndex, index = "X-Robots-Tag", "noindex, nofollow", "index, follow"
	shop.Get(categoryPath).AssertProp("selectedCategory.name", "Abbigliamento").
		AssertProp("selectedCategory.description", "Catalogo tessile.").AssertProp("products.total", 24).
		AssertProp("brands.0.slug", "marca-uno").AssertPropMissing("brands.1").AssertHeader(robots, noIndex)
	shop.Get(categoryPath+"?page=2").AssertProp("products.data.0.slug", "campione-tassonomia-22").
		AssertProp("products.data.2.slug", "gilet-marca-uno").AssertPropMissing("products.data.3")
	shop.Get("/catalog/nascosto").AssertNotFound()
	shop.Get("/catalog/gilet").AssertProp("products.total", 1)
	shop.Get("/catalog/inesistente").AssertNotFound()
	shop.Get("/brands/marchio-inattivo").AssertNotFound()
	shop.Get("/brands/marchio-vuoto").AssertProp("products.total", 0).AssertProp("selectedBrand.slug", "marchio-vuoto")
	shop.Get("/products?brand=marca-uno").AssertProp("products.total", 24).AssertProp("selectedBrand.name", "Marca uno")
	shop.WithoutRedirects().Get("/en/catalog?q=campione").AssertStatus(301).AssertRedirect("/en/products?q=campione")

	result := shop.Get("/en"+categoryPath+"?q=campione&brand=marca-uno&category=ufficio&available=true").
		AssertInertia("Shop/Products/Index").AssertHeader("Content-Language", "en").
		AssertProp("basePath", categoryPath).AssertProp("selectedCategory.name", "Clothing").
		AssertProp("selectedCategory.description", "Textile catalogue.").AssertProp("products.total", 23)
	next, err := url.Parse(result.Prop[string]("products.next_page_url"))
	if err != nil || next.Path != "/en"+categoryPath || next.Query().Has("category") || next.Query().Get("brand") != "marca-uno" ||
		next.Query().Get("q") != "campione" || next.Query().Get("available") != "true" || next.Query().Get("per_page") != "21" {
		t.Fatalf("il collegamento alla seconda pagina ha perso il contesto: %v, %v", next, err)
	}
	shop.Get(next.RequestURI()).AssertProp("products.current_page", 2).AssertProp("products.to", 23)
	shop.Get("/en"+brandPath+"?brand=marca-due").AssertProp("selectedBrand.name", "Brand one").
		AssertProp("selectedBrand.description", "A brand description.").AssertProp("products.total", 24).
		AssertProp("categories.0.slug", "accessori").AssertProp("categories.1.name", "Clothing").
		AssertProp("categories.2.parent_slug", "abbigliamento").AssertProp("categories.3.slug", "gilet").
		AssertPropMissing("categories.4").AssertProp("brands", []any{})
	shop.Get(brandPath+"?category=accessori").AssertProp("products.total", 1)
	shop.Get(brandPath+"?category=ufficio").AssertProp("products.total", 0)
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(ctx, db.Values{"indexing_enabled": true}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/en"+brandPath).AssertHeader(robots, index)
	shop.Get("/en"+brandPath+"?available=true").AssertHeader(robots, noIndex)
	shop.Get(categoryPath).AssertHeader(robots, index)
	for path, title := range map[string]string{"/products": "Prodotti", categoryPath: "Abbigliamento", brandPath: "Marca uno"} {
		next, err := url.Parse(shop.Get(path).Prop[string]("products.next_page_url"))
		if err != nil || next.RequestURI() != path+"?page=2" {
			t.Fatalf("pagina successiva %s: %v, %v", path, next, err)
		}
		shop.Get(next.RequestURI()).AssertHeader(robots, index).AssertTitle(title + " · Pagina 2").AssertSeeHTML(`rel="canonical" href="http://localhost:8000` + path + `?page=2"`)
	}
	shop.NewBrowser().WithCookie("retepromo_catalog_page_size", "42").Get("/products?page=2").AssertHeader(robots, noIndex)
	shop.Get(categoryPath+"?page=2").AssertHeader(robots, index).AssertTitle("Abbigliamento · Pagina 2").AssertSee(categoryPath + "?page=2")
	shop.Get(categoryPath+"?page=999").AssertHeader(robots, noIndex)
	shop.Get(categoryPath+"?page=2&available=true").AssertHeader(robots, noIndex)
	shop.Get("/catalog/nascosto").AssertHeader(robots, noIndex)
}

func TestStorefrontBrandDirectoryPaginatesActiveBrandsIncludingEmptyOnes(t *testing.T) {
	shop := tests.New(t)
	if _, err := db.Exec(shop.Context(), `
		INSERT INTO catalog_brands (name, slug, active)
		SELECT 'Marchio '||lpad(n::text,3,'0'), 'marchio-'||n, n <> 102 FROM generate_series(1,102) n`); err != nil {
		t.Fatal(err)
	}
	first := shop.Get("/en/brands").AssertInertia("Shop/Brands/Index").AssertHeader("Content-Language", "en").
		AssertProp("brands.total", 101).AssertProp("brands.to", 100).
		AssertProp("brands.data.0.slug", "marchio-1").AssertProp("brands.data.99.slug", "marchio-100")
	next, err := url.Parse(first.Prop[string]("brands.next_page_url"))
	if err != nil || next.Path != "/en/brands" || next.Query().Get("page") != "2" {
		t.Fatalf("il collegamento alla seconda pagina ha perso la lingua: %v, %v", next, err)
	}
	shop.Get(next.RequestURI()).AssertProp("brands.current_page", 2).AssertProp("brands.data.0.slug", "marchio-101")
	shop.Get("/en/brands?page=999").AssertProp("brands.current_page", 2).AssertPropMissing("brands.data.1")
	shop.Get("/en/brands/marchio-101").AssertProp("products.total", 0)
	shop.Get("/en/brands/marchio-102").AssertNotFound()
}
