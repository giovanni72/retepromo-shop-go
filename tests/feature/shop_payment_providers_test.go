package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/paymentgateways"
	"app/tests"
)

func TestCheckoutKeepsAttemptsAndEventsOwnedBySelectedProvider(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	operator := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&operator)
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Ritiro IT", "kind": "pickup", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"},
	})).AssertRedirect(methods)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro IT")
	const secondProvider = "payment-fixture"
	secondID, err := checkout.Methods.InsertGetID(shop.Context(), db.Values{"name": "Secondo provider", "kind": checkout.OnlineCheckout,
		"provider_id": secondProvider, "fee_kind": checkout.Fixed, "sort_order": 51})
	if err != nil {
		t.Fatal(err)
	}
	stripeID := catalogID(t, admin, "shop_checkout_methods", "provider_id", "stripe")
	gateway := func() *onlineGateway { return &onlineGateway{sessions: map[string]paymentgateways.Session{}} }
	stripe, second := gateway(), gateway()
	for id, gateway := range map[string]*onlineGateway{"stripe": stripe, secondProvider: second} {
		services.From(admin.Context()).PaymentGateways[id] = gateway
		services.From(shop.Context()).PaymentGateways[id] = gateway
	}
	for id, name := range map[int64]string{stripeID: "Carta", secondID: "Secondo provider"} {
		admin.PutJSON(fmt.Sprintf("%s/%d", methods, id), withMethodRevisions(t, admin,
			map[string]any{"name": name, "kind": checkout.OnlineCheckout, "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0"})).
			AssertRedirect(methods)
	}
	product := catalogProductData("due-provider", "DUE-PAY")
	product["status"], product["price"], product["stock"] = "published", "21,00", 3
	product["minimum_quantity"], product["packs"] = 1, 1
	product["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	productID := catalogID(t, admin, "catalog_products", "slug", "due-provider")
	customer := createVerifiedCustomer(t, shop, "payment-providers@example.test", models.PrivateCustomer)
	browser := shop.ActingAs(&customer)
	address, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": customer.ID, "label": "Casa", "shipping_country": "IT"})
	if err != nil {
		t.Fatal(err)
	}
	place := func(methodID int64) string {
		t.Helper()
		browser.PostJSON("/cart/items", map[string]any{"product_id": productID, "quantity": 1}).AssertRedirect("/cart?country=IT")
		saveCheckoutForAddress(t, browser, address)
		preview := fmt.Sprintf("/checkout?address=%d&shipping=%d&payment=%d", address, shipping, methodID)
		token := browser.Get(preview).AssertProp("quote.payment.0.provider_id", "stripe").
			AssertProp("quote.payment.1.provider_id", secondProvider).Prop[string]("reviewToken")
		first := browser.WithoutRedirects().PostJSON("/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
		location, err := url.Parse(first.Header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		path := location.Path
		browser.WithoutRedirects().PostJSON(path+"/payment", nil).AssertStatus(302).
			AssertHeader("Location", "https://checkout.stripe.com/c/pay/cs_test_1")
		return path
	}
	stripeOrder, secondOrder := place(stripeID), place(secondID)
	if stripe.creates != 1 || second.creates != 1 || stripe.charge.Reference == second.charge.Reference {
		t.Fatal("le conferme non hanno usato i due provider scelti")
	}
	const eventID, sessionID = "event-shared", "cs_test_1"
	secondWebhook := "/api/payments/" + secondProvider + "/webhook"
	stripeWebhook := "/api/payments/stripe/webhook"
	secondEvent := paymentgateways.Event{ID: eventID, SessionID: sessionID, Reference: second.charge.Reference}
	shop.PostJSON(secondWebhook, secondEvent).AssertStatus(400)
	shop.WithHeader("Stripe-Signature", "fixture-signed").PostJSON(stripeWebhook, secondEvent).AssertNoContent()
	shop.AssertDatabaseCount("shop_payment_events", 0)
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(shop.Context(), db.Values{"maintenance_enabled": true}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/").AssertStatus(503)
	shop.WithHeader("X-Payment-Signature", "fixture-signed").PostJSON(secondWebhook, secondEvent).
		AssertNoContent().AssertHeader("Cache-Control", "no-store")
	shop.WithHeader("X-Payment-Signature", "fixture-signed").PostJSON(secondWebhook, secondEvent).AssertNoContent()
	shop.AssertDatabaseCount("shop_payment_events", 1)
	stripeEvent := paymentgateways.Event{ID: eventID, SessionID: sessionID, Reference: stripe.charge.Reference}
	shop.WithHeader("Stripe-Signature", "fixture-signed").PostJSON(stripeWebhook, stripeEvent).AssertNoContent()
	shop.AssertDatabaseCount("shop_payment_events", 2)
	for _, current := range []*onlineGateway{stripe, second} {
		session := current.sessions[sessionID]
		session.State, session.Intent = paymentgateways.Paid, "intent-shared"
		current.sessions[sessionID] = session
	}
	if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(shop.Context(), db.Values{"maintenance_enabled": false}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{stripeOrder, secondOrder} {
		browser.GetJSON(path+"/payment-status").AssertOK().AssertJSONPath("attempt", "paid")
	}
	delete(services.From(shop.Context()).PaymentGateways, secondProvider)
	shop.PostJSON(secondWebhook, secondEvent).AssertStatus(503)
	browser.PostJSON("/cart/items", map[string]any{"product_id": productID, "quantity": 1}).AssertRedirect("/cart?country=IT")
	saveCheckoutForAddress(t, browser, address)
	browser.Get(fmt.Sprintf("/checkout?address=%d&shipping=%d", address, shipping)).
		AssertProp("quote.payment.0.provider_id", "stripe").AssertPropMissing("quote.payment.1")
	browser.GetJSON(secondOrder+"/payment-status").AssertOK().AssertJSONPath("attempt", "paid")
}
