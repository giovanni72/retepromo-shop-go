package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAdminManagesGeneralAndBrandColors(t *testing.T) {
	client := tests.NewAdmin(t)
	ctx := client.Context()
	admin := client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	const options, colors = "/admin/catalog/options", "/admin/catalog/colors"
	admin.PostJSON(options, map[string]any{"name": "Colore", "sort_order": 1, "values": []string{"Navy", "Lime"}}).AssertRedirect(options)
	admin.PostJSON(options, map[string]any{"name": "Taglia", "sort_order": 2, "values": []string{"L"}}).AssertRedirect(options)
	color := catalogID(t, client, "catalog_options", "name", "Colore")
	size := catalogID(t, client, "catalog_options", "name", "Taglia")
	client.AssertDatabaseHas("catalog_options", db.Values{"id": color, "kind": "color"}).
		AssertDatabaseHas("catalog_options", db.Values{"id": size, "kind": "list"})
	navy := catalogID(t, client, "catalog_option_values", "name", "Navy")
	large := catalogID(t, client, "catalog_option_values", "name", "L")
	brand, err := db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": "Gildan", "slug": "gildan"})
	if err != nil {
		t.Fatal(err)
	}
	now := date.Now(ctx)
	product, err := db.Table("catalog_products").InsertGetID(ctx, db.Values{"name": "T-shirt", "model": "TS", "slug": "t-shirt", "brand_id": brand,
		"tax_class_id": catalogID(t, client, "catalog_tax_classes", "name", "IVA 22% · IT"), "created_at": now, "updated_at": now})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("catalog_product_options").Insert(ctx, db.Values{"product_id": product, "option_id": color, "position": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": "Generico", "slug": "generico"}); err != nil {
		t.Fatal(err)
	}
	variant, err := db.Table("catalog_variants").InsertGetID(ctx, db.Values{"product_id": product, "sku": "TS-NAVY", "price_cents": 500,
		"value_ids": db.NewJSON([]int64{navy}), "created_at": now, "updated_at": now})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("catalog_variant_values").Insert(ctx, db.Values{"variant_id": variant, "value_id": navy}); err != nil {
		t.Fatal(err)
	}

	admin.Get(colors).AssertInertia("Admin/Catalog/Colors").AssertProp("values.total", 2).
		AssertProp("values.data.0.name", "Navy").AssertProp("values.data.0.in_use", true).AssertProp("values.data.1.in_use", false).
		AssertProp("brands.0.name", "Gildan").AssertPropMissing("brands.1")
	navyURL := fmt.Sprintf("%s/%d", colors, navy)
	admin.PutJSON(navyURL, map[string]any{"hex_codes": []string{" #1F2A44 "}, "code": "32", "active": true}).AssertRedirect(colors)
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": navy, "brand_id": nil, "code": "32"})
	brandQuery := fmt.Sprintf("?brand=%d", brand)
	admin.PutJSON(navyURL+brandQuery+"&q=nav", map[string]any{"hex_codes": []string{"#000080", "#ffffff"}, "active": true}).
		AssertRedirect(colors + brandQuery + "&q=nav")
	admin.Get(colors+brandQuery).AssertProp("values.total", 1).AssertProp("values.data.0.color.hex_codes.1", "#ffffff").
		AssertProp("values.data.0.general.hex_codes.0", "#1f2a44")
	admin.Get(colors+"?missing=1").AssertProp("values.total", 0)

	admin.DeleteJSON(navyURL, nil).AssertRedirect(colors)
	admin.DeleteJSON(navyURL, nil).AssertNotFound()
	admin.Get(colors+"?missing=1").AssertProp("values.total", 1).AssertProp("values.data.0.id", navy)
	admin.Get(colors+brandQuery+"&missing=1").AssertProp("values.total", 0)
	admin.Get(fmt.Sprintf("%s/%d?missing=1", colors, navy)).AssertStatus(405)

	if err := db.Table("catalog_brand_colors").Insert(ctx, db.Values{"value_id": navy, "code": "K1", "hex_codes": db.NewJSON([]string{"#000080"}),
		"imported": true, "created_at": now, "updated_at": now}); err != nil {
		t.Fatal(err)
	}
	admin.DeleteJSON(navyURL, nil).AssertRedirect(colors)
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": navy, "brand_id": nil, "active": false, "imported": true})
	admin.Get(colors).AssertProp("values.data.0.color.edited", true).AssertProp("values.data.0.color.active", false)
	admin.DeleteJSON(navyURL, nil).AssertNotFound()
	if _, err := db.Table("catalog_brand_colors").WhereEq("value_id", navy).Delete(ctx); err != nil {
		t.Fatal(err)
	}

	for _, invalid := range []map[string]any{
		{"hex_codes": []string{"#abc"}, "active": true},
		{"hex_codes": []string{}, "active": true},
		{"hex_codes": []string{"#000000", "#111111", "#222222", "#333333"}, "active": true},
	} {
		admin.PutJSON(navyURL, invalid).AssertUnprocessable().AssertInvalid("hex_codes")
	}
	admin.PutJSON(navyURL, map[string]any{"image": "https://cdn.example.test/camo.png", "active": true}).AssertUnprocessable().AssertInvalid("image")
	admin.PutJSON(navyURL, map[string]any{"image": "media:999999", "active": true}).AssertUnprocessable().AssertInvalid("image")
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil, webtest.FakeImage("image", "camo.png", 40, 40)).AssertStatus(201)
	camo := catalogID(t, admin, "media_files", "name", "camo.png")
	admin.PutJSON(navyURL, map[string]any{"image": fmt.Sprintf("media:%d", camo), "hex_codes": []string{}, "active": true}).AssertRedirect(colors)
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": navy, "brand_id": nil, "media_id": camo, "hex_codes": db.NewJSON([]string{})})
	admin.Get(colors).AssertProp("values.data.0.color.media", fmt.Sprintf("media:%d", camo)).
		AssertProp("values.data.0.color.image", fmt.Sprintf("/catalog-media/%d/thumbnail", camo))
	admin.PutJSON(fmt.Sprintf("%s/%d", colors, large), map[string]any{"hex_codes": []string{"#000000"}}).AssertNotFound()
	admin.PutJSON(navyURL+"?brand=999999", map[string]any{"hex_codes": []string{"#000000"}}).AssertNotFound()

	admin.PutJSON(fmt.Sprintf("%s/%d", options, size), map[string]any{"name": "Taglia", "kind": "color", "sort_order": 2}).AssertRedirect(fmt.Sprintf("%s/%d", options, size))
	client.AssertDatabaseHas("catalog_options", db.Values{"id": size, "kind": "color"})
	admin.PutJSON(fmt.Sprintf("%s/%d", options, size), map[string]any{"name": "Taglia", "kind": "tinta", "sort_order": 2}).AssertUnprocessable().AssertInvalid("kind")
	client.AssertDatabaseHas("operation_events", db.Values{"resource": "catalog_brand_colors", "action": "DELETE"})

	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore colori", "permissions": []string{"products.read"}}).AssertRedirect(roles)
	role := catalogID(t, client, "admin_roles", "name", "Lettore colori")
	reader := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	readOnly := client.NewBrowser().ActingAs(&reader)
	readOnly.Get(colors).AssertOK()
	readOnly.PutJSON(navyURL, map[string]any{"hex_codes": []string{"#000000"}}).AssertForbidden()
	readOnly.DeleteJSON(navyURL, nil).AssertForbidden()
}
