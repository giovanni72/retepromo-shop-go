package feature_test

import (
	"context"
	"fmt"
	"net/url"
	"testing"

	"app/internal/shops"
	"app/support/media"
	"app/tests"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestShopProductVisibilityAndVariantMedia(t *testing.T) {
	shop := tests.New(t, laraveltest.FakeDisk(media.Disk))
	ctx := shop.Context()
	insert := func(table string, data db.Values) int64 {
		t.Helper()
		id, err := db.Table(table).InsertGetID(ctx, data)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	now := date.Now(ctx)
	file := insert("media_files", db.Values{"folder_id": 1, "name": "variante.png", "storage_key": "demo", "content_type": "image/png", "width": 1, "height": 1, "byte_size": 1, "created_at": now})
	for _, path := range []string{"demo/original", "demo/thumbnail.png"} {
		if err := shop.Disk(media.Disk).Put(ctx, path, []byte("image")); err != nil {
			t.Fatal(err)
		}
	}
	id := insert("catalog_products", db.Values{"name": "Polo", "model": "TEST", "slug": "polo", "minimum_quantity": 5, "packs": 3, "stock": 5, "tax_class_id": catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT"), "created_at": now, "updated_at": now})
	axis := insert("catalog_options", db.Values{"name": "Colore"})
	val := insert("catalog_option_values", db.Values{"name": "Nero", "option_id": axis})
	if err := db.Table("catalog_product_options").Insert(ctx, db.Values{"option_id": axis, "product_id": id, "position": 1}); err != nil {
		t.Fatal(err)
	}
	v := insert("catalog_variants", db.Values{"product_id": id, "sku": "NER", "price_cents": 1200, "stock": 6, "media_id": file, "value_ids": db.NewJSON([]int64{val}), "created_at": now, "updated_at": now})
	inactiveValue := insert("catalog_option_values", db.Values{"name": "Bianco", "option_id": axis})
	insert("catalog_variants", db.Values{"product_id": id, "sku": "NASCOSTO-129", "active": false, "price_cents": 1500,
		"value_ids": db.NewJSON([]int64{inactiveValue}), "created_at": now, "updated_at": now})
	original := fmt.Sprintf("/catalog-media/%d/original", file)
	thumb := fmt.Sprintf("/catalog-media/%d/thumbnail", file)
	shop.Get("/products/polo").AssertNotFound()
	shop.Get("/products").AssertProp("products.total", 0).AssertPropMissing("catalogOperator")
	operator := shop.NewBrowser().WithContext(func(ctx context.Context) context.Context {
		return shops.WithCatalogOperator(ctx, shops.CatalogOperator{Name: "Operatore", Panel: "https://admin.retepromo.com/admin", CanEdit: true})
	})
	operator.Get("/products?q=polo").AssertProp("catalogOperator.canEdit", true).AssertProp("products.total", 0)
	operator.Get("/products/polo").AssertNotFound()
	operator.Get(original).AssertNotFound()
	shop.Get(original).AssertNotFound()
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"status": "published"}); err != nil {
		t.Fatal(err)
	}
	operator.Get("/products/polo").AssertProp("catalogOperator.panel", "https://admin.retepromo.com/admin").AssertProp("product.id", id)
	shop.Get("/products").AssertProp("products.total", 1)
	shop.Get("/products/polo").AssertInertia("Shop/Products/Show").AssertProp("axes.0.values.0.name", "Nero").AssertProp("variants.0.value_ids.0", val).AssertProp("variants.0.image", original).AssertProp("product.available", true).AssertProp("variants.0.available", true).AssertProp("variants.0.totals.gross", 1200).AssertProp("variants.0.totals.net", 984).AssertProp("variants.0.totals.tax", 216)
	shop.Get(fmt.Sprintf("/products/polo?value_1=%d&quantity=12", val)).
		AssertProp("quantityLimits", map[string]int{fmt.Sprint(v): 6}).AssertProp("selection.quantity", 6)
	shop.Get("/products/polo?quantity=1").AssertProp("minimumQuantity", 5).AssertProp("firstQuantity", 6).AssertProp("selection.quantity", 1)
	shop.Get("/products/polo?quantity=7").AssertProp("selection.quantity", 7)
	if _, err := db.Table("catalog_variants").WhereEq("id", v).Update(ctx, db.Values{"stock": 4}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/polo").AssertProp("product.available", false).AssertProp("variants.0.available", false).AssertProp("quantityLimits", map[string]int{fmt.Sprint(v): 0})
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"manage_stock": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/polo").AssertProp("product.available", true).AssertProp("variants.0.available", true).AssertProp("quantityLimits", map[string]int{})
	shop.Get(original).AssertOK().AssertHeader("Content-Type", "image/png")
	shop.Get(thumb).AssertOK()
	parent := insert("catalog_categories", db.Values{"name": "Abbigliamento", "slug": "abbigliamento"})
	child := insert("catalog_categories", db.Values{"name": "Polo e maglie", "slug": "maglie", "parent_id": parent})
	brand := insert("catalog_brands", db.Values{"name": "Marca demo", "slug": "marca-demo"})
	insert("catalog_brands", db.Values{"name": "Marchio estraneo", "slug": "marchio-estraneo"})
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"brand_id": brand}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("catalog_product_categories").Insert(ctx, db.Values{"product_id": id, "category_id": child}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products?q=polo&category=abbigliamento&brand=marca-demo&available=true").
		AssertProp("products.data.0.price_cents", 1200).AssertProp("categories.1.depth", 1)
	bridge := insert("catalog_categories", db.Values{"name": "Intermedia nascosta", "slug": "intermedia", "parent_id": parent, "active": false})
	if _, err := db.Table("catalog_categories").WhereEq("id", child).Update(ctx, db.Values{"parent_id": bridge}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products?q=nEr&category=abbigliamento&available=true").
		AssertProp("products.total", 1).AssertProp("products.data.0.slug", "polo").
		AssertProp("brands.0.slug", "marca-demo").AssertPropMissing("brands.1").AssertPropMissing("categories.1")
	shop.Get("/products?category=maglie").AssertProp("products.total", 1).AssertProp("categories.1.name", "Polo e maglie")
	shop.Get("/products?category=intermedia").AssertProp("products.total", 0)
	shop.Get("/products?q=%25").AssertProp("products.total", 0)
	shop.Get("/products?q=NASCOSTO-129").AssertProp("products.total", 0)
	shop.Get("/products?brand=assente").AssertProp("products.total", 0)
	if _, err := db.Table("catalog_brands").WhereEq("id", brand).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products").AssertProp("products.total", 0)
	shop.Get("/products/polo").AssertNotFound()
	shop.Get(original).AssertNotFound()
	if _, err := db.Table("catalog_brands").WhereEq("id", brand).Update(ctx, db.Values{"active": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_variants").WhereEq("id", v).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/polo").AssertNotFound()
	shop.Get("/products?q=nEr").AssertProp("products.total", 0)
	shop.Get(original).AssertNotFound()
	shop.Get(thumb).AssertNotFound()
}

func TestShopCatalogPageSizeAndFilteredPageLinks(t *testing.T) {
	shop := tests.New(t)
	taxClass := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(shop.Context(), `
		INSERT INTO catalog_products (name, model, slug, tax_class_id, price_cents, stock, status, created_at, updated_at)
		SELECT 'Campione ' || lpad(n::text,2,'0'), 'PAGE-' || n, 'campione-' || n, ?, 1000, 5, 'published', now(), now()
		FROM generate_series(1,47) n`, taxClass); err != nil {
		t.Fatal(err)
	}
	const listing = "/products?q=campione&available=true"
	const preference = "retepromo_catalog_page_size"
	shop.Get(listing).AssertProp("products.per_page", 21).AssertProp("products.to", 21)
	page := shop.Get(listing+"&per_page=42").AssertCookie(preference, "42").
		AssertProp("products.total", 47).AssertProp("products.per_page", 42).AssertProp("products.to", 42)
	next, err := url.Parse(page.Prop[string]("products.next_page_url"))
	if err != nil {
		t.Fatal(err)
	}
	params := next.Query()
	if next.Path != "/products" || params.Get("per_page") != "42" || params.Get("page") != "2" ||
		params.Get("q") != "campione" || params.Get("available") != "true" {
		t.Fatalf("link di pagina privo dei filtri: %s", next)
	}
	shop.Get(next.RequestURI()).AssertProp("products.from", 43).AssertProp("products.to", 47).
		AssertProp("products.data.0.slug", "campione-43")
	shop.Get(listing+"&page=999").AssertProp("products.current_page", 2).AssertProp("products.from", 43).
		AssertProp("products.per_page", 42).AssertCookieMissing(preference)
	shop.Get("/products?q=assente&page=999").AssertProp("products.current_page", 1).
		AssertProp("products.total", 0).AssertProp("products.data", []any{})
	shop.Get(listing+"&per_page=96").AssertProp("products.per_page", 96).AssertProp("pageSizes.4", 96)
	shop.Get(listing + "&per_page=97").AssertStatus(400)
	shop.Get(listing + "&per_page=43").AssertStatus(400)
	shop.Get(listing + "&per_page=abc").AssertStatus(400)
	shop.NewBrowser().WithCookie(preference, "500").Get(listing).AssertProp("products.per_page", 21)
}

func TestShopCatalogFirstPageKeepsOrderAndVisibleTotal(t *testing.T) {
	shop := tests.New(t)
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	_, err := db.Exec(shop.Context(), `INSERT INTO catalog_products (name,model,slug,sort_order,tax_class_id,price_cents,stock,status,created_at,updated_at)
 SELECT CASE WHEN n=23 THEN 'Zeta' ELSE 'Alpha' END, 'SORT-'||n,'sort-'||n,
 CASE WHEN n>=23 THEN 0 ELSE 1 END,?,1000,5,
 CASE WHEN n=24 THEN 'draft' ELSE 'published' END,now(),now() FROM generate_series(1,24)n ORDER BY n`, tax)
	if err != nil {
		t.Fatal(err)
	}
	shop.Get("/products").AssertProp("products.total", 23).AssertProp("products.data.0.slug", "sort-23").AssertProp("products.data.20.slug", "sort-20")
	shop.Get("/products?page=999").AssertProp("products.current_page", 2).AssertProp("products.data.0.slug", "sort-21").AssertProp("products.data.1.slug", "sort-22")
}
