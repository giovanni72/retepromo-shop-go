package feature_test

import (
	"fmt"
	"testing"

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
	id := insert("catalog_products", db.Values{"name": "Polo", "model": "TEST", "slug": "polo", "minimum_quantity": 5, "packs": 3, "stock": 5, "tax_class_id": catalogID(t, shop, "catalog_tax_classes", "basis_points", 2200), "created_at": now, "updated_at": now})
	axis := insert("catalog_options", db.Values{"name": "Colore"})
	val := insert("catalog_option_values", db.Values{"name": "Nero", "option_id": axis})
	if err := db.Table("catalog_product_options").Insert(ctx, db.Values{"option_id": axis, "product_id": id, "position": 1}); err != nil {
		t.Fatal(err)
	}
	v := insert("catalog_variants", db.Values{"product_id": id, "sku": "NER", "price_cents": 1200, "stock": 6, "media_id": file, "value_ids": db.NewJSON([]int64{val}), "created_at": now, "updated_at": now})
	original := fmt.Sprintf("/catalog-media/%d/original", file)
	thumb := fmt.Sprintf("/catalog-media/%d/thumbnail", file)
	shop.Get("/products/polo").AssertNotFound()
	shop.Get("/products").AssertProp("products.total", 0)
	shop.Get(original).AssertNotFound()
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"status": "published"}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products").AssertProp("products.total", 1)
	shop.Get("/products/polo").AssertInertia("Shop/Products/Show").AssertProp("axes.0.values.0.name", "Nero").AssertProp("variants.0.value_ids.0", val).AssertProp("variants.0.image", original).AssertProp("product.available", false).AssertProp("variants.0.available", true)
	if _, err := db.Table("catalog_variants").WhereEq("id", v).Update(ctx, db.Values{"stock": 4}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/polo").AssertProp("variants.0.available", false)
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"manage_stock": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/polo").AssertProp("product.available", true).AssertProp("variants.0.available", true)
	shop.Get(original).AssertOK().AssertHeader("Content-Type", "image/png")
	shop.Get(thumb).AssertOK()
	if _, err := db.Table("catalog_variants").WhereEq("id", v).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/polo").AssertProp("variants", []any{})
	shop.Get(original).AssertNotFound()
	shop.Get(thumb).AssertNotFound()
}
