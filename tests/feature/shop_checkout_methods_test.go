package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/support/checkout"
	"app/tests"
)

func TestCheckoutPersistsMethodsAndRepricesWhenShippingChanges(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const methods = "/admin/catalog/checkout-methods"
	const taxes = "/admin/catalog/taxes"
	const selection = "/en/checkout/methods"
	admin.PutJSON(taxes+"/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "exclusive"})).AssertRedirect(taxes)
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT", "FR"}, "guest_enabled": true})).AssertRedirect(methods)
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Corriere", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "5", "threshold": "0", "countries": []string{"IT"}, "tax_class_id": taxClass,
	})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Ritiro", "kind": "pickup", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT", "FR"}, "sort_order": 10,
	})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Pagamento differito", "kind": "cash_on_delivery", "active": true, "fee_kind": "percent", "fee": "10", "threshold": "30", "tax_class_id": taxClass,
	})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Pagamento alla consegna", "kind": "cash_on_delivery", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0",
	})).AssertRedirect(methods)
	courier := catalogID(t, admin, "shop_checkout_methods", "name", "Corriere")
	pickup := catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro")
	deferred := catalogID(t, admin, "shop_checkout_methods", "name", "Pagamento differito")
	standard := catalogID(t, admin, "shop_checkout_methods", "name", "Pagamento alla consegna")
	item := catalogProductData("merce-metodi-salvati", "MERCE-METODI-SALVATI")
	item["status"], item["price"], item["stock"], item["tax_class_id"] = "published", "10,00", 6, taxClass
	item["price_mode"] = "exclusive"
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-metodi-salvati")
	shop.PostJSON("/en/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/en/cart?country=IT")
	const page = "/en/checkout"
	before := shop.Get(page).AssertPropMissing("reviewToken")
	shop.PostJSON(selection, map[string]any{"cart_revision": before.Prop[int64]("cartRevision"), "shipping": courier}).AssertUnprocessable().
		AssertJSONPath("errors.methods.0", "Check and save the order details before choosing shipping and payment.")
	details := checkout.Details{Kind: models.PrivateCustomer,
		Contact: map[string]string{"email": "methods@example.test", "first_name": "Ada", "last_name": "Rossi"},
		Shipping: map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678",
			"shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"},
	}
	shop.PostJSON(page+"/guest-details", details).AssertRedirect(page)
	before = shop.Get(page).AssertProp("selection.shipping", courier).AssertProp("selection.payment", 0).AssertPropMissing("reviewToken")
	revision := before.Prop[int64]("cartRevision")
	stored := map[string]any{"cart_revision": revision, "shipping": courier, "payment": deferred}
	shop.PostJSON(selection, stored).AssertRedirect(page)
	preview := shop.Get(page).AssertProp("selection.shipping", courier).AssertProp("selection.payment", deferred).
		AssertProp("quote.cart.totals.gross", "2440").AssertProp("quote.totals.gross", "3422").AssertProp("quote.totals.tax", "617")
	token := preview.Prop[string]("reviewToken")
	shop.AssertDatabaseHas("shop_checkout_drafts", db.Values{"shipping_method_id": courier, "payment_method_id": deferred})
	shop.AssertDatabaseCount("shop_orders", 0)
	shop.AssertDatabaseCount("shop_order_receipts", 0)
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 6})
	shop.PostJSON(selection, stored).AssertUnprocessable().AssertJSONPath("errors.cart.0", "The cart or order details changed. Reload the page and try again.")
	shop.NewBrowser().PostJSON(selection, stored).AssertUnprocessable()
	changed := map[string]any{"cart_revision": preview.Prop[int64]("cartRevision"), "shipping": pickup, "payment": deferred}
	shop.PostJSON(selection, changed).AssertRedirect(page + "?methods_changed=1")
	shop.Get(page+"?methods_changed=1").AssertProp("quote.methods_changed", true).AssertProp("selection.shipping", pickup).
		AssertProp("selection.payment", standard).AssertProp("quote.payment.0.id", standard).AssertPropMissing("quote.payment.1").AssertProp("quote.totals.gross", "2440")
	shop.PostJSON(page+"/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	shop.AssertDatabaseHas("shop_checkout_drafts", db.Values{"shipping_method_id": pickup, "payment_method_id": standard})
	details.Shipping["shipping_country"], details.Shipping["shipping_city"], details.Shipping["shipping_postal"] = "FR", "Paris", "75001"
	shop.PostJSON(page+"/guest-details", details).AssertRedirect(page)
	preview = shop.Get(page).AssertProp("quote.cart.country", "FR").AssertProp("selection.shipping", pickup).AssertProp("selection.payment", standard)
	token = preview.Prop[string]("reviewToken")
	shop.WithoutRedirects().PostJSON(page+"/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
	id := catalogID(t, shop, "shop_orders", "gross_cents", 2440)
	shop.Get(fmt.Sprintf("%s/receipt/%d", page, id)).AssertProp("order.snapshot.shipping.id", pickup).AssertProp("order.snapshot.payment.id", standard)
	shop.AssertDatabaseCount("shop_checkout_drafts", 0)
}
