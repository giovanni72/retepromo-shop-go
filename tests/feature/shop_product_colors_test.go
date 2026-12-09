package feature_test

import (
	"fmt"
	"testing"

	"app/support/catalog"
	"app/tests"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

func TestShopProductColorsPreferBrandOverGeneral(t *testing.T) {
	shop := tests.New(t)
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
	brand := insert("catalog_brands", db.Values{"name": "Fruit", "slug": "fruit"})
	other := insert("catalog_brands", db.Values{"name": "Altro", "slug": "altro"})
	product := insert("catalog_products", db.Values{"name": "T-shirt", "model": "TS", "slug": "t-shirt", "status": "published", "brand_id": brand,
		"tax_class_id": catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT"), "created_at": now, "updated_at": now})
	color := insert("catalog_options", db.Values{"name": "Colore", "kind": "color"})
	size := insert("catalog_options", db.Values{"name": "Taglia", "sort_order": 1})
	navy := insert("catalog_option_values", db.Values{"option_id": color, "name": "Navy", "sort_order": 1})
	white := insert("catalog_option_values", db.Values{"option_id": color, "name": "Bianco", "sort_order": 2})
	lime := insert("catalog_option_values", db.Values{"option_id": color, "name": "Lime", "sort_order": 3})
	large := insert("catalog_option_values", db.Values{"option_id": size, "name": "L"})
	for position, option := range []int64{color, size} {
		if err := db.Table("catalog_product_options").Insert(ctx, db.Values{"product_id": product, "option_id": option, "position": position + 1}); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []int64{navy, white, lime} {
		insert("catalog_variants", db.Values{"product_id": product, "sku": fmt.Sprintf("TS-%d", value), "price_cents": 500, "stock": 10,
			"value_ids": db.NewJSON([]int64{value, large}), "created_at": now, "updated_at": now})
	}
	look := func(value int64, brand any, hex ...string) int64 {
		return insert("catalog_brand_colors", db.Values{"value_id": value, "brand_id": brand, "code": "", "hex_codes": db.NewJSON(hex), "created_at": now, "updated_at": now})
	}
	look(navy, nil, "#000080")
	brandNavy := insert("catalog_brand_colors", db.Values{"value_id": navy, "brand_id": brand, "code": "32", "hex_codes": db.NewJSON([]string{"#1f2a44", "#c0c0c0"}), "created_at": now, "updated_at": now})
	look(white, nil, "#ffffff")
	look(white, other, "#fafafa")
	look(large, nil, "#123456")

	shop.Get("/products/t-shirt").AssertInertia("Shop/Products/Show").
		AssertProp("axes.0.kind", "color").AssertProp("axes.1.kind", "list").
		AssertProp("axes.0.values.0.swatch.code", "32").
		AssertProp("axes.0.values.0.swatch.hex_codes.1", "#c0c0c0").
		AssertProp("axes.0.values.1.swatch.hex_codes.0", "#ffffff").
		AssertPropMissing("axes.0.values.2.swatch").
		AssertPropMissing("axes.1.values.0.swatch")

	if _, err := db.Table("catalog_brand_colors").WhereEq("id", brandNavy).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/t-shirt").AssertProp("axes.0.values.0.swatch.hex_codes.0", "#000080")

	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(ctx, db.Values{"brand_id": nil}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/t-shirt").AssertProp("axes.0.values.1.swatch.hex_codes.0", "#ffffff")

	for _, invalid := range []db.Values{
		{"value_id": lime, "hex_codes": db.NewJSON([]string{"#ABC"})},
		{"value_id": lime, "hex_codes": db.NewJSON([]string{})},
		{"value_id": navy, "hex_codes": db.NewJSON([]string{"#000000"})},
	} {
		if _, err := db.Table("catalog_brand_colors").InsertGetID(ctx, invalid); err == nil {
			t.Fatalf("colore non valido accettato: %v", invalid)
		}
	}
}

func TestBrandColorsUpsertOnColourValues(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	brand, err := db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": "Gildan", "slug": "gildan"})
	if err != nil {
		t.Fatal(err)
	}
	colors := []catalog.BrandColor{
		{Name: "Navy", Code: "32", HexCodes: []string{"#1f2a44"}},
		{Name: "NAVY", Code: "99", HexCodes: []string{"#000000"}},
		{Name: "Heather", HexCodes: []string{"#b4b4b4", "#d6d6d6"}},
	}
	save := func(owner *int64, colors []catalog.BrandColor, want int64) {
		t.Helper()
		changed, err := catalog.SaveBrandColors(ctx, owner, colors)
		if err != nil || changed != want {
			t.Fatalf("SaveBrandColors = %d, %v; want %d", changed, err, want)
		}
	}
	save(&brand, colors, 2)
	save(&brand, colors, 0)
	save(nil, []catalog.BrandColor{{Name: "navy", HexCodes: []string{"#000080"}}}, 1)
	colors[0].HexCodes = []string{"#1f2a45"}
	save(&brand, colors, 1)

	option := catalogID(t, shop, "catalog_options", "name", "Colore")
	shop.AssertDatabaseHas("catalog_options", db.Values{"id": option, "kind": "color"}).
		AssertDatabaseCount("catalog_option_values", 2).AssertDatabaseCount("catalog_brand_colors", 3)
	navy := catalogID(t, shop, "catalog_option_values", "name", "Navy")
	shop.AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": navy, "brand_id": brand, "code": "32"}).
		AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": navy, "brand_id": nil})
	swatches, err := catalog.Swatches(ctx, &brand, []int64{navy})
	if err != nil || swatches[navy] == nil || swatches[navy].HexCodes[0] != "#1f2a45" {
		t.Fatalf("unexpected brand swatch: %+v %v", swatches[navy], err)
	}
}
