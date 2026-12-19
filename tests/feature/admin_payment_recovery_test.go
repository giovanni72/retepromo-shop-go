package feature_test

import (
	"fmt"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/paymentgateways"
	"app/tests"
)

func TestAdminRecoversOnlyTheProviderSessionVerifiedForTheOrder(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	operator := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&operator)
	gateway := &onlineGateway{sessions: map[string]paymentgateways.Session{}}
	services.From(admin.Context()).PaymentGateways["stripe"] = gateway
	services.From(shop.Context()).PaymentGateways["stripe"] = gateway
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "order_receipt_enabled": true})).
		AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Ritiro IVA", "kind": "pickup", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro IVA")
	payment := catalogID(t, admin, "shop_checkout_methods", "provider_id", "stripe")
	admin.PutJSON(fmt.Sprintf("%s/%d", methods, payment), withMethodRevisions(t, admin,
		map[string]any{"name": "Carta", "kind": "online_checkout", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0"})).AssertRedirect(methods)
	item := catalogProductData("recupero-pagamento", "PAY-RECOVERY")
	item["status"], item["price"], item["stock"] = "published", "12,20", 3
	item["minimum_quantity"], item["packs"] = 1, 1
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "recupero-pagamento")

	customer := createVerifiedCustomer(t, shop, "payment-recovery@example.test", models.PrivateCustomer)
	browser := shop.ActingAs(&customer)
	address, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": customer.ID, "label": "Casa", "shipping_country": "IT"})
	if err != nil {
		t.Fatal(err)
	}
	place := func() (int64, string) {
		t.Helper()
		browser.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 1}).AssertRedirect("/cart?country=IT")
		saveCheckoutForAddress(t, browser, address)
		preview := fmt.Sprintf("/checkout?address=%d&shipping=%d&payment=%d", address, shipping, payment)
		token := browser.Get(preview).Prop[string]("reviewToken")
		confirmation := browser.WithoutRedirects().PostJSON("/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
		location, err := url.Parse(confirmation.Header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		return browser.Get(location.Path).Prop[int64]("order.id"), location.Path
	}
	orderID, customerPath := place()
	orderPath := fmt.Sprintf("/admin/orders/%d", orderID)
	attemptID := admin.Get(orderPath).AssertProp("paymentAttempt.recoverable", false).Prop[int64]("paymentAttempt.id")
	path := fmt.Sprintf("%s/attempts/%d/session", orderPath, attemptID)
	post := func(session string, revision int64) map[string]any {
		return map[string]any{"session_id": session, "status_revision": revision}
	}

	admin.NewBrowser().Post(path, url.Values{}).AssertRedirect("/admin/login")
	admin.PostJSON(path, post("cs_test_1", 0)).AssertUnprocessable().AssertJSONPath("errors.session_id.0", "Il tentativo non può più essere recuperato.")
	gateway.loseCreateResponse = true
	browser.PostJSON(customerPath+"/payment", nil).AssertUnprocessable()
	admin.Get(orderPath).AssertProp("paymentAttempt.recoverable", true).AssertProp("paymentAttempt.session_id", nil)
	session := gateway.sessions["cs_test_1"]
	session.State, session.Intent = paymentgateways.Paid, "pi_recovered"
	gateway.sessions[session.ID] = session

	admin.PostJSON(path, post("https://checkout.stripe.com", 0)).AssertUnprocessable().
		AssertJSONPath("errors.session_id.0", "Inserisci l’identificativo della sessione di pagamento.")
	admin.PostJSON(path, post(session.ID, 10)).AssertUnprocessable().
		AssertJSONPath("errors.status_revision.0", "Lo stato dell’ordine è cambiato. Ricarica la pagina e riprova.")
	otherOrder, _ := place()
	admin.PostJSON(fmt.Sprintf("/admin/orders/%d/attempts/%d/session", otherOrder, attemptID), post(session.ID, 0)).AssertNotFound()

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura pagamenti", "permissions": []string{"orders.read"}}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Lettura pagamenti")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	limited := admin.NewBrowser().ActingAs(&reader)
	limited.Get(orderPath).AssertProp("paymentAttempt", nil)
	limited.PostJSON(path, post(session.ID, 0)).AssertForbidden()
	admin.PutJSON(fmt.Sprintf("/admin/settings/roles/%d", role), map[string]any{"revision": 0, "name": "Lettura pagamenti", "permissions": []string{"payments.read"}}).AssertRedirect("/admin/settings/roles")
	limited = admin.NewBrowser()
	limited.Post("/admin/login", credentials(reader.Email, "password")).AssertRedirect("/admin")
	limited.Get(orderPath).AssertProp("paymentAttempt.id", attemptID)
	limited.PostJSON(path, post(session.ID, 0)).AssertForbidden()

	attempt := checkout.PaymentAttempts.WhereEq("id", attemptID)
	if _, err := attempt.Update(admin.Context(), db.Values{"lease_token": "fixture-live", "lease_until": date.Now(admin.Context()).Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(path, post(session.ID, 0)).AssertUnprocessable().
		AssertJSONPath("errors.session_id.0", "È in corso una verifica del provider. Riprova tra poco.")
	if _, err := attempt.Update(admin.Context(), db.Values{"lease_token": nil, "lease_until": nil}); err != nil {
		t.Fatal(err)
	}

	form := url.Values{"session_id": {session.ID}, "status_revision": {"0"}, "native_form": {fmt.Sprintf("recovery:%d", orderID)}}
	for _, invalid := range []paymentgateways.Session{
		{ID: session.ID, Reference: "other-reference", Currency: session.Currency, Cents: session.Cents, State: session.State, Intent: session.Intent},
		{ID: session.ID, Reference: session.Reference, Currency: "USD", Cents: session.Cents, State: session.State, Intent: session.Intent},
		{ID: session.ID, Reference: session.Reference, Currency: session.Currency, Cents: session.Cents + 1, State: session.State, Intent: session.Intent},
	} {
		gateway.sessions[session.ID] = invalid
		admin.From(orderPath).WithoutRedirects().Post(path, form).AssertRedirect(orderPath)
		admin.Get(orderPath).AssertProp("orderForms.failed", "recovery").AssertProp("orderForms.input.session_id", session.ID).
			AssertProp("orderForms.errors.session_id", "La sessione non corrisponde al tentativo di pagamento.").
			AssertProp("paymentAttempt.session_id", nil).AssertProp("order.payment_status", "pending")
	}
	gateway.sessions[session.ID] = session
	admin.From(orderPath).Post(path, form).AssertRedirect(orderPath)
	admin.From(orderPath).Post(path, form).AssertRedirect(orderPath)
	admin.Get(orderPath).AssertProp("order.payment_status", "paid").AssertProp("paymentAttempt.session_id", session.ID).
		AssertProp("paymentAttempt.transaction_id", session.Intent).AssertProp("paymentAttempt.recoverable", false)
	admin.PostJSON(path, post("cs_test_other", 1)).AssertUnprocessable().
		AssertJSONPath("errors.session_id.0", "Il tentativo è già collegato a un’altra sessione.")
	browser.Get(customerPath).AssertProp("onlinePayment.state", "paid").AssertPropMissing("paymentAttempt").
		AssertPropMissing("onlinePayment.session_id").AssertPropMissing("onlinePayment.intent_id")
	shop.AssertDatabaseCount("shop_order_events", 1)
	shop.AssertDatabaseHas("shop_order_receipts", db.Values{"order_id": orderID, "kind": checkout.ReceiptKind})
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 1})
	admin.AssertDatabaseHas("operation_events", db.Values{"area": "orders", "resource": "shop_payment_attempts", "resource_key": fmt.Sprint(orderID),
		"action": "UPDATE", "administrator_id": operator.ID})
	if gateway.creates != 1 {
		t.Fatalf("il recupero ha creato %d sessioni, attesa solo la sessione originale", gateway.creates)
	}
}
