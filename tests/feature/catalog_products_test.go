package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/tests"
)

const productsPath = "/admin/catalog/products"

func TestCatalogSimpleProductCanBeEditedAndFound(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin.Get(productsPath).AssertRedirect("/admin/login")
	regular := admin.Create(factories.User)
	admin.ActingAs(&regular).Get(productsPath).AssertForbidden()
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(productsPath+"/new").AssertInertia("Admin/Catalog/ProductForm").AssertProp("product.status", "draft")
	admin.PostJSON("/admin/catalog/references/categories", map[string]any{"name": "Abbigliamento"}).
		AssertRedirect("/admin/catalog/references")
	categoryID := catalogID(t, admin, "catalog_categories", "slug", "abbigliamento")
	taxID := catalogID(t, admin, "catalog_tax_classes", "basis_points", 2200)

	input := catalogProductData("borsa-tela", "bt-10")
	input["name"] = "Borsa in tela"
	input["status"] = "published"
	input["category_id"] = categoryID
	input["price"] = "12,40"
	input["stock"] = 25
	input["image_key"] = "/catalog/borsa.webp"
	input["gallery"] = []string{"/catalog/borsa-retro.webp", "/catalog/borsa-lato.webp"}
	input["english"] = map[string]string{"name": "Canvas bag", "description": "Cotton bag", "seo_title": "Buy a canvas bag"}
	admin.PostJSON(productsPath, input).AssertUnprocessable()
	input["tax_class_id"] = taxID
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "borsa-tela")
	url := fmt.Sprintf("%s/%d", productsPath, id)
	admin.AssertDatabaseHas("catalog_products", db.Values{
		"id": id, "model": "BT-10", "status": "published", "price_cents": 1240,
		"stock": 25, "minimum_quantity": 2, "packs": 2, "stock_revision": 0,
	})
	admin.DeleteJSON(url, map[string]any{"confirm": true}).AssertUnprocessable()
	admin.Get(url).AssertInertia("Admin/Catalog/ProductForm").AssertProp("english.seo_title", "Buy a canvas bag").
		AssertProp("gallery.0", "/catalog/borsa-retro.webp")
	admin.Get(productsPath+"?q=Canvas&type=simple&status=published&sort=price&direction=desc").
		AssertInertia("Admin/Catalog/Products").AssertProp("products.total", 1).AssertProp("products.data.0.category", "Abbigliamento").
		AssertProp("products.data.0.display_price", 1240).AssertProp("products.data.0.display_stock", 25)
	admin.PostJSON(productsPath, input).AssertUnprocessable()
	input["revision"] = 0
	input["stock"] = 32
	admin.PutJSON(url, input).AssertRedirect(url)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "stock": 32, "stock_revision": 1})
	admin.PutJSON(url, input).AssertUnprocessable()
	input["revision"] = 1
	input["manage_stock"] = false
	input["stock"] = 0
	admin.PutJSON(url, input).AssertRedirect(url)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "manage_stock": false, "stock": 32, "stock_revision": 1})
	admin.DeleteJSON(url, map[string]any{"confirm": false, "revision": 1}).AssertUnprocessable()
	admin.DeleteJSON(url, map[string]any{"confirm": true, "revision": 2}).AssertRedirect(productsPath)
	admin.AssertDatabaseMissing("catalog_products_translations", db.Values{"entity_id": id})
	admin.AssertDatabaseMissing("catalog_product_images", db.Values{"product_id": id})
}

func TestCatalogVariantsOwnPriceStockAndOptionCombinations(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Taglia", "values": []string{"S", "M"}}).
		AssertRedirect("/admin/catalog/options")
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Colore", "values": []string{"Verde", "Blu"}}).
		AssertRedirect("/admin/catalog/options")
	color := catalogID(t, admin, "catalog_options", "name", "Colore")
	size := catalogID(t, admin, "catalog_options", "name", "Taglia")
	green := catalogID(t, admin, "catalog_option_values", "name", "Verde")
	blue := catalogID(t, admin, "catalog_option_values", "name", "Blu")
	small := catalogID(t, admin, "catalog_option_values", "name", "S")
	admin.Get("/admin/catalog/options").AssertInertia("Admin/Catalog/Options")

	input := catalogProductData("polo", "polo")
	input["option_ids"] = []int64{color, size}
	input["price"] = "900"
	input["stock"] = 999
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "polo")
	url := fmt.Sprintf("%s/%d", productsPath, id)
	variantsURL := url + "/variants"
	admin.Get(variantsURL).AssertInertia("Admin/Catalog/Variants").AssertProp("axes.0.name", "Colore").AssertProp("axes.1.name", "Taglia")
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "price_cents": 0, "stock": 0})

	input["status"] = "published"
	input["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "basis_points", 2200)
	input["revision"] = 0
	admin.PutJSON(url, input).AssertUnprocessable()
	first := map[string]any{"sku": "polo-verde-s", "price": "14,95", "stock": 12, "active": true, "value_ids": []int64{small, green}}
	admin.PostJSON(variantsURL, first).AssertUnprocessable()
	first["value_ids"] = []int64{green, small}
	admin.PostJSON(variantsURL, first).AssertRedirect(variantsURL)
	greenID := catalogID(t, admin, "catalog_variants", "sku", "POLO-VERDE-S")
	first["sku"] = "duplicate"
	admin.PostJSON(variantsURL, first).AssertUnprocessable().AssertJSONPath("errors.value_ids.0", "Questa combinazione di opzioni esiste già.")
	first["sku"] = "POLO-VERDE-S"
	first["value_ids"] = []int64{blue, small}
	admin.PostJSON(variantsURL, first).AssertUnprocessable().AssertJSONPath("errors.sku.0", "Questo SKU è già assegnato a una variante.")
	first["sku"] = "POLO-BLU-S"
	first["active"] = false
	first["price"] = "0,01"
	admin.PostJSON(variantsURL, first).AssertRedirect(variantsURL)
	blueID := catalogID(t, admin, "catalog_variants", "sku", "POLO-BLU-S")
	admin.Get(variantsURL+"?q=blu&status=inactive").AssertInertia("Admin/Catalog/Variants").
		AssertProp("variants.total", 1).AssertProp("variants.data.0.value_ids", []int64{blue, small})
	admin.Get(productsPath+"?type=variable&q=POLO-BLU&sort=stock").AssertInertia("Admin/Catalog/Products").
		AssertProp("products.data.0.display_price", 1495).AssertProp("products.data.0.display_stock", 12).AssertProp("products.data.0.variant_count", 2)

	input["revision"] = 2
	input["option_ids"] = []int64{size, color}
	admin.PutJSON(url, input).AssertUnprocessable()
	input["option_ids"] = []int64{color, size}
	admin.PutJSON(url, input).AssertRedirect(url)
	other := admin.Create(factories.CatalogProduct)
	admin.PutJSON(fmt.Sprintf("%s/%d/variants/%d", productsPath, other.ID, greenID), first).AssertNotFound()

	first["value_ids"] = []int64{green, small}
	first["sku"] = "POLO-VERDE-S"
	first["price"] = "14,95"
	first["revision"] = 0
	first["stock"] = 8
	admin.PutJSON(fmt.Sprintf("%s/%d", variantsURL, greenID), first).AssertRedirect(variantsURL)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "status": "draft", "price_cents": 0})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": greenID, "active": false, "stock": 8, "stock_revision": 1})
	admin.DeleteJSON(fmt.Sprintf("%s/%d", variantsURL, greenID), map[string]any{"confirm": true, "revision": 1}).AssertRedirect(variantsURL)
	admin.DeleteJSON(fmt.Sprintf("%s/%d", variantsURL, blueID), map[string]any{"confirm": true, "revision": 0}).AssertRedirect(variantsURL)
	admin.AssertDatabaseMissing("catalog_variant_values", db.Values{"variant_id": greenID})
	input["revision"] = 6
	input["option_ids"] = []int64{}
	admin.PutJSON(url, input).AssertRedirect(url)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "status": "draft", "price_cents": 0})
	admin.Get(productsPath+"?type=simple&q=POLO").AssertInertia("Admin/Catalog/Products").AssertProp("products.total", 1)
}

func catalogProductData(slug, model string) map[string]any {
	return map[string]any{
		"name": slug, "slug": slug, "model": model, "status": "draft", "price": "0,00",
		"stock": 0, "manage_stock": true, "minimum_quantity": 2, "packs": 2,
	}
}

func catalogID(t *testing.T, client *laraveltest.Client, table, column string, key any) int64 {
	t.Helper()
	id, err := db.Table(table).WhereEq(column, key).Value[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	return id
}
