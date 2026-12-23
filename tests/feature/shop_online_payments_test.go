package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/paymentgateways"
	"app/support/paymentgateways/stripe"
	"app/tests"
)

func TestOnlineCheckoutReconcilesVerifiedPaymentsAndReleasesExpiredStock(t *testing.T) {
	for _, currency := range []string{"EUR", "GBP"} {
		t.Run(currency, func(t *testing.T) {
			testOnlineCheckout(t, currency, tests.New(t))
		})
	}
}

func TestOnlineLostCommit(t *testing.T) {
	for name, query := range map[string]string{
		"webhook":       "insert into shop_payment_events",
		"refund":        "insert into shop_payment_refunds",
		"settlement":    "update shop_payment_attempts set failures",
		"refund_result": "update shop_payment_refunds set failures",
		"cancel":        "update shop_payment_attempts set cancel_admin_id",
	} {
		t.Run(name, func(t *testing.T) { testOnlineCheckout(t, "EUR", commercialShop(t, query)) })
	}
}
func testOnlineCheckout(t *testing.T, currency string, shop *laraveltest.Client) {
	t.Helper()
	admin := tests.AdminOnSharedDatabase(t, shop)
	emails := mailtest.New(shop)
	operator := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&operator)
	if currency != "EUR" {
		const taxes = "/admin/catalog/taxes"
		admin.PutJSON(taxes+"/settings", withFiscalRevision(t, admin, map[string]any{
			"country": "IT", "price_mode": "inclusive", "expected_currency": "EUR", "currency": currency,
		})).AssertRedirect(taxes)
	}
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "order_receipt_enabled": true})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Ritiro IT", "kind": "pickup", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)
	paymentID := catalogID(t, admin, "shop_checkout_methods", "provider_id", "stripe")
	paymentPath := fmt.Sprintf("%s/%d", methods, paymentID)
	method := map[string]any{"name": "Carta", "kind": "online_checkout", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0"}
	admin.PutJSON(paymentPath, withMethodRevisions(t, admin, method)).AssertUnprocessable()
	gateway := &onlineGateway{sessions: map[string]paymentgateways.Session{}, refunds: map[string]paymentgateways.Refund{}}
	services.From(admin.Context()).PaymentGateways["stripe"] = gateway
	services.From(shop.Context()).PaymentGateways["stripe"] = gateway
	admin.PutJSON(paymentPath, withMethodRevisions(t, admin, method)).AssertRedirect(methods)
	if currency == "GBP" {
		gateway.onlyCurrency = "EUR"
		coverage, err := checkout.ConfiguredCoverage(shop.Context())
		if err != nil || len(coverage.WithoutPayment) != 1 || coverage.WithoutPayment[0] != "IT" {
			t.Fatalf("copertura con modulo ancora limitato all’EUR: %+v, %v", coverage, err)
		}
		gateway.onlyCurrency = ""
	}
	shippingID := catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro IT")
	variant := catalogProductData("prodotto-online", "PAY-CARD")
	variant["status"], variant["price"], variant["stock"] = "published", "12,20", 6
	variant["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, variant).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "prodotto-online")
	customer := createVerifiedCustomer(t, shop, "payment-online@example.test", models.PrivateCustomer)
	browser := shop.ActingAs(&customer)
	address, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": customer.ID, "label": "Casa", "shipping_country": "IT"})
	if err != nil {
		t.Fatal(err)
	}
	preview := fmt.Sprintf("/checkout?address=%d&shipping=%d&payment=%d", address, shippingID, paymentID)
	checkMinimum := currency == "GBP"
	place := func() (int64, string) {
		t.Helper()
		browser.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/cart?country=IT")
		saveCheckoutForAddress(t, browser, address)
		if checkMinimum {
			products := db.Table("catalog_products").WhereEq("id", product)
			if _, err := products.Update(shop.Context(), db.Values{"price_cents": 14}); err != nil {
				t.Fatal(err)
			}
			browser.Get(preview).AssertProp("quote.currency", currency).AssertProp("quote.payment", []any{}).AssertProp("quote.totals", nil)
			if _, err := products.Update(shop.Context(), db.Values{"price_cents": 1220}); err != nil {
				t.Fatal(err)
			}
			checkMinimum = false
		}
		token := browser.Get(preview).AssertProp("quote.payment.0.provider_id", "stripe").
			AssertProp("quote.currency", currency).Prop[string]("reviewToken")
		first := browser.WithoutRedirects().PostJSON("/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
		location, err := url.Parse(first.Header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		path := location.Path
		browser.PostJSON("/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertRedirect(path)
		if !strings.HasPrefix(path, "/account/orders/ORD-") {
			t.Fatalf("destinazione %q: atteso il riferimento ordine", path)
		}
		id := browser.Get(path).AssertProp("order.snapshot.currency", currency).Prop[int64]("order.id")
		return id, path
	}
	const webhook = "/api/payments/stripe/webhook"
	postEvent := func(id string, session paymentgateways.Session) {
		t.Helper()
		shop.WithHeader("Stripe-Signature", "fixture-signed").PostJSON(webhook,
			paymentgateways.Event{ID: id, SessionID: session.ID, Reference: session.Reference}).AssertNoContent()
		if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
			t.Fatal(err)
		}
	}
	id, path := place()
	firstPaidID, firstPaidPath := id, path
	statusPath := path + "/payment-status"
	legacyPath := fmt.Sprintf("/account/orders/%d", id)
	browser.Get(legacyPath).AssertProp("order.id", id)
	browser.GetJSON(legacyPath+"/payment-status").AssertJSONPath("attempt", "creating")
	browser.GetJSON(statusPath).AssertOK().AssertHeader("Cache-Control", "no-store").
		AssertHeader("X-Robots-Tag", "noindex, nofollow").
		AssertJSONPath("attempt", "creating").AssertJSONPath("refund", "").AssertJSONPath("cancellation", false)
	if gateway.creates != 0 {
		t.Fatal("la lettura dello stato ha aperto una sessione presso il provider")
	}
	shop.NewBrowser().GetJSON(statusPath).AssertStatus(401)
	browser.Get(path).AssertProp("onlinePayment.state", "creating").AssertPropMissing("onlinePayment.reference")
	shop.AssertDatabaseCount("shop_payment_attempts", 1)
	shop.AssertDatabaseHas("shop_payment_attempts", db.Values{"order_id": id, "currency": currency, "amount_cents": 2440})
	shop.AssertDatabaseCount("shop_order_receipts", 0)
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 4})
	other := createVerifiedCustomer(t, shop, "other-online@example.test", models.PrivateCustomer)
	shop.NewBrowser().ActingAs(&other).PostJSON(path+"/payment", nil).AssertNotFound()
	shop.NewBrowser().ActingAs(&other).GetJSON(statusPath).AssertNotFound()
	adminPath := fmt.Sprintf("/admin/orders/%d", id)
	for _, action := range []string{"payment", "shipment", "cancel"} {
		admin.PostJSON(adminPath+"/events", map[string]any{"action": action, "reason": "Verifica", "confirm": true}).AssertUnprocessable()
	}
	gateway.loseCreateResponse = true
	browser.PostJSON(path+"/payment", nil).AssertUnprocessable()
	firstCharge := gateway.charge
	gateway.localized = true
	browser.Get(path).AssertProp("onlinePayment.state", "creating")
	browser.Travel(2 * time.Minute)
	browser.WithoutRedirects().Post(path+"/payment", url.Values{"refresh": {"false"}}).
		AssertStatus(302).AssertHeader("Location", "https://checkout.stripe.com/c/pay/cs_test_1")
	browser.Post(legacyPath+"/payment", url.Values{"refresh": {"true"}}).AssertRedirect(path)
	browser.WithHeader("X-Inertia", "true").WithoutRedirects().PostJSON(path+"/payment", nil).
		AssertStatus(409).AssertHeader("X-Inertia-Location", "https://checkout.stripe.com/c/pay/cs_test_1")
	if gateway.creates != 1 || gateway.charge.Cents != 2440 || gateway.charge.Currency != currency || !strings.HasSuffix(gateway.charge.ReturnURL, path) {
		t.Fatal("attesa una sola sessione con il totale e il ritorno dell’ordine")
	}
	if firstCharge.Locale != "" || gateway.charge != firstCharge {
		t.Fatal("la nuova capacità del modulo non deve cambiare i parametri di un tentativo esistente")
	}
	session := gateway.sessions["cs_test_1"]
	session.State, session.Intent = paymentgateways.Paid, "pi_1"
	gateway.sessions[session.ID] = session
	shop.PostJSON(webhook, paymentgateways.Event{ID: "bad", SessionID: session.ID, Reference: session.Reference}).AssertStatus(400)
	browser.Get(path).AssertProp("order.payment_status", "pending")
	const identity = "/admin/content/identity"
	admin.PutJSON(identity, map[string]any{"revision": 0, "maintenance_enabled": true}).AssertRedirect(identity)
	browser.Get(path).AssertStatus(503)
	postEvent("event_paid", session)
	postEvent("event_paid", session)
	postEvent("event_late", session)
	admin.PutJSON(identity, map[string]any{"revision": 1, "maintenance_enabled": false}).AssertRedirect(identity)
	browser.Get(path).AssertProp("order.payment_status", "paid").AssertProp("onlinePayment.state", "paid").
		AssertProp("order.display_status.role", "preparing")
	browser.GetJSON(statusPath).AssertOK().AssertJSONPath("attempt", "paid").
		AssertDontSee("cs_test_1").AssertDontSee("pi_1").AssertDontSee("payment-online@example.test")
	shop.AssertDatabaseCount("shop_payment_events", 2)
	shop.AssertDatabaseCount("shop_order_receipts", 1)
	audit := db.Table("operation_events").WhereEq("resource", "shop_payment_attempts").WhereEq("resource_key", fmt.Sprint(id))
	beforeAudit, err := audit.Count(shop.Context())
	if err != nil {
		t.Fatal(err)
	}
	admin.Post(adminPath+"/payment/reconcile", url.Values{}).AssertRedirect(adminPath)
	if gateway.refundChecks["pi_1"] != 1 || gateway.refundCreates != 0 {
		t.Fatal("la verifica manuale di un pagamento incassato deve soltanto leggere lo storico")
	}
	shop.AssertDatabaseCount("shop_payment_refunds", 0)
	if count, err := audit.Count(shop.Context()); err != nil || count != beforeAudit {
		t.Fatalf("una lettura senza variazioni non deve aggiungere eventi al registro: %d → %d, errore: %v", beforeAudit, count, err)
	}
	if err := checkout.SendReceipts(shop.Context()); err != nil {
		t.Fatal(err)
	}
	if count := len(emails.Sent[mails.OrderReceipt]()); count != 1 {
		t.Fatalf("atteso un solo riepilogo, ricevuti %d", count)
	}

	id, path = place()
	browser.WithoutRedirects().PostJSON(path+"/payment", nil).AssertStatus(302)
	expired := gateway.sessions["cs_test_2"]
	expired.State = paymentgateways.Expired
	gateway.sessions[expired.ID] = expired
	postEvent("event_expired", expired)
	postEvent("event_expired", expired)
	browser.Get(path).AssertProp("order.status", "cancelled").AssertProp("onlinePayment.state", "expired")
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 4})
	shop.AssertDatabaseMissing("shop_order_receipts", db.Values{"order_id": id})

	id, path = place()
	browser.WithoutRedirects().PostJSON(path+"/payment", nil).AssertStatus(302)
	mismatch := gateway.sessions["cs_test_3"]
	if currency == "EUR" {
		mismatch.Cents++
	} else {
		mismatch.Currency = "USD"
	}
	mismatch.State, mismatch.Intent = paymentgateways.Paid, "pi_3"
	gateway.sessions[mismatch.ID] = mismatch
	postEvent("event_wrong_amount", mismatch)
	browser.Get(path).AssertProp("order.payment_status", "pending").AssertProp("onlinePayment.state", "review")
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 2})
	corrected := mismatch
	corrected.Cents, corrected.Currency = 2440, currency
	gateway.sessions[corrected.ID] = corrected
	adminPath = fmt.Sprintf("/admin/orders/%d", id)
	admin.Post(adminPath+"/payment/reconcile", url.Values{}).AssertRedirect(adminPath)
	browser.Get(path).AssertProp("order.payment_status", "paid").AssertProp("onlinePayment.state", "paid")
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "order_receipt_enabled": true,
		"order_refund_notice_enabled": true, "order_cancel_notice_enabled": true})).AssertRedirect(methods)
	admin.Get(methods).AssertProp("checkoutSettings.order_refund_notice_enabled", true).AssertProp("checkoutSettings.order_cancel_notice_enabled", true)

	admin.PostJSON(adminPath+"/payment/refund", map[string]any{"reason": "Reso prima della spedizione", "confirm": true, "status_revision": 0}).AssertUnprocessable()
	request := map[string]any{"reason": "Reso prima della spedizione", "confirm": true, "status_revision": 1}
	services.From(admin.Context()).PaymentGateways["stripe"] = replacementAccount{gateway}
	archive := fmt.Sprintf("/admin/orders?reference=%d", id)
	admin.Get(archive).AssertProp("orders.data.0.can_refund", false)
	admin.Get(adminPath).AssertProp("canRefund", false).AssertProp("refundIssue", "original-account")
	admin.PostJSON(adminPath+"/payment/refund", request).AssertUnprocessable()
	shop.AssertDatabaseCount("shop_payment_refunds", 0)
	services.From(admin.Context()).PaymentGateways["stripe"] = gateway
	admin.Get(adminPath).AssertProp("canRefund", true)
	admin.Get(archive).AssertProp("orders.data.0.can_refund", true)
	admin.Post(adminPath+"/payment/refund", url.Values{
		"reason": {"Reso prima della spedizione"}, "confirm": {"true"}, "status_revision": {"1"},
	}).AssertRedirect(adminPath)
	admin.PostJSON(adminPath+"/payment/refund", request).AssertRedirect(adminPath)
	admin.Get(archive).AssertProp("orders.data.0.refund_hold", true).AssertProp("orders.data.0.can_refund", false)
	admin.PostJSON(adminPath+"/events", map[string]any{"action": "shipment", "confirm": true, "commercial_revision": 0, "status_revision": 1,
		"tracking_revision": 0, "tracking_carrier": "Corriere demo", "request_key": "11111111111111111111111111111111"}).
		AssertUnprocessable().AssertJSONPath("errors.action.0", "Attendi l’esito del rimborso prima di spedire.")
	gateway.beforeHistory = func() {
		if _, err := db.Table("shop_payment_refunds").WhereEq("intent_id", "pi_3").Update(shop.Context(), db.Values{"lease_token": "replacement"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
		t.Fatal(err)
	}
	if gateway.refundCreates != 0 {
		t.Fatal("il worker precedente ha chiamato il provider dopo aver perso la prenotazione")
	}
	shop.AssertDatabaseHas("shop_payment_refunds", db.Values{"intent_id": "pi_3", "lease_token": "replacement"})
	if _, err := db.Table("shop_payment_refunds").WhereEq("intent_id", "pi_3").Update(shop.Context(), db.Values{"lease_until": time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
		t.Fatal(err)
	}
	browser.Get(path).AssertProp("onlineRefund.state", "pending").AssertProp("order.payment_status", "paid")
	shop.AssertDatabaseMissing("shop_order_receipts", db.Values{"order_id": id, "kind": checkout.StatusRefunded})
	if err := checkout.SendReceipts(shop.Context()); err != nil {
		t.Fatal(err)
	}
	if len(emails.Sent[mails.OrderReceipt]()) != 1 || len(emails.Sent[mails.OrderOutcome]()) != 0 {
		t.Fatal("il riepilogo resta sospeso finché il rimborso è pendente")
	}
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 2})
	refundEvent := func(id, intent string) {
		t.Helper()
		shop.WithHeader("Stripe-Signature", "fixture-signed").PostJSON(webhook, paymentgateways.Event{ID: id, IntentID: intent}).AssertNoContent()
		if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
			t.Fatal(err)
		}
	}
	rejected := gateway.refunds["re_fixture1"]
	rejected.State = paymentgateways.RefundFailed
	gateway.refunds[rejected.ID] = rejected
	refundEvent("refund_failed", "pi_3")
	browser.Get(path).AssertProp("onlineRefund.state", "failed").AssertProp("order.payment_status", "paid")
	refundEvent("refund_failed_update", "pi_3")
	browser.Get(path).AssertProp("onlineRefund.state", "failed").AssertProp("order.payment_status", "paid")
	if gateway.refundCreates != 1 {
		t.Fatal("una notifica tardiva non deve inviare di nuovo un rimborso fallito")
	}
	confirmed := rejected
	confirmed.ID, confirmed.State = "re_external_after_failure", paymentgateways.RefundSucceeded
	gateway.refunds[confirmed.ID] = confirmed
	refundEvent("refund_succeeded", "pi_3")
	refundEvent("refund_succeeded", "pi_3")
	if gateway.refundCreates != 1 {
		t.Fatal("il rimborso deve essere richiesto una sola volta")
	}
	browser.Get(path).AssertProp("onlineRefund.state", "succeeded").AssertProp("order.payment_status", "refunded").
		AssertProp("order.display_status.role", "refunded").AssertProp("order.status", "cancelled")
	admin.Get(adminPath).AssertProp("stockMovements.total", 2).AssertProp("stockMovements.data.0.source", "refund").
		AssertProp("stockMovements.data.0.stock_after", 4)
	shop.AssertDatabaseHas("shop_order_receipts", db.Values{"order_id": id, "kind": checkout.StatusRefunded, "sent_at": nil})
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 4})

	cancel := map[string]any{"reason": "Ordine duplicato", "confirm": true, "status_revision": 0}
	id, path = place()
	adminPath = fmt.Sprintf("/admin/orders/%d", id)
	admin.Post(adminPath+"/payment/cancel", url.Values{
		"reason": {"Ordine duplicato"}, "confirm": {"true"}, "status_revision": {"0"},
	}).AssertRedirect(adminPath)
	browser.Get(path).AssertProp("order.status", "cancelled")
	shop.AssertDatabaseHas("shop_order_receipts", db.Values{"order_id": id, "kind": checkout.StatusCancelled, "sent_at": nil})
	if gateway.creates != 3 || gateway.expires != 0 {
		t.Fatal("una sessione mai avviata non richiede chiamate a Stripe")
	}
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 4})

	id, path = place()
	adminPath = fmt.Sprintf("/admin/orders/%d", id)
	browser.WithoutRedirects().PostJSON(path+"/payment", nil).AssertStatus(302)
	admin.PostJSON(adminPath+"/payment/cancel", cancel).AssertRedirect(adminPath)
	admin.PostJSON(adminPath+"/payment/cancel", cancel).AssertRedirect(adminPath)
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 2})
	gateway.beforeInspect = func() {
		if _, err := db.Table("shop_payment_attempts").WhereEq("order_id", id).Update(shop.Context(), db.Values{"lease_token": "replacement"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
		t.Fatal(err)
	}
	if gateway.expires != 0 {
		t.Fatal("il worker precedente ha chiamato il provider dopo aver perso la prenotazione")
	}
	shop.AssertDatabaseHas("shop_payment_attempts", db.Values{"order_id": id, "lease_token": "replacement"})
	if _, err := db.Table("shop_payment_attempts").WhereEq("order_id", id).Update(shop.Context(), db.Values{"lease_until": time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
		t.Fatal(err)
	}
	if gateway.expires != 1 {
		t.Fatal("la sessione aperta va chiusa una sola volta")
	}
	browser.Get(path).AssertProp("order.status", "cancelled").AssertProp("onlinePayment.state", "expired")
	admin.Get(adminPath).AssertProp("stockMovements.total", 2).AssertProp("stockMovements.data.0.source", "expiry")
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 4})

	id, path = place()
	adminPath = fmt.Sprintf("/admin/orders/%d", id)
	browser.WithoutRedirects().PostJSON(path+"/payment", nil).AssertStatus(302)
	admin.PostJSON(adminPath+"/payment/cancel", cancel).AssertRedirect(adminPath)
	paidDuringCancel := gateway.sessions["cs_test_5"]
	paidDuringCancel.State, paidDuringCancel.Intent = paymentgateways.Paid, "pi_5"
	gateway.sessions[paidDuringCancel.ID] = paidDuringCancel
	if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(adminPath).AssertProp("paymentIssue", "paid-before-expiry").AssertProp("order.payment_status", "paid")
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 2})
	gateway.refunds["re_partial"] = paymentgateways.Refund{ID: "re_partial", IntentID: "pi_5", State: paymentgateways.RefundSucceeded, Cents: 500, Currency: currency}
	admin.Post(adminPath+"/payment/reconcile", url.Values{}).AssertRedirect(adminPath)
	admin.Get(adminPath).AssertProp("refundIssue", "partial-or-ambiguous-refund").AssertProp("order.payment_status", "paid")
	admin.PostJSON(adminPath+"/payment/refund", request).AssertUnprocessable().
		AssertJSONPath("errors.reason.0", "Verifica il rimborso già rilevato prima di richiederne uno nuovo.")
	admin.PostJSON(adminPath+"/events", map[string]any{"action": "shipment", "confirm": true, "commercial_revision": 0, "status_revision": 1,
		"tracking_revision": 0, "tracking_carrier": "Corriere demo", "request_key": "33333333333333333333333333333333"}).
		AssertUnprocessable().AssertJSONPath("errors.action.0", "Attendi l’esito del rimborso prima di spedire.")
	if gateway.refundCreates != 1 {
		t.Fatal("un rimborso parziale esterno richiede verifica")
	}

	firstAdminPath := fmt.Sprintf("/admin/orders/%d", firstPaidID)
	admin.PostJSON(firstAdminPath+"/events", map[string]any{"action": "shipment", "confirm": true, "tracking": "DEMO",
		"tracking_carrier": "Corriere demo", "commercial_revision": 0, "status_revision": 1, "tracking_revision": 0,
		"request_key": "22222222222222222222222222222222"}).AssertRedirect(firstAdminPath)
	admin.PostJSON(firstAdminPath+"/payment/refund", request).AssertUnprocessable()
	gateway.refunds["re_external"] = paymentgateways.Refund{ID: "re_external", IntentID: "pi_1", State: paymentgateways.RefundSucceeded, Cents: 2440, Currency: currency}
	if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
		t.Fatal(err)
	}
	browser.Get(firstPaidPath).AssertProp("order.payment_status", "paid")
	if gateway.refundChecks["pi_1"] != 1 {
		t.Fatal("il controllo automatico non deve anticipare la verifica giornaliera")
	}
	browser.Travel(25 * time.Hour)
	gateway.failRefundCheck = "pi_1"
	if err := checkout.RunOnlinePayments(shop.Context()); err == nil {
		t.Fatal("il mancato accesso al provider deve risultare nel controllo automatico")
	}
	browser.Get(firstPaidPath).AssertProp("order.payment_status", "paid").AssertProp("onlineRefund", nil)
	if err := checkout.RunOnlinePayments(shop.Context()); err != nil || gateway.refundChecks["pi_1"] != 2 {
		t.Fatalf("un errore temporaneo deve rinviare la prossima verifica: %v", err)
	}
	browser.Travel(time.Minute)
	for range 2 {
		if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if gateway.refundChecks["pi_1"] != 3 || gateway.refundCreates != 1 {
		t.Fatal("un rimborso già eseguito dal provider deve essere riconciliato una sola volta")
	}
	browser.Get(firstPaidPath).AssertProp("order.payment_status", "refunded").AssertProp("order.status", "placed").
		AssertProp("order.fulfillment_status", "shipped")
	admin.Get(firstAdminPath).AssertProp("stockMovements.total", 1).AssertProp("stockMovements.data.0.kind", "debit")
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 2})
	for range 2 {
		if err := checkout.SendReceipts(shop.Context()); err != nil {
			t.Fatal(err)
		}
	}
	notices := emails.Sent[mails.OrderOutcome]()
	if len(notices) != 4 {
		t.Fatalf("attesi due avvisi di annullamento e due di rimborso, ricevuti %d", len(notices))
	}
	refundedOrders := map[int64]bool{}
	for _, entry := range notices {
		if !entry.Email.HasTo(customer.Email) {
			t.Fatal("avviso inviato a un destinatario diverso dal cliente")
		}
		if entry.Mailable.Refunded {
			if refundedOrders[entry.Mailable.OrderID] || entry.Mailable.GrossCents != 2440 {
				t.Fatal("avviso di rimborso duplicato o con importo errato")
			}
			if entry.Mailable.Summary == nil || len(entry.Mailable.Summary.Items) != 1 ||
				entry.Mailable.ShipmentRecorded != (entry.Mailable.OrderID == firstPaidID) {
				t.Fatal("l’avviso di rimborso deve riportare gli articoli e distinguere gli ordini già spediti")
			}
			refundedOrders[entry.Mailable.OrderID] = true
		}
	}
	if len(refundedOrders) != 2 || !refundedOrders[firstPaidID] {
		t.Fatal("manca l’avviso di rimborso per un ordine")
	}
}

type onlineGateway struct {
	beforeInspect      func()
	beforeHistory      func()
	sessions           map[string]paymentgateways.Session
	charge             paymentgateways.Charge
	creates            int
	loseCreateResponse bool
	refunds            map[string]paymentgateways.Refund
	expires            int
	refundCreates      int
	refundChecks       map[string]int
	failRefundCheck    string
	onlyCurrency       string
	localized          bool
}

type replacementAccount struct{ *onlineGateway }

func (replacementAccount) Scope() string { return "acct_other:test" }

func (*onlineGateway) Scope() string { return "acct_fixture:test" }

func (*onlineGateway) AllowsReturnURL(value string) bool { return strings.HasPrefix(value, "http") }

var stripeTestLimits = stripe.AmountLimits()

func (g *onlineGateway) SupportsCurrency(currency string) bool {
	return (g.onlyCurrency == "" || currency == g.onlyCurrency) && stripeTestLimits[currency].Valid()
}

func (g *onlineGateway) SupportsCheckoutLocale() bool { return g.localized }

func (g *onlineGateway) Allows(currency string, cents int64) bool {
	return g.SupportsCurrency(currency) && stripeTestLimits[currency].Allows(cents)
}

func (g *onlineGateway) Create(_ context.Context, charge paymentgateways.Charge) (paymentgateways.Session, error) {
	g.charge = charge
	for _, current := range g.sessions {
		if current.Reference == charge.Reference {
			return current, nil
		}
	}
	g.creates++
	id := fmt.Sprintf("cs_test_%d", g.creates)
	session := paymentgateways.Session{ID: id, Reference: charge.Reference, Currency: charge.Currency,
		Cents: charge.Cents, State: paymentgateways.Open, URL: "https://checkout.stripe.com/c/pay/" + id}
	g.sessions[id] = session
	if g.loseCreateResponse {
		g.loseCreateResponse = false
		return paymentgateways.Session{}, errors.New("simulated Stripe timeout after opening the session")
	}
	return session, nil
}

func (g *onlineGateway) Inspect(_ context.Context, id string) (paymentgateways.Session, error) {
	if hook := g.beforeInspect; hook != nil {
		g.beforeInspect = nil
		hook()
	}
	session, ok := g.sessions[id]
	if !ok {
		return session, errors.New("unknown session in test")
	}
	return session, nil
}

func (g *onlineGateway) Expire(ctx context.Context, id, _ string) (paymentgateways.Session, error) {
	item, err := g.Inspect(ctx, id)
	if err == nil && item.State == paymentgateways.Open {
		g.expires++
		item.State = paymentgateways.Expired
		g.sessions[id] = item
	}
	return item, err
}

func (g *onlineGateway) CreateRefund(_ context.Context, intent string, cents int64, _, _ string) (paymentgateways.Refund, error) {
	for _, session := range g.sessions {
		if session.Intent == intent {
			g.refundCreates++
			id := fmt.Sprintf("re_fixture%d", g.refundCreates)
			refund := paymentgateways.Refund{ID: id, IntentID: intent, Currency: session.Currency, Cents: cents, State: paymentgateways.RefundPending}
			g.refunds[id] = refund
			return refund, nil
		}
	}
	return paymentgateways.Refund{}, errors.New("unknown payment intent in test")
}

func (g *onlineGateway) InspectRefund(_ context.Context, id string) (paymentgateways.Refund, error) {
	refund, ok := g.refunds[id]
	if !ok {
		return refund, errors.New("unknown refund in test")
	}
	return refund, nil
}

func (g *onlineGateway) ListRefunds(_ context.Context, intent string) (paymentgateways.RefundList, error) {
	if hook := g.beforeHistory; hook != nil {
		g.beforeHistory = nil
		hook()
	}
	if g.refundChecks == nil {
		g.refundChecks = make(map[string]int)
	}
	g.refundChecks[intent]++
	if g.failRefundCheck == intent {
		g.failRefundCheck = ""
		return paymentgateways.RefundList{}, errors.New("simulated refund history outage")
	}
	var list paymentgateways.RefundList
	for _, refund := range g.refunds {
		if refund.IntentID == intent {
			list.Items = append(list.Items, refund)
		}
	}
	return list, nil
}

func (*onlineGateway) Event(body []byte, signature string, _ time.Time) (paymentgateways.Event, error) {
	var event paymentgateways.Event
	if signature != "fixture-signed" || json.Unmarshal(body, &event) != nil {
		return event, paymentgateways.ErrInvalidEvent
	}
	return event, nil
}
