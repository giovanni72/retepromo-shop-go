package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/support/cart"
	"app/support/checkout"
	"app/support/customerfields"
	"app/tests"
)

func TestFreeShippingUsesDeliveryCoverageAndConfirmsWithZeroCharge(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const methods = "/admin/catalog/checkout-methods"
	const page = "/en/checkout"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{
		"countries": []string{"IT", "FR"}, "guest_enabled": true,
	})).AssertRedirect(methods)
	class := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	const taxes = "/admin/catalog/taxes"
	admin.PutJSON(taxes+"/charge-classes", withFiscalRevision(t, admin, map[string]any{"shipping_class_id": class})).AssertRedirect(taxes)
	method := withMethodRevisions(t, admin, map[string]any{
		"name": "Consegna gratuita", "name_en": "Free delivery", "kind": checkout.FreeShipping,
		"active": true, "delivery_days": 3, "fee_kind": "percent", "fee": "5", "threshold": "10", "tax_class_id": class,
	})
	admin.PostJSON(methods, method).AssertUnprocessable().
		AssertJSONPath("errors.fee.0", "La spedizione gratuita richiede un costo fisso pari a zero.").
		AssertJSONPath("errors.threshold.0", "La spedizione gratuita è disponibile senza soglia.").
		AssertJSONPath("errors.tax_class_id.0", "La spedizione gratuita non prevede una classe IVA.").
		AssertJSONPath("errors.countries.0", "Scegli almeno un paese servito.")
	method["fee_kind"], method["fee"], method["threshold"], method["tax_class_id"] = "fixed", "0", "0", nil
	method["countries"] = []string{"IT"}
	admin.PostJSON(methods, method).AssertRedirect(methods)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Consegna gratuita")
	admin.AssertDatabaseHas("shop_checkout_methods", db.Values{
		"id": shipping, "fee_value": 0, "threshold_cents": 0, "tax_class_id": nil, "delivery_days": 3,
	})
	updated := admin.Get(methods).Prop[checkout.MethodRevisions]("methodRevisions")
	if updated.Payment != method["payment_revision"] || updated.Shipping <= method["shipping_revision"].(int64) {
		t.Fatal("free shipping must advance only the shipping revision")
	}
	coverage, err := checkout.ConfiguredCoverage(admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(coverage.WithoutShipping) != 1 || coverage.WithoutShipping[0] != "FR" {
		t.Fatalf("unexpected shipping coverage: %#v", coverage.WithoutShipping)
	}
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Contrassegno", "kind": checkout.CashOnDelivery, "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0",
	})).AssertRedirect(methods)
	payment := catalogID(t, admin, "shop_checkout_methods", "name", "Contrassegno")
	data := catalogProductData("merce-consegna-gratuita", "FREE-SHIPPING-ITEM")
	data["status"], data["price"], data["stock"], data["tax_class_id"] = "published", "12,20", 6, class
	data["minimum_quantity"], data["packs"] = 1, 1
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-consegna-gratuita")
	shop.PostJSON("/en/cart/items", map[string]any{"product_id": product, "quantity": 1}).AssertRedirect("/en/cart?country=IT")
	shop.Get(page).AssertProp("countries", []string{"IT"}).AssertProp("quote.shipping.0.id", shipping).
		AssertProp("quote.shipping.0.fee.gross", "0").AssertProp("quote.shipping.0.tax_class_id", nil).
		AssertPropMissing("reviewToken")

	policy := customerfields.Policy{}.Choices(customerfields.All)
	policy[models.PrivateCustomer]["shipping_street"] = customerfields.Optional
	admin.PutJSON("/admin/settings/customer-fields", map[string]any{"revision": 0, "choices": policy}).AssertRedirect("/admin/settings/customer-fields")
	details := checkout.Details{Kind: models.PrivateCustomer,
		Contact: map[string]string{"email": "free-shipping@example.test", "first_name": "Ada", "last_name": "Rossi"},
		Shipping: map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678",
			"shipping_country": "IT", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"},
	}
	shop.PostJSON(page+"/guest-details", details).AssertRedirect(page)
	shop.Get(page).AssertProp("reviewError", "Enter a street, city and postal code in the shipping address.").AssertPropMissing("reviewToken")
	details.Shipping["shipping_street"] = "Via Roma"
	shop.PostJSON(page+"/guest-details", details).AssertRedirect(page)
	preview := shop.Get(page).AssertProp("selection.shipping", shipping).AssertProp("selection.payment", payment).
		AssertProp("quote.shipping.0.name_en", "Free delivery").AssertProp("quote.shipping.0.delivery_days", 3).
		AssertProp("quote.totals.gross", "1220")
	staleToken := preview.Prop[string]("reviewToken")
	for key, value := range withMethodRevisions(t, admin, nil) {
		method[key] = value
	}
	method["countries"] = []string{"IT", "FR"}
	admin.PutJSON(fmt.Sprintf("%s/%d", methods, shipping), method).AssertRedirect(methods)
	admin.Get(methods).AssertProp("methodRevisions.payment_revision", method["payment_revision"])
	shop.PostJSON(page+"/guest-orders", map[string]any{"review_token": staleToken, "confirm": true}).AssertUnprocessable()
	shop.AssertDatabaseCount("shop_orders", 0)
	token := shop.Get(page).Prop[string]("reviewToken")
	shop.WithoutRedirects().PostJSON(page+"/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
	order := catalogID(t, shop, "shop_orders", "gross_cents", 1220)
	shop.Get(fmt.Sprintf("%s/receipt/%d", page, order)).AssertProp("order.snapshot.shipping.kind", checkout.FreeShipping).
		AssertProp("order.snapshot.shipping.fee.gross", "0").AssertProp("order.snapshot.shipping.fee.tax", "0")
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 5})

	const drafts = "/admin/orders/drafts"
	draft := admin.WithoutRedirects().PostJSON(drafts, map[string]any{}).AssertStatus(302).Header.Get("Location")
	draftDetails := checkout.DraftDetails{Customer: details,
		Lines:      []checkout.DraftLine{{ItemKey: cart.ItemKey{ProductID: product}, Quantity: 1}},
		ShippingID: shipping, PaymentID: payment, ShippingFee: "2,00",
	}
	admin.PutJSON(draft, map[string]any{"revision": 0, "details": draftDetails, "review": true}).AssertRedirect(draft + "?review=1")
	admin.Get(draft+"?review=1").AssertProp("previewIssues", map[string][]string{
		"details.shipping_fee": {"La spedizione gratuita non può avere un costo."},
	})
	draftDetails.ShippingFee = ""
	admin.PutJSON(draft, map[string]any{"revision": 1, "details": draftDetails, "review": true}).AssertRedirect(draft + "?review=1")
	admin.Get(draft+"?review=1").AssertProp("review.snapshot.shipping.kind", checkout.FreeShipping).
		AssertProp("review.snapshot.shipping.fee.gross", "0").AssertProp("review.snapshot.totals.gross", "1220")
}
