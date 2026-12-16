package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/tests"
)

func TestProductPhotoLinksStayBoundToVisiblePhotosAndVariants(t *testing.T) {
	storage := laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": t.TempDir()})
	shop := tests.New(t, storage)
	admin := tests.AdminOnSharedDatabase(t, shop, storage)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	upload := func(name string) int64 {
		t.Helper()
		admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil, webtest.FakeImage("image", name, 80, 60)).AssertStatus(201)
		return catalogID(t, admin, "media_files", "name", name)
	}
	main, rear, variantImage, foreign := upload("main.png"), upload("rear.png"), upload("variant.png"), upload("foreign.png")
	const options = "/admin/catalog/options"
	admin.PostJSON(options, map[string]any{"name": "Colore", "values": []string{"Rosso", "Blu"}}).AssertRedirect(options)
	admin.PostJSON(options, map[string]any{"name": "Taglia", "values": []string{"Piccola", "Grande"}}).AssertRedirect(options)
	color := catalogID(t, admin, "catalog_options", "name", "Colore")
	size := catalogID(t, admin, "catalog_options", "name", "Taglia")
	red := catalogID(t, admin, "catalog_option_values", "name", "Rosso")
	blue := catalogID(t, admin, "catalog_option_values", "name", "Blu")
	small := catalogID(t, admin, "catalog_option_values", "name", "Piccola")
	large := catalogID(t, admin, "catalog_option_values", "name", "Grande")
	ref := func(id int64) string { return fmt.Sprintf("media:%d", id) }
	asset := func(id int64) string { return fmt.Sprintf("/catalog-media/%d/original", id) }
	item := catalogProductData("foto-catalogo", "FOTO-CATALOGO")
	item["option_ids"], item["image_key"], item["gallery"] = []int64{color, size}, ref(main), []string{ref(rear)}
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "foto-catalogo")
	edit := fmt.Sprintf("%s/%d", productsPath, product)
	variants := edit + "/variants"
	redVariant := map[string]any{"sku": "ROSSO-S", "price": "12,20", "stock": 8, "active": true, "value_ids": []int64{red, small}, "image_key": ref(variantImage)}
	admin.PostJSON(variants, redVariant).AssertRedirect(variants)
	admin.PostJSON(variants, map[string]any{"sku": "BLU-L", "price": "12,20", "stock": 8, "active": true, "value_ids": []int64{blue, large}}).AssertRedirect(variants)
	item["revision"], item["status"] = 2, "published"
	admin.PutJSON(edit, item).AssertRedirect(edit)
	other := catalogProductData("altra-foto-catalogo", "ALTRA-FOTO")
	other["image_key"], other["status"], other["tax_class_id"] = ref(foreign), "published", item["tax_class_id"]
	admin.WithoutRedirects().PostJSON(productsPath, other).AssertStatus(302)
	const public = "/products/foto-catalogo"
	keys := shop.Get(public).AssertProp("selection.quantity", 2).AssertProp("selection.values", []int64{}).Prop[map[string]string]("photoKeys")
	foreignKey := shop.Get("/products/altra-foto-catalogo").Prop[map[string]string]("photoKeys")[asset(foreign)]
	if keys[asset(rear)] == "" || keys[asset(variantImage)] == "" || foreignKey == "" {
		t.Fatal("mancano gli identificativi delle foto di prova")
	}
	chooseRed := fmt.Sprintf("value_1=%d&value_2=%d", red, small)
	chooseBlue := fmt.Sprintf("value_1=%d&value_2=%d", blue, large)
	variantURL := public + "?" + chooseRed + "&photo=" + keys[asset(variantImage)] + "&quantity=4&country=DE"
	shop.Get(variantURL).AssertOK().AssertHeader("X-Robots-Tag", "noindex, nofollow").AssertProp("selection.values", []int64{red, small}).
		AssertProp("selection.photo", keys[asset(variantImage)]).AssertProp("selection.quantity", 4).AssertProp("tariff.country", "DE")
	shop.Get("/en"+variantURL).AssertProp("selection.values", []int64{red, small}).AssertProp("selection.photo", keys[asset(variantImage)])
	shop.Get(public + "?photo=" + foreignKey).AssertNotFound()
	shop.Get(public+"?"+chooseBlue+"&photo="+keys[asset(variantImage)]).AssertOK().
		AssertProp("gallery", []string{asset(rear), asset(variantImage)}).
		AssertProp("selection.values", []int64{blue, large}).AssertProp("selection.photo", keys[asset(variantImage)])
	shop.Get(public+fmt.Sprintf("?value_1=%d&photo=%s", red, keys[asset(variantImage)])).AssertProp("selection.values", []int64{red})
	shop.Get(public+fmt.Sprintf("?value_1=%d&photo=%s", blue, keys[asset(variantImage)])).AssertProp("selection.values", []int64{blue})
	shop.Get(public+"?"+chooseBlue+"&photo="+keys[asset(main)]).AssertProp("selection.values", []int64{blue, large})
	shop.Get(public+fmt.Sprintf("?value_1=%d&value_2=%d", red, large)).AssertProp("selection.values", []int64{red})
	shop.Get(public + "?quantity=1000000").AssertStatus(400)
	shop.Get(public + "?photo=https://example.test/other.png").AssertNotFound()
	variantID := catalogID(t, admin, "catalog_variants", "sku", "ROSSO-S")
	if _, err := db.Table("catalog_variants").WhereEq("id", variantID).Update(shop.Context(), db.Values{"created_at": nil, "updated_at": nil}); err != nil {
		t.Fatal(err)
	}
	shop.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": variantID, "quantity": 4}).AssertRedirect("/cart?country=IT")
	shop.Get("/cart").AssertProp("quote.lines.0.variant_id", variantID).AssertProp("quote.lines.0.quantity", 4)
	const miniCart = "/en/cart?view=minicart&country=IT"
	shop.Get("/products").AssertHeader("Cache-Control", "private, no-store").AssertProp("cartQuantity", 4).AssertProp("cartLineCount", 1)
	line := catalogID(t, shop, "shop_cart_items", "product_id", product)
	shop.Get(miniCart).AssertOK().AssertHeader("Cache-Control", "private, no-store").
		AssertHeader("X-Robots-Tag", "noindex, nofollow").AssertJSONPath("quantity", 4).AssertJSONPath("revision", 1).
		AssertJSONPath("canCheckout", true).AssertJSONPath("quote.country", "IT").AssertJSONPath("quote.lines.0.id", line).
		AssertJSONPath("quote.lines.0.image", asset(variantImage)).AssertJSONPath("quote.lines.0.value_ids", []int64{red, small})
	remove := fmt.Sprintf("/en/cart/items/%d?view=minicart", line)
	stranger := shop.NewBrowser()
	stranger.Get(miniCart).AssertJSONPath("quote.lines", []any{}).AssertJSONPath("quantity", 0)
	stranger.DeleteJSON(remove, map[string]any{"revision": 1, "country": "IT"}).AssertNotFound()
	shop.DeleteJSON(remove, map[string]any{"revision": 0, "country": "IT"}).AssertUnprocessable()
	shop.Get(miniCart).AssertJSONPath("quantity", 4)
	shop.DeleteJSON(remove, map[string]any{"revision": 1, "country": "IT"}).AssertOK().AssertJSONPath("revision", 2).
		AssertJSONPath("canCheckout", false).AssertJSONPath("quantity", 0)
	shop.Get("/products").AssertProp("cartQuantity", 0).AssertProp("cartLineCount", 0)

	item["revision"], item["image_key"], item["gallery"] = 3, ref(rear), []string{ref(main)}
	admin.PutJSON(edit, item).AssertRedirect(edit)
	shop.Get(public+"?photo="+keys[asset(rear)]).AssertOK().AssertProp("product.image", asset(rear))
	shop.Get(public+"?photo="+keys[asset(main)]).AssertOK().AssertProp("gallery.0", asset(main))
	admin.AssertDatabaseHas("catalog_product_images", db.Values{"product_id": product, "position": 1, "media_id": main})
	admin.Get(fmt.Sprintf("%s/%d", mediaFilesPath, main)).AssertJSONPath("uses.0.role", "Galleria")
	admin.DeleteJSON(fmt.Sprintf("%s/%d", mediaFilesPath, main), nil).AssertUnprocessable()

	sizeOption := fmt.Sprintf("%s/%d", options, size)
	colorOption := fmt.Sprintf("%s/%d", options, color)
	admin.PutJSON(colorOption, map[string]any{"name": "Colore", "name_en": "Colour", "sort_order": 20}).AssertRedirect(colorOption)
	admin.PutJSON(sizeOption, map[string]any{"name": "Taglia", "name_en": "Size", "sort_order": 1}).AssertRedirect(sizeOption)
	redValue := fmt.Sprintf("%s/values/%d", colorOption, red)
	admin.PutJSON(redValue, map[string]any{"value_name": "Rosso", "value_name_en": "Red", "value_sort_order": 8}).AssertRedirect(colorOption)
	admin.Get(colorOption).AssertProp("inUse", true).AssertProp("values.data.1.in_use", true)
	admin.DeleteJSON(colorOption, map[string]any{"confirm": true}).AssertUnprocessable()
	admin.DeleteJSON(redValue, map[string]any{"confirm": true}).AssertUnprocessable()
	admin.Get(variants).AssertProp("axes.0.name", "Colore").AssertProp("axes.1.name", "Taglia")
	shop.Get(public).AssertProp("axes.0.name", "Taglia").AssertProp("axes.0.position", 2).
		AssertProp("axes.1.name", "Colore").AssertProp("axes.1.values.0.id", blue)
	shop.Get("/en"+variantURL).AssertProp("axes.0.name", "Size").AssertProp("axes.1.name", "Colour").
		AssertProp("axes.1.values.1.name", "Red").AssertProp("selection.values", []int64{red, small}).
		AssertProp("selection.photo", keys[asset(variantImage)])
	shop.Get(public+fmt.Sprintf("?value_2=%d", small)).AssertProp("selection.values", []int64{0, small})
	shop.Get(public+fmt.Sprintf("?value_1=%d", red)).AssertProp("selection.values", []int64{red})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": variantID, "sku": "ROSSO-S"})

	redVariant["revision"], redVariant["active"] = 0, false
	admin.PutJSON(fmt.Sprintf("%s/%d", variants, variantID), redVariant).AssertRedirect(variants)
	shop.Get(variantURL).AssertNotFound()
	shop.Get(asset(variantImage)).AssertNotFound()
}
