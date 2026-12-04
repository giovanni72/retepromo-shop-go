package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func TestVariantCommercePreservesParentAndRespectsEachCombination(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const options = "/admin/catalog/options"
	admin.PostJSON(options, map[string]any{"name": "Misura", "values": []string{"Piccola", "Media", "Grande"}}).AssertRedirect(options)
	axis := catalogID(t, admin, "catalog_options", "name", "Misura")
	small := catalogID(t, admin, "catalog_option_values", "name", "Piccola")
	medium := catalogID(t, admin, "catalog_option_values", "name", "Media")
	large := catalogID(t, admin, "catalog_option_values", "name", "Grande")
	const categoryPath = "/admin/catalog/references/categories"
	admin.PostJSON(categoryPath, map[string]any{"name": "Linea demo"}).AssertRedirect("/admin/catalog/references")
	category := catalogID(t, admin, "catalog_categories", "name", "Linea demo")
	item := catalogProductData("merce-con-varianti", "MERCE-CON-VARIANTI")
	item["status"], item["price"], item["stock"], item["category_id"] = "published", "27,40", 82, category
	item["minimum_quantity"], item["packs"] = 4, 2
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-con-varianti")
	productURL := fmt.Sprintf("%s/%d", productsPath, product)
	variantsURL := productURL + "/variants"
	const publicURL = "/products/merce-con-varianti"
	admin.Get(productURL).AssertProp("variantCommerce", nil).AssertProp("publicUrl", publicURL)
	shop.Get(publicURL).AssertOK()
	item["status"], item["option_ids"] = "draft", []int64{axis}
	save := func() {
		t.Helper()
		item["revision"] = admin.Get(productURL).Prop[int64]("product.revision")
		admin.PutJSON(productURL, item).AssertRedirect(productURL)
	}
	item["price"], item["stock"] = "99,00", 999
	save()
	admin.Get(productURL).AssertProp("variantCommerce.minimum_price", nil).AssertProp("publicUrl", "")
	shop.Get(publicURL).AssertNotFound()
	createVariant := func(sku, price string, stock int64, active bool, value int64) int64 {
		t.Helper()
		admin.PostJSON(variantsURL, map[string]any{"sku": sku, "price": price, "stock": stock, "active": active, "value_ids": []int64{value}}).
			AssertRedirect(variantsURL)
		return catalogID(t, admin, "catalog_variants", "sku", sku)
	}
	first := createVariant("DEMO-PICCOLA", "12,00", 2, true, small)
	second := createVariant("DEMO-MEDIA", "18,00", 3, true, medium)
	inactive := createVariant("DEMO-GRANDE", "0,01", 99, false, large)
	item["status"] = "published"
	save()
	editor := admin.Get(productURL).AssertProp("variantCommerce.minimum_price", 1200).AssertProp("variantCommerce.maximum_price", 1800).
		AssertProp("variantCommerce.stock", 5).AssertProp("variantCount", 3).AssertProp("publicUrl", publicURL)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": product, "price_cents": 2740, "stock": 82})
	shop.Get(publicURL).AssertOK().AssertProp("product.totals.gross", 1200).AssertProp("product.available", false).
		AssertProp("variants.0.available", false).AssertProp("variants.1.available", false)
	shop.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": second, "quantity": 4}).AssertUnprocessable()
	if _, err := db.Table("catalog_categories").WhereEq("id", category).Update(shop.Context(), db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	admin.Get(productURL).AssertProp("product.status", "published").AssertProp("publicUrl", "")
	shop.Get(publicURL).AssertNotFound()
	if _, err := db.Table("catalog_categories").WhereEq("id", category).Update(shop.Context(), db.Values{"active": true}); err != nil {
		t.Fatal(err)
	}
	item["manage_stock"] = false
	save()
	firstURL := fmt.Sprintf("%s/%d", variantsURL, first)
	variant := map[string]any{"revision": 0, "product_stock_revision": editor.Prop[int64]("product.stock_revision"),
		"sku": "DEMO-PICCOLA", "price": "12,00", "stock": 0, "active": true, "value_ids": []int64{small}}
	admin.PutJSON(firstURL, variant).AssertUnprocessable().
		AssertJSONPath("errors.revision.0", "La gestione della giacenza del prodotto è cambiata. Ricarica la pagina prima di riprovare.")
	variant["product_stock_revision"] = admin.Get(productURL).Prop[int64]("product.stock_revision")
	admin.PutJSON(firstURL, variant).AssertRedirect(variantsURL)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": first, "stock": 2})
	shop.Get(publicURL).AssertProp("product.available", true).AssertProp("variants.0.available", true).AssertProp("variants.1.available", true)
	shop.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": second, "quantity": 4}).AssertRedirect("/cart?country=IT")
	item["manage_stock"] = true
	save()
	for _, id := range []int64{first, second, inactive} {
		version, err := db.Table("catalog_variants").WhereEq("id", id).Value[int64](admin.Context(), "revision")
		if err != nil {
			t.Fatal(err)
		}
		admin.DeleteJSON(fmt.Sprintf("%s/%d", variantsURL, id), map[string]any{"confirm": true, "revision": version}).AssertRedirect(variantsURL)
	}
	item["option_ids"], item["status"], item["price"], item["stock"] = []int64{}, "published", "99,00", 0
	save()
	admin.Get(productURL).AssertProp("variantCommerce", nil).AssertProp("publicUrl", "").AssertProp("product.status", "draft").
		AssertProp("product.price_cents", 2740).AssertProp("product.stock", 82)
	shop.Get(publicURL).AssertNotFound()
	item["price"], item["stock"] = "27,40", 82
	save()
	admin.Get(productURL).AssertProp("product.status", "published").AssertProp("publicUrl", publicURL)
	shop.Get(publicURL).AssertOK().AssertProp("product.totals.gross", 2740)
}
