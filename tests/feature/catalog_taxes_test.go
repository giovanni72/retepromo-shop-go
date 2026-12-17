package feature_test

import (
	"fmt"
	"testing"

	"app/database/factories"
	"app/tests"
)

func TestCatalogTaxesResolveCountryAndProtectReferences(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	const path = "/admin/catalog/taxes"
	admin.Get(path).AssertRedirect("/admin/login")
	user := admin.Create(factories.User)
	admin.ActingAs(&user).Get(path).AssertForbidden()
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(path).AssertInertia("Admin/Taxes/Index").AssertProp("settings.price_mode", "inclusive")
	admin.PutJSON(path+"/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "exclusive"})).AssertRedirect(path)
	admin.PostJSON(path+"/rates", withFiscalRevision(t, admin, map[string]any{"name": "IVA demo", "percentage": "7,25", "active": true})).AssertRedirect(path)
	admin.PostJSON(path+"/rates", withFiscalRevision(t, admin, map[string]any{"name": "Errore", "percentage": "7,251", "active": true})).AssertUnprocessable()
	rate := catalogID(t, admin, "catalog_tax_rates", "name", "IVA demo")
	base := catalogID(t, admin, "catalog_tax_rates", "name", "IVA 22% · IT")
	admin.PostJSON(path+"/classes", withFiscalRevision(t, admin, map[string]any{"name": "Merce demo", "rate_id": base, "active": true})).AssertRedirect(path)
	class := catalogID(t, admin, "catalog_tax_classes", "name", "Merce demo")
	admin.PutJSON(path+"/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "exclusive", "default_class_id": class})).AssertRedirect(path)
	admin.Get(productsPath+"/new").AssertProp("product.tax_class_id", class)
	rule := map[string]any{"class_id": class, "rate_id": rate, "country": "DE"}
	admin.PostJSON(path+"/rules", withFiscalRevision(t, admin, rule)).AssertRedirect(path)
	admin.PostJSON(path+"/rules", withFiscalRevision(t, admin, rule)).AssertRedirect(path)
	admin.Get(path).AssertProp("rules.0.class_id", class)
	admin.Get(fmt.Sprintf("%s?class_id=%d&amount=0.07&quantity=2&country=DE", path, class)).
		AssertProp("quote.basis_points", 725).AssertProp("quote.net", "14").AssertProp("quote.tax", "1").AssertProp("quote.gross", "15")
	input := catalogProductData("merce-iva", "merce-iva")
	input["status"], input["price"], input["tax_class_id"], input["stock"] = "published", "100,00", class, 3
	input["minimum_quantity"], input["packs"] = 1, 1
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	shop.Get("/products/merce-iva").AssertProp("tariff.country", "IT").AssertProp("product.totals.tax", 2200).AssertProp("product.totals.gross", 12200)
	shop.Get("/products/merce-iva?country=DE").AssertProp("product.totals.net", 10000).AssertProp("product.totals.tax", 725).AssertProp("product.totals.gross", 10725)
	shop.Get("/products/merce-iva?country=XX").AssertStatus(400)
	preferences := "/admin/settings/taxes"
	admin.Get(preferences).AssertProp("settings.price_display", "inclusive")
	for _, display := range []string{"exclusive", "both", "inclusive", "invalid"} {
		response := admin.PutJSON(path+"/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "exclusive", "price_display": display, "default_class_id": class}))
		if display == "invalid" {
			response.AssertUnprocessable()
			continue
		}
		response.AssertRedirect(path)
		shop.Get("/products/merce-iva").AssertProp("priceDisplay", display).AssertProp("product.totals.net", 10000).AssertProp("product.totals.gross", 12200)
	}
	admin.PutJSON(preferences, withFiscalRevision(t, admin, map[string]any{"country": "DE", "price_mode": "exclusive", "default_class_id": class})).AssertRedirect(preferences)
	shop.Get("/products/merce-iva").AssertProp("tariff.country", "DE").AssertProp("product.totals.tax", 725)
	simulate := fmt.Sprintf("%s/preview?preview_product=true&class_id=%d&amount=100&quantity=1", preferences, class)
	admin.Get(simulate).AssertProp("quote.country", "DE").AssertProp("quote.tax", "725")
	admin.Get(simulate+"&country=BASE").AssertProp("quote.country", "").AssertProp("quote.tax", "2200")
	admin.PutJSON(preferences, withFiscalRevision(t, admin, map[string]any{"country": "", "price_mode": "exclusive", "default_class_id": class})).AssertRedirect(preferences)
	shop.Get("/products/merce-iva").AssertProp("tariff.country", "").AssertProp("product.totals.tax", 2200)
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"DE"}, "guest_enabled": true})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Consegna DE", "kind": "courier", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"DE"}})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Contrassegno", "kind": "cash_on_delivery", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0"})).AssertRedirect(methods)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-iva")
	shop.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 1}).AssertRedirect("/cart?country=")
	shop.Get("/cart").AssertProp("quote.country", "").AssertProp("quote.totals.tax", "2200")
	shop.Get("/checkout").AssertProp("quote.cart.country", "DE").AssertProp("quote.cart.totals.tax", "725")
	admin.PutJSON(path+"/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "inclusive"})).AssertUnprocessable()
	admin.PutJSON(fmt.Sprintf("%s/rates/%d", path, rate), withFiscalRevision(t, admin, map[string]any{"name": "IVA demo", "percentage": "7,25", "active": false})).AssertUnprocessable()
	admin.PutJSON(fmt.Sprintf("%s/classes/%d", path, class), withFiscalRevision(t, admin, map[string]any{"name": "Merce demo", "rate_id": base, "active": false})).AssertUnprocessable()
	admin.DeleteJSON(fmt.Sprintf("%s/rates/%d", path, rate), withFiscalRevision(t, admin, nil)).AssertUnprocessable()
	ruleID := catalogID(t, admin, "catalog_tax_rules", "class_id", class)
	admin.DeleteJSON(fmt.Sprintf("%s/rules/%d", path, ruleID), withFiscalRevision(t, admin, nil)).AssertRedirect(path)
	admin.DeleteJSON(fmt.Sprintf("%s/rates/%d", path, rate), withFiscalRevision(t, admin, nil)).AssertRedirect(path)
	shop.Get("/products/merce-iva?country=DE").AssertProp("tariff.basis_points", 2200)
}
