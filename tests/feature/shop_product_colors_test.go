package feature_test

import (
	"context"
	"fmt"
	"testing"

	"app/support/catalog"
	"app/tests"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

func TestShopColorFamiliesRestoreWithEmptySearchPath(t *testing.T) {
	shop := tests.New(t)
	err := db.Transaction(shop.Context(), func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "SET LOCAL search_path = ''"); err != nil {
			return err
		}
		valid, err := db.SelectOne[bool](ctx, `SELECT public.catalog_color_families(jsonb_build_array('#FF0000','#0000FF','#FF0000')) = ARRAY['blue','red','multi']
 AND EXISTS(SELECT 1 FROM pg_depend WHERE classid='pg_proc'::regclass AND refclassid='pg_proc'::regclass
 AND objid='public.catalog_color_families(jsonb)'::regprocedure AND refobjid='public.catalog_hex_family(text)'::regprocedure)`)
		if err != nil {
			return err
		}
		if !valid {
			return fmt.Errorf("classificazione o dipendenza della funzione colore non valida")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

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

	if _, err := db.Table("catalog_variants").WhereEq("sku", fmt.Sprintf("TS-%d", navy)).Update(ctx, db.Values{"image_key": "https://cdn.example.test/navy.jpg"}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products").AssertProp("products.data.0.color_count", 3).
		AssertProp("products.data.0.colors.0.name", "Navy").AssertProp("products.data.0.colors.0.position", 1).
		AssertProp("products.data.0.colors.0.image", "https://cdn.example.test/navy.jpg").
		AssertProp("products.data.0.colors.0.swatch.code", "32").
		AssertProp("products.data.0.colors.1.image", "").
		AssertProp("products.data.0.colors.2.swatch", nil)
	shop.Get(fmt.Sprintf("/products/t-shirt?value_1=%d", navy)).AssertOK().AssertProp("selection.values.0", navy)

	group := insert("customer_groups", db.Values{"name_it": "Ospiti", "name_en": "Guests", "quantity_discounts_enabled": true})
	for quantity, points := range map[int]int{10: 1000, 25: 1500, 50: 2000} {
		if err := db.Table("customer_group_quantity_tiers").Insert(ctx, db.Values{"group_id": group, "minimum_quantity": quantity, "basis_points": points}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Table("shop_checkout_settings").WhereEq("id", 1).Update(ctx, db.Values{"default_customer_group_id": group}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(ctx, db.Values{"description": "  Cotone\n\npettinato  "}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products").AssertProp("filters.view", "grid").AssertProp("products.data.0.model", "TS").
		AssertProp("products.data.0.summary", "Cotone pettinato").AssertProp("products.data.0.brand_name", "Fruit").
		AssertProp("products.data.0.sizes.name", "Taglia").AssertProp("products.data.0.sizes.values", []string{"L"}).
		AssertProp("products.data.0.price_cents", 500).
		AssertProp("products.data.0.tiers.0.quantity", 10).AssertProp("products.data.0.tiers.0.price_cents", 450).
		AssertProp("products.data.0.tiers.1.quantity", 25).AssertProp("products.data.0.tiers.1.price_cents", 425).
		AssertPropMissing("products.data.0.tiers.2")
	shop.Get("/products?view=list").AssertProp("filters.view", "list").AssertProp("products.first_page_url", "http://example.com/products?view=list&per_page=21&page=1")
	shop.Get("/products").AssertProp("filters.view", "list")
	shop.Get("/products?view=tabella").AssertStatus(400)
	shop.Get("/products").AssertProp("colors", []string{"white", "grey", "blue", "multi"})
	shop.Get("/products?color=white").AssertProp("products.total", 1).AssertProp("filters.color", "white").
		AssertProp("products.first_page_url", "http://example.com/products?color=white&per_page=21&view=list&page=1")
	shop.Get("/products?color=blue").AssertProp("products.total", 1)
	shop.Get("/products?color=red").AssertProp("products.total", 0).AssertProp("colors", []string{"white", "grey", "red", "blue", "multi"})
	shop.Get("/products?color=fucsia").AssertStatus(400)

	if _, err := db.Table("catalog_brand_colors").WhereEq("id", brandNavy).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/t-shirt").AssertProp("axes.0.values.0.swatch.hex_codes.0", "#000080")
	shop.Get("/products").AssertProp("products.data.0.colors.0.swatch.hex_codes.0", "#000080").AssertProp("colors", []string{"white", "blue"})
	if _, err := db.Table("catalog_variants").WhereEq("sku", fmt.Sprintf("TS-%d", lime)).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products").AssertProp("products.data.0.color_count", 2)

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

	small := insert("catalog_option_values", db.Values{"option_id": size, "name": "S"})
	insert("catalog_variants", db.Values{"product_id": product, "sku": "ZZ-NAVY-S", "price_cents": 500, "stock": 10,
		"value_ids": db.NewJSON([]int64{navy, small}), "image_key": "https://cdn.example.test/navy-s.jpg", "created_at": now, "updated_at": now})
	const photo = "https://cdn.example.test/navy.jpg"
	keys := shop.Get("/products/t-shirt").AssertProp("gallery", []string{photo}).
		AssertProp("axes.0.colorPhotos", map[string]string{fmt.Sprint(navy): photo}).
		AssertPropMissing("axes.1.colorPhotos").Prop[map[string]string]("photoKeys")
	shop.Get("/products/t-shirt?photo="+keys[photo]).AssertOK().AssertProp("selection.photo", keys[photo])
	shop.Get(fmt.Sprintf("/products/t-shirt?value_1=%d&photo=%s", white, keys[photo])).AssertProp("selection.values.0", white)
	shop.Get("/products/t-shirt?photo=" + keys["https://cdn.example.test/navy-s.jpg"]).AssertNotFound()
	shop.Get(fmt.Sprintf("/products/t-shirt?value_1=%d&value_2=%d&photo=%s", navy, small, keys["https://cdn.example.test/navy-s.jpg"])).
		AssertOK().AssertProp("selection.photo", keys["https://cdn.example.test/navy-s.jpg"])
}

func TestShopAvailableColorsRequireOneOrderableVariant(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	now := date.Now(ctx)
	insert := func(table string, data db.Values) int64 {
		t.Helper()
		id, err := db.Table(table).InsertGetID(ctx, data)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	product := insert("catalog_products", db.Values{"name": "T-shirt", "model": "TS", "slug": "t-shirt", "status": "published",
		"minimum_quantity": 5, "packs": 3, "tax_class_id": catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT"),
		"created_at": now, "updated_at": now})
	size := insert("catalog_options", db.Values{"name": "Taglia"})
	color := insert("catalog_options", db.Values{"name": "Colore", "kind": "color"})
	for i, option := range []int64{size, color} {
		if err := db.Table("catalog_product_options").Insert(ctx, db.Values{"product_id": product, "option_id": option, "position": i + 1}); err != nil {
			t.Fatal(err)
		}
	}
	navy := insert("catalog_option_values", db.Values{"option_id": color, "name": "Navy"})
	white := insert("catalog_option_values", db.Values{"option_id": color, "name": "Bianco"})
	for id, hex := range map[int64][]string{navy: {"#000080", "#ff0000"}, white: {"#ffffff"}} {
		insert("catalog_brand_colors", db.Values{"value_id": id, "code": "", "hex_codes": db.NewJSON(hex), "created_at": now, "updated_at": now})
	}
	small := insert("catalog_option_values", db.Values{"option_id": size, "name": "S"})
	large := insert("catalog_option_values", db.Values{"option_id": size, "name": "L"})
	xl := insert("catalog_option_values", db.Values{"option_id": size, "name": "XL"})
	variant := func(sku string, size, hue int64, stock int, active bool) {
		t.Helper()
		insert("catalog_variants", db.Values{"product_id": product, "sku": sku, "value_ids": db.NewJSON([]int64{size, hue}),
			"stock": stock, "active": active, "price_cents": 500, "created_at": now, "updated_at": now})
	}
	variant("WHITE-S", small, white, 6, true)
	variant("NAVY-S", small, navy, 1, true)
	variant("NAVY-L", large, navy, 5, true)
	variant("NAVY-XL", xl, navy, 60, false)

	// Six pieces must be orderable in one size, even if the other sizes add up to six.
	const header = "/search?header=true&q=magliette&color=blue&available=true"
	shop.Get("/products?color=blue").AssertProp("products.total", 1).AssertProp("products.data.0.color_count", 2)
	shop.Get("/products?color=blue&available=true").AssertProp("products.total", 0).AssertProp("colors", []string{"white", "blue"})
	shop.Get("/products?available=true").AssertProp("colors", []string{"white"}).
		AssertProp("products.data.0.color_count", 1).AssertProp("products.data.0.colors.0.name", "Bianco")
	shop.Get("/search/t-shirt?color=white&available=true").AssertProp("products.total", 1)
	shop.WithoutRedirects().Get(header).AssertRedirect("/search/magliette?available=true&color=blue")

	if _, err := db.Table("catalog_variants").WhereEq("sku", "NAVY-L").Update(ctx, db.Values{"stock": 6}); err != nil {
		t.Fatal(err)
	}
	shop.WithoutRedirects().Get(header).AssertRedirect("/search/t-shirt?available=true&color=blue")
	for _, family := range []string{"blue", "red", "multi"} {
		shop.Get("/products?color="+family+"&available=true").AssertProp("products.total", 1).
			AssertProp("colors", []string{"white", "red", "blue", "multi"})
	}
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(ctx, db.Values{"manage_stock": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_variants").WhereEq("product_id", product).Update(ctx, db.Values{"stock": 0}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products?color=blue&available=true").AssertProp("products.total", 1).AssertProp("products.data.0.color_count", 2)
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
	shop.AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": navy, "brand_id": brand, "hex_codes": db.NewJSON([]string{"#1f2a45"})})

	if _, err := db.Table("catalog_brand_colors").WhereEq("value_id", navy).WhereEq("brand_id", brand).
		Update(ctx, db.Values{"hex_codes": db.NewJSON([]string{"#123456"}), "edited_at": date.Now(ctx)}); err != nil {
		t.Fatal(err)
	}
	colors[0].HexCodes = []string{"#abcdef"}
	save(&brand, colors, 0)
	shop.AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": navy, "brand_id": brand, "hex_codes": db.NewJSON([]string{"#123456"})})
}
