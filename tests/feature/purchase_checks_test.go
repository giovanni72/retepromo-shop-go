package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/operations"
)

const checksPath = "/admin/diagnostics"
const runCheck = checksPath + "/purchases"
const previewPath = checksPath + "/preview"

func TestPurchaseChecksThresholdsAndIsolation(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	ctx := a.shop.Context()
	a.admin.Get("/admin").AssertProp("purchaseCheck.stale", true).AssertPropMissing("purchaseCheck.details")
	a.admin.Get(checksPath).AssertProp("purchaseCheck.status", "unknown").AssertProp("simulation.countries.0", "IT")
	a.admin.PostJSON(runCheck, map[string]any{}).AssertOK().AssertJSONPath("status", "blocked")
	id := a.add(t, "prova", "10", "8", true)
	a.coupon(t, "10")
	a.admin.GetJSON(checksPath+"/products?q=prov").AssertOK().AssertJSONPath("0.product_id", id)
	if _, err := checkout.Methods.WhereEq("id", a.payment).Update(ctx, db.Values{"threshold_cents": 1000}); err != nil {
		t.Fatal(err)
	}
	report := a.admin.PostJSON(runCheck, map[string]any{}).AssertOK().AssertHeader("Cache-Control", "no-store").
		AssertJSONPath("status", "limited").AssertJSONPath("stale", false).AssertJSONPath("details.samples.0.goods", "800").
		AssertJSONPath("details.probes.0.amount", "999").AssertJSONPath("details.probes.0.allowed", false).
		AssertJSONPath("details.probes.1.allowed", true).AssertJSONPath("details.probes.2.amount", "1001")
	if strings.Contains(report.Body, "IT60X") || strings.Contains(report.Body, "Esegui il bonifico") {
		t.Fatal("private payment data in report")
	}
	a.admin.Get("/admin").AssertProp("purchaseCheck.status", "limited").AssertProp("purchaseCheck.stale", false).AssertPropMissing("purchaseCheck.details")
	a.admin.Get(checksPath).AssertProp("purchaseCheck.details.samples.0.promotion", true)
	in := operations.PreviewInput{Items: []operations.PreviewLine{{ProductID: id, Quantity: 1}}, Country: "IT", Account: "guest", Kind: models.PrivateCustomer, Coupon: "test10", ShippingID: a.shipping, PaymentID: a.payment}
	a.admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("goods.gross", "720").AssertJSONPath("reason", "payment").AssertJSONPath("methods.1.reason", "minimum")
	tax := catalogID(t, a.admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := checkout.Methods.WhereEq("id", a.shipping).Update(ctx, db.Values{"fee_value": 300, "tax_class_id": tax, "threshold_cents": 1500}); err != nil {
		t.Fatal(err)
	}
	a.admin.Get("/admin").AssertProp("purchaseCheck.stale", true)
	a.admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("total.gross", "1020").AssertJSONPath("discount", "80")
	a.shop.Get(fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", a.shipping, a.payment)).AssertProp("quote.totals.gross", "1020")
	in.Items[0].Quantity = 3
	a.admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("total.gross", "2160").AssertJSONPath("methods.0.fee.gross", "0")
	in.Coupon = "MISSING"
	a.admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("reason", "coupon")
	in.Coupon = ""
	in.Country = "FR"
	a.admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("reason", "country")
	in.Country = "IT"
	in.Items[0].Quantity = 0
	a.admin.PostJSON(previewPath, in).AssertUnprocessable()
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"minimum_quantity": 50, "stock": 30}); err != nil {
		t.Fatal(err)
	}
	a.admin.PostJSON(runCheck, map[string]any{}).AssertOK().AssertJSONPath("status", "blocked")
	a.shop.AssertDatabaseCount("shop_purchase_check", 1).AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("shop_coupon_uses", 0).
		AssertDatabaseCount("shop_payment_attempts", 0).AssertDatabaseCount("shop_order_receipts", 0).AssertDatabaseCount("shop_carts", 1).AssertDatabaseCount("shop_cart_items", 1)
}

func TestPurchaseChecksProfilesAndPermissions(t *testing.T) {
	a := newCheckoutStore(t, checkout.Pickup)
	id := a.add(t, "ritiro", "10", "", false)
	ctx := a.shop.Context()
	if _, err := db.Exec(ctx, "UPDATE shop_checkout_settings SET guest_enabled=false; UPDATE customer_registration_settings SET mode='confirmation'"); err != nil {
		t.Fatal(err)
	}
	in := operations.PreviewInput{Items: []operations.PreviewLine{{ProductID: id, Quantity: 1}}, Country: "IT", Account: "guest", Kind: models.BusinessCustomer}
	a.admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("reason", "guest")
	in.Account = "new"
	a.admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("reason", "confirmation")
	in.Account = "registered"
	a.admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("total.gross", "1000").AssertJSONPath("methods.0.kind", "pickup").AssertJSONPath("required.0", "email")
	a.admin.PostJSON(runCheck, map[string]any{}).AssertOK().AssertJSONPath("status", "limited")
	const roles = "/admin/settings/roles"
	a.admin.PostJSON(roles, map[string]any{"name": "Tecnico", "permissions": []string{"operations.read"}}).AssertRedirect(roles)
	role := catalogID(t, a.admin, "admin_roles", "name", "Tecnico")
	staff := a.admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &role }))
	tech := a.admin.NewBrowser().ActingAs(&staff)
	page := tech.Get(checksPath).AssertOK().AssertPropMissing("simulation")
	if strings.Contains(page.Body, "Bonifico prova") {
		t.Fatal("method leaked")
	}
	tech.GetJSON(checksPath + "/products?q=ritiro").AssertForbidden()
	tech.PostJSON(previewPath, in).AssertForbidden()
	tech.PostJSON(runCheck, map[string]any{}).AssertOK().AssertJSONPath("details.samples", []any{})
}

func TestPurchaseChecksFreeOnlineWithoutPayment(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	services.From(a.admin.Context()).PaymentGateways["stripe"] = &onlineGateway{}
	stripe := catalogID(t, a.admin, "shop_checkout_methods", "provider_id", "stripe")
	const methods = "/admin/catalog/checkout-methods"
	a.admin.PutJSON(fmt.Sprintf("%s/%d", methods, stripe), withMethodRevisions(t, a.admin, map[string]any{"name": "Carta", "kind": "online_checkout", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0"})).AssertRedirect(methods)
	if _, err := checkout.Methods.WhereEq("id", a.payment).Update(a.shop.Context(), db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	id := a.add(t, "zero", "10", "", false)
	a.coupon(t, "100")
	in := operations.PreviewInput{Items: []operations.PreviewLine{{ProductID: id, Quantity: 1}}, Country: "IT", Account: "guest", Kind: models.PrivateCustomer, Coupon: "TEST10"}
	res := a.admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("total.gross", "0").AssertJSONPath("methods.0.kind", "free")
	if strings.Contains(res.Body, "provider_") {
		t.Fatal("provider details leaked")
	}
	a.shop.AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("shop_payment_attempts", 0).AssertDatabaseCount("shop_coupon_uses", 0).AssertDatabaseCount("shop_purchase_check", 0)
}

func TestPurchaseChecksVariantGroupAndDeliveryFallback(t *testing.T) {
	a := newCheckoutStore(t, checkout.Pickup)
	admin := a.admin
	ctx := admin.Context()
	const groups = "/admin/catalog/customer-groups"
	admin.PostJSON(groups, map[string]any{"name_it": "Installatori", "name_en": "Installers", "tiers": []map[string]any{{"minimum_quantity": 4, "percentage": "10"}}}).AssertRedirect(groups)
	group := catalogID(t, admin, "customer_groups", "name_it", "Installatori")
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Colore", "values": []string{"Giallo", "Blu"}}).AssertRedirect("/admin/catalog/options")
	data := catalogProductData("merce-gruppi", "MERCE-GRUPPI")
	data["option_ids"] = []int64{catalogID(t, admin, "catalog_options", "name", "Colore")}
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	data["minimum_quantity"], data["packs"] = 2, 2
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-gruppi")
	variants := fmt.Sprintf("%s/%d/variants", productsPath, product)
	lines := []operations.PreviewLine{}
	for _, color := range []string{"Giallo", "Blu"} {
		id := catalogID(t, admin, "catalog_option_values", "name", color)
		code := "PROVA-" + strings.ToUpper(color)
		admin.PostJSON(variants, map[string]any{"sku": code, "price": "10", "stock": 20, "active": true, "value_ids": []int64{id}}).AssertRedirect(variants)
		lines = append(lines, operations.PreviewLine{ProductID: product, VariantID: catalogID(t, admin, "catalog_variants", "sku", code), Quantity: 2})
	}
	data["status"], data["revision"] = "published", 2
	admin.PutJSON(fmt.Sprintf("%s/%d", productsPath, product), data).AssertRedirect(fmt.Sprintf("%s/%d", productsPath, product))
	admin.GetJSON(checksPath+"/products?q=prova-blu").AssertOK().AssertJSONPath("0.variant_id", lines[1].VariantID).AssertJSONPath("0.minimum", 2)
	in := operations.PreviewInput{Items: lines, Country: "IT", Account: "registered", Kind: models.BusinessCustomer, GroupID: group}
	admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("total.gross", "3600").AssertJSONPath("group", "400")
	in.Items[0].Quantity = 3
	admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("reason", "item")
	in.Items[0].Quantity = 2
	in.Account = "guest"
	admin.PostJSON(previewPath, in).AssertUnprocessable()
	in.GroupID = 0
	if _, err := checkout.Methods.WhereEq("id", a.payment).Update(ctx, db.Values{"threshold_cents": 4200}); err != nil {
		t.Fatal(err)
	}
	const methods = "/admin/catalog/checkout-methods"
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Corriere a pagamento", "kind": checkout.Courier, "active": true, "fee_kind": "fixed", "fee": "2", "threshold": "45", "tax_class_id": data["tax_class_id"], "countries": []string{"IT"}})).AssertRedirect(methods)
	admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("total.gross", "4200")
	in.ShippingID = a.shipping
	admin.PostJSON(previewPath, in).AssertOK().AssertJSONPath("reason", "payment")
	admin.PostJSON(runCheck, map[string]any{}).AssertOK().AssertJSONPath("details.samples.0.variant", true)
	if _, err := db.Table("catalog_variants").WhereEq("product_id", product).Update(ctx, db.Values{"stock": 1}); err != nil {
		t.Fatal(err)
	}
	admin.Get("/admin").AssertProp("purchaseCheck.stale", true)
	admin.PostJSON(runCheck, map[string]any{}).AssertOK().AssertJSONPath("status", "blocked")
	admin.AssertDatabaseCount("shop_carts", 0).AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("customers", 0)
}
