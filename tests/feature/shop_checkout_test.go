package feature_test

import (
	"fmt"
	"go.laravel.com/webtest"
	neturl "net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/support/cart"
	"app/support/checkout"
	"app/tests"
)

func TestCheckoutQuotesAvailableMethodsAgainstCurrentCart(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": true})).AssertRedirect(methods)
	admin.Get(methods).AssertInertia("Admin/Checkout/Methods")
	item := catalogProductData("merce-checkout", "MERCE-CHECKOUT")
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	item["status"], item["price"], item["stock"], item["tax_class_id"] = "published", "12,20", 8, taxClass
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-checkout")
	shop.Get("/checkout").AssertRedirect("/cart")
	shop.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/cart?country=IT")
	shop.Get("/checkout").AssertProp("quote.issue", "Non ci sono metodi di consegna disponibili per questo paese.")
	shipping := map[string]any{"name": "Corriere IT", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "6,10", "threshold": "50", "countries": []string{"IT"}}
	admin.PostJSON(methods, withMethodRevisions(t, admin, shipping)).AssertUnprocessable()
	shipping["tax_class_id"] = taxClass
	admin.PostJSON(methods, withMethodRevisions(t, admin, shipping)).AssertRedirect(methods)
	payment := map[string]any{"name": "Contrassegno IT", "kind": "cash_on_delivery", "active": true, "fee_kind": "percent", "fee": "10", "threshold": "10", "tax_class_id": taxClass}
	admin.PostJSON(methods, withMethodRevisions(t, admin, payment)).AssertRedirect(methods)
	courierID := catalogID(t, admin, "shop_checkout_methods", "name", "Corriere IT")
	paymentID := catalogID(t, admin, "shop_checkout_methods", "name", "Contrassegno IT")
	admin.Get(methods).AssertProp("methods.0.countries.0", "IT")
	url := fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", courierID, paymentID)
	shop.Get(url).AssertInertia("Shop/Cart/Checkout").AssertProp("quote.cart.totals.gross", "2440").
		AssertProp("quote.shipping.0.fee.gross", "610").AssertProp("quote.payment.0.fee.gross", "305").
		AssertProp("quote.totals.net", "2750").AssertProp("quote.totals.tax", "605").AssertProp("quote.totals.gross", "3355")
	shipping["threshold"] = "20"
	admin.PutJSON(fmt.Sprintf("%s/%d", methods, courierID), withMethodRevisions(t, admin, shipping)).AssertRedirect(methods)
	shop.Get(url).AssertProp("quote.shipping.0.fee.gross", "0").AssertProp("quote.totals.gross", "2684")
	payment["threshold"] = "40"
	admin.PutJSON(fmt.Sprintf("%s/%d", methods, paymentID), withMethodRevisions(t, admin, payment)).AssertRedirect(methods)
	shop.Get(url).AssertProp("quote.issue", "Non ci sono metodi di pagamento disponibili per questo carrello.").AssertProp("quote.totals", nil)
}

func TestCheckoutOrderRechecksTotalAndCommitsOnlyOnce(t *testing.T) {
	t.Run("regular", func(t *testing.T) { checkCheckoutOrderRechecksTotalAndCommitsOnlyOnce(t, tests.New(t), false) })
	t.Run("lost_commit", func(t *testing.T) {
		checkCheckoutOrderRechecksTotalAndCommitsOnlyOnce(t, commercialShop(t, "insert into shop_orders "), false)
	})
	t.Run("stock_rollback", func(t *testing.T) {
		shop := commercialFixture(t, &lostReply{prefix: "commit-target", commitOn: "insert into shop_order_stock_movements", before: true})
		checkCheckoutOrderRechecksTotalAndCommitsOnlyOnce(t, shop, true)
	})
}

func checkCheckoutOrderRechecksTotalAndCommitsOnlyOnce(t *testing.T, shop *laraveltest.Client, rollback bool) {
	t.Helper()
	emails := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "order_receipt_enabled": true})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Consegna IT", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)
	bank := map[string]any{"name": "Bonifico", "kind": "bank_transfer", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0",
		"bank_beneficiary": "Negozio Demo", "bank_iban": "IT60X0542811101000000123456"}
	admin.PostJSON(methods, withMethodRevisions(t, admin, bank)).AssertRedirect(methods)
	const statuses = "/admin/settings/order-statuses"
	reviewStatus := map[string]any{"name_it": "Ordine in verifica", "name_en": "Order under review", "color": "#0369A1", "sort_order": 5}
	admin.NewBrowser().Get(statuses).AssertRedirect("/admin/login")
	admin.PostJSON(statuses, reviewStatus).AssertRedirect(statuses)
	admin.PostJSON(statuses, reviewStatus).AssertUnprocessable().AssertJSONPath("errors.name_it.0", "Esiste già uno stato con questo nome italiano.")
	statusID := catalogID(t, admin, "shop_order_statuses", "name_it", "Ordine in verifica")
	preparing := catalogID(t, admin, "shop_order_statuses", "role", "preparing")
	shipped := catalogID(t, admin, "shop_order_statuses", "role", "shipped")
	statusEditor := fmt.Sprintf("%s/%d", statuses, statusID)
	ship := catalogID(t, admin, "shop_checkout_methods", "name", "Consegna IT")
	pay := catalogID(t, admin, "shop_checkout_methods", "name", "Bonifico")
	input := catalogProductData("merce-ordine", "MERCE-ORDINE")
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	input["status"], input["price"], input["stock"], input["tax_class_id"] = "published", "12,20", 2, taxClass
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-ordine")
	customer := createVerifiedCustomer(t, shop, "order@example.test", models.PrivateCustomer)
	browser := shop.ActingAs(&customer)
	address, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": customer.ID, "label": "Casa", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_postal": "00100", "shipping_city": "Roma"})
	if err != nil {
		t.Fatal(err)
	}
	browser.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/cart?country=IT")
	saveCheckoutForAddress(t, browser, address)
	url := fmt.Sprintf("/checkout?address=%d&shipping=%d&payment=%d", address, ship, pay)
	getToken := func() string {
		token := browser.Get(url).AssertInertia("Shop/Cart/Checkout").Prop[string]("reviewToken")
		if token == "" {
			t.Fatal("manca il preventivo da confermare")
		}
		return token
	}
	token := getToken()
	method := fmt.Sprintf("%s/%d", methods, pay)
	if _, err := checkout.Methods.WhereEq("id", pay).Update(shop.Context(), db.Values{"bank_iban": "IT61X0542811101000000123456"}); err != nil {
		t.Fatal(err)
	}
	browser.Get(url).AssertProp("quote.payment", []any{}).AssertProp("quote.totals", nil)
	browser.PostJSON("/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	coverage, err := checkout.ConfiguredCoverage(shop.Context())
	if err != nil || len(coverage.WithoutPayment) != 1 || coverage.WithoutPayment[0] != "IT" {
		t.Fatalf("copertura con coordinate non valide: %+v, %v", coverage, err)
	}
	admin.Get("/admin/settings/payments").AssertProp("methods.0.id", pay).AssertProp("methods.0.bank_needs_setup", true)
	admin.PutJSON(method, withMethodRevisions(t, admin, bank)).AssertRedirect(methods)
	admin.Get("/admin/settings/payments").AssertProp("methods.0.bank_needs_setup", false)
	token = getToken()
	admin.PutJSON(fmt.Sprintf("%s/%d", methods, ship), withMethodRevisions(t, admin, map[string]any{
		"name": "Consegna IT", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "0",
		"threshold": "0", "countries": []string{"IT"}, "sort_order": 5,
	})).AssertRedirect(methods)
	browser.PostJSON("/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	shop.AssertDatabaseCount("shop_orders", 0)
	token = getToken()
	bank["initial_status_id"] = shipped
	admin.PutJSON(method, withMethodRevisions(t, admin, bank)).AssertUnprocessable()
	bank["initial_status_id"] = statusID
	bank["bank_beneficiary"], bank["bank_iban"], bank["bank_bic"] = "Negozio Demo", "IT61X0542811101000000123456", "bcit it mm"
	admin.PutJSON(method, withMethodRevisions(t, admin, bank)).AssertUnprocessable().AssertJSONPath("errors.bank_iban.0", "Inserisci un IBAN con formato e cifre di controllo validi.")
	bank["bank_iban"] = "it60 x054 2811 1010 0000 0123 456"
	admin.PutJSON(method, withMethodRevisions(t, admin, bank)).AssertRedirect(methods)
	browser.Get(url).AssertProp("quote.payment.0.bank.iban", "IT60X0542811101000000123456").AssertProp("quote.payment.0.bank.bic", "BCITITMM")
	admin.DeleteJSON(statusEditor, map[string]any{"confirm": true, "revision": 0}).AssertUnprocessable()
	browser.PostJSON("/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	token = getToken()
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(shop.Context(), db.Values{"price_cents": 1830}); err != nil {
		t.Fatal(err)
	}
	browser.PostJSON("/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	browser.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 2})
	token = getToken()
	payload := map[string]any{"review_token": token, "confirm": true}
	if rollback {
		browser.PostJSON("/checkout/orders", payload).AssertStatus(500)
		shop.AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("shop_order_stock_movements", 0).
			AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 2}).
			AssertDatabaseHas("shop_cart_items", db.Values{"product_id": product, "quantity": 2})
	}
	browser.WithoutRedirects().PostJSON("/checkout/orders", payload).AssertStatus(302)
	id := catalogID(t, browser, "shop_orders", "customer_id", customer.ID)
	orderURL := "/account/orders/" + orderReference(t, shop, id)
	browser.PostJSON("/checkout/orders", payload).AssertRedirect(orderURL)
	shop.AssertDatabaseCount("shop_order_stock_movements", 1).AssertDatabaseHas("shop_order_stock_movements", db.Values{"order_id": id, "kind": "debit", "quantity": 2})
	browser.Get(orderURL).AssertInertia("Shop/Orders/Show").AssertProp("order.snapshot.totals.gross", "3660").AssertProp("order.snapshot.lines.0.basis_points", 2200).
		AssertProp("history.0.it", "Ordine in verifica").AssertPropMissing("history.0.comment").AssertPropMissing("history.0.admin_id").AssertProp("order.display_status.name_it", "Ordine in verifica").AssertProp("order.display_status.color", "#0369a1")
	bank["bank_beneficiary"] = "Nuovo beneficiario"
	admin.PutJSON(method, withMethodRevisions(t, admin, bank)).AssertRedirect(methods)
	browser.Get(orderURL).AssertProp("order.snapshot.payment.bank.beneficiary", "Negozio Demo").AssertProp("order.customer_payment", "bank").AssertPropMissing("order.customer_proof")
	browser.Get("/account").AssertProp("orderCounts.payment", 1)
	browser.Get("/account/orders?filter=payment").AssertProp("orders.total", 1)
	browser.Get("/account/orders?filter=proof").AssertProp("orders.total", 0)
	browser.Get("/account/orders").AssertProp("orders.data.0.display_status.id", statusID)
	browser.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 0})
	browser.Get("/cart").AssertProp("quote.lines", []any{})
	stranger := createVerifiedCustomer(t, shop, "stranger@example.test", models.PrivateCustomer)
	shop.NewBrowser().ActingAs(&stranger).Get(orderURL).AssertNotFound()
	admin.Get("/admin/orders").AssertInertia("Admin/Orders/Index").AssertProp("orders.data.0.customer_name", "Ada Rossi").
		AssertProp("orders.data.0.account_type", "registered")
	checkDocument(t, "account", browser.Get(orderURL+"/pdf").AssertDownload("order.pdf").Body)
	shop.NewBrowser().ActingAs(&stranger).Get(orderURL + "/pdf").AssertNotFound()
	browser.Get(orderURL + "/pdf?version=999").AssertStatus(409)
	adminOrder := fmt.Sprintf("/admin/orders/%d", id)
	upload := adminOrder + "/documents"
	dataDoc := neturl.Values{"revision": {"0"}, "kind": {"invoice"}}
	fileDoc := webtest.File{Field: "file", Name: "fattura.pdf", Content: []byte("%PDF-1.7\nFattura\n%%EOF")}
	admin.WithHeader("Accept", "application/json").Upload(upload, dataDoc, webtest.File{Field: "file", Name: "errore.pdf", Content: []byte("non pdf")}).AssertUnprocessable()
	admin.Upload(upload, dataDoc, fileDoc).AssertRedirect(adminOrder)
	internalID := admin.Get(adminOrder).Prop[int64]("documents.0.id")
	admin.Get(fmt.Sprintf("%s/%d", upload, internalID)).AssertDownload("fattura.pdf")
	browser.Get(fmt.Sprintf("%s/documents/%d", orderURL, internalID)).AssertNotFound()
	dataDoc.Set("shared", "1")
	dataDoc.Set("kind", "delivery")
	admin.Upload(upload, dataDoc, fileDoc).AssertRedirect(adminOrder)
	sharedID := browser.Get(orderURL).AssertPropMissing("documents.0.author").AssertPropMissing("documents.1").Prop[int64]("documents.0.id")
	sharedURL := fmt.Sprintf("%s/documents/%d", orderURL, sharedID)
	browser.Get(sharedURL).AssertDownload("fattura.pdf")
	shop.NewBrowser().ActingAs(&stranger).Get(sharedURL).AssertNotFound()
	admin.Delete(fmt.Sprintf("%s/%d", upload, sharedID)).AssertRedirect(adminOrder)
	browser.Get(sharedURL).AssertNotFound()
	lineID := admin.Get(adminOrder).AssertInertia("Admin/Orders/Show").AssertProp("order.status_revision", 0).
		AssertProp("stockMovements.total", 1).AssertProp("stockMovements.data.0.kind", "debit").
		AssertProp("stockMovements.data.0.quantity", 2).AssertProp("stockMovements.data.0.stock_after", 0).Prop[int64]("lineIds.0")
	admin.Get(adminOrder).AssertProp("stockMovements.data.0.line_id", lineID)
	admin.Get(fmt.Sprintf("/admin/orders?status_id=%d", statusID)).AssertProp("orders.total", 1)
	admin.PutJSON(adminOrder+"/status/current", map[string]any{"status_id": shipped, "commercial_revision": 0, "status_revision": 0}).AssertUnprocessable()
	admin.PutJSON(adminOrder+"/status/current", map[string]any{"status_id": preparing, "status_revision": 0, "commercial_revision": 1}).AssertUnprocessable().AssertInvalid("commercial_revision")
	change := map[string]any{"status_id": preparing, "commercial_revision": 0, "status_revision": 0, "comment": "Nota interna", "notify": true}
	admin.PutJSON(adminOrder+"/status/current", change).AssertUnprocessable()
	if _, err := checkout.OrderStatuses.WhereEq("id", preparing).Update(admin.Context(), db.Values{"notify": true, "body_it": "Test {ordine}"}); err != nil {
		t.Fatal(err)
	}
	admin.PutJSON(adminOrder+"/status/current", change).AssertRedirect(adminOrder)
	admin.AssertDatabaseHas("shop_order_status_history", db.Values{"status_id": preparing, "comment": "Nota interna", "notified": true})
	admin.AssertDatabaseHas("shop_order_receipts", db.Values{"kind": "status", "sequence": 1})
	if leaked, err := checkout.Receipts.WhereEq("kind", "status").WhereRaw("payload::text LIKE '%Nota interna%'").Exists(admin.Context()); err != nil || leaked {
		t.Fatalf("commento interno nella mail o verifica fallita: %v", err)
	}
	admin.PutJSON(adminOrder+"/status/current", map[string]any{"status_id": statusID, "commercial_revision": 0, "status_revision": 0}).AssertUnprocessable()
	browser.Get(orderURL).AssertPropMissing("history.0.comment").AssertPropMissing("history.0.admin_id").AssertProp("order.fulfillment_status", "preparing").AssertProp("order.payment_status", "pending")
	browser.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 0})
	reviewStatus["name_it"], reviewStatus["revision"] = "Pratica in verifica", 0
	admin.PutJSON(statusEditor, reviewStatus).AssertRedirect(statuses)
	admin.PutJSON(statusEditor, reviewStatus).AssertUnprocessable()
	cancellation := map[string]any{"action": "cancel", "commercial_revision": 0, "status_revision": 1, "reason": "Annullamento di prova", "confirm": true}
	delete(cancellation, "status_revision")
	admin.PostJSON(adminOrder+"/events", cancellation).AssertUnprocessable().AssertInvalid("status_revision")
	cancellation["status_revision"] = 1
	admin.PostJSON(adminOrder+"/events", cancellation).AssertRedirect(adminOrder)
	admin.PostJSON(adminOrder+"/events", cancellation).AssertRedirect(adminOrder)
	browser.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 2})
	browser.Get(orderURL).AssertProp("order.status", "cancelled")
	admin.Get(adminOrder).AssertProp("events.data.0.action", "cancel")
	admin.Get(adminOrder).AssertProp("stockMovements.total", 2).AssertProp("stockMovements.data.0.kind", "credit").
		AssertProp("stockMovements.data.0.source", "cancellation").AssertProp("stockMovements.data.0.stock_after", 2).
		AssertProp("stockMovements.data.0.line_id", lineID)
	admin.Get(adminOrder+"/status/history").AssertProp("history.total", 3).AssertProp("history.data.0.name_it", "Annullato").
		AssertProp("history.data.2.name_it", "Ordine in verifica")
	admin.DeleteJSON(statusEditor, map[string]any{"confirm": true, "revision": 1}).AssertUnprocessable()
	admin.Get(statusEditor).AssertInertia("Admin/Orders/StatusEditor").AssertProp("references.orders", true).
		AssertProp("references.payments.0.id", pay).AssertProp("status.name_it", "Pratica in verifica")
	bank["bank_iban"], bank["bank_bic"] = "DE89370400440532013000", "COBADEFFXXX"
	admin.PutJSON(method, withMethodRevisions(t, admin, bank)).AssertRedirect(methods)
	browser.Get(orderURL).AssertPropMissing("order.snapshot.payment.bank")
	admin.Get(adminOrder).AssertProp("order.snapshot.payment.bank.iban", "IT60X0542811101000000123456").
		AssertProp("order.snapshot.payment.bank.bic", "BCITITMM")
	browser.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/cart?country=IT")
	saveCheckoutForAddress(t, browser, address)
	browser.WithoutRedirects().PostJSON("/checkout/orders", map[string]any{"review_token": getToken(), "confirm": true}).AssertStatus(302)
	secondID, err := db.Table("shop_orders").WhereEq("customer_id", customer.ID).OrderByDesc("id").Value[int64](shop.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	adminOrder = fmt.Sprintf("/admin/orders/%d", secondID)
	if err := checkout.SendReceipts(shop.Context()); err != nil {
		t.Fatal(err)
	}
	sent := emails.Sent[mails.OrderReceipt]()
	if len(sent) != 1 || sent[0].Mailable.OrderID != secondID || !sent[0].Email.HasTo(customer.Email) {
		t.Fatal("atteso il riepilogo del solo ordine ancora da pagare")
	}
	body := sent[0].Mailable.Build(shop.Context()).Text
	reference := orderReference(t, shop, secondID)
	if !strings.Contains(body, "IBAN: DE89370400440532013000") || !strings.Contains(body, "BIC/SWIFT: COBADEFFXXX") ||
		!strings.Contains(body, "Causale: Ordine "+reference) || !strings.Contains(sent[0].Mailable.CustomerAreaURL, "/account/orders/"+reference) {
		t.Fatal("coordinate o causale mancanti nel riepilogo")
	}
	shipment := map[string]any{"action": "shipment", "tracking": "DEMO-123", "tracking_carrier": "Corriere demo", "confirm": true,
		"commercial_revision": 0, "status_revision": 0, "tracking_revision": 0, "request_key": "11111111111111111111111111111111"}
	admin.PostJSON(adminOrder+"/events", shipment).AssertUnprocessable().
		AssertJSONPath("errors.action.0", "Avvia la preparazione prima della spedizione.")
	admin.PostJSON(adminOrder+"/events", map[string]any{"action": "preparation", "confirm": true, "commercial_revision": 0, "status_revision": 0,
		"tracking_revision": 0, "request_key": "22222222222222222222222222222222"}).AssertRedirect(adminOrder)
	shipment["status_revision"] = 1
	admin.PostJSON(adminOrder+"/events", shipment).AssertUnprocessable().
		AssertJSONPath("errors.action.0", "Registra il bonifico prima della spedizione.")
	admin.PostJSON(adminOrder+"/events", map[string]any{
		"action": "payment", "confirm": true, "payment_reference": "TRX-2026-001", "commercial_revision": 0, "status_revision": 1,
	}).AssertRedirect(adminOrder)
	admin.PostJSON(adminOrder+"/events", cancellation).AssertUnprocessable()
	admin.PostJSON(adminOrder+"/events", shipment).AssertRedirect(adminOrder)
	admin.PostJSON(adminOrder+"/events", map[string]any{"action": "delivery", "confirm": true, "commercial_revision": 0, "status_revision": 2,
		"tracking_revision": 0, "request_key": "33333333333333333333333333333333"}).AssertRedirect(adminOrder)
	browser.Get(fmt.Sprintf("/account/orders/%d", secondID)).AssertProp("order.tracking_code", "DEMO-123").AssertProp("order.fulfillment_status", "delivered").
		AssertProp("order.display_status.role", "delivered")
	admin.Get(adminOrder+"/status/history").AssertProp("history.total", 4).AssertProp("history.data.1.name_it", "Spedito").
		AssertProp("history.data.3.name_it", "Pratica in verifica")

	admin.PostJSON(adminOrder+"/receipt", nil).AssertRedirect(adminOrder)
	if err := checkout.SendReceipts(shop.Context()); err != nil {
		t.Fatal(err)
	}
	sent = emails.Sent[mails.OrderReceipt]()
	if len(sent) != 2 || !sent[1].Mailable.Paid || strings.Contains(sent[1].Mailable.Build(shop.Context()).Text, "IBAN") {
		t.Fatal("atteso il riepilogo aggiornato con la conferma del pagamento")
	}
	admin.Get(adminOrder).AssertProp("receiptStatus", "Inviato")

}

func TestGuestCheckoutIsOptionalAndReceiptsBelongToTheirBrowser(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Corriere", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Bonifico", "kind": "bank_transfer", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "bank_beneficiary": "Negozio Demo", "bank_iban": "IT60X0542811101000000123456"})).AssertRedirect(methods)
	input := catalogProductData("merce-ospite", "MERCE-OSPITE")
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	input["status"], input["price"], input["stock"], input["tax_class_id"] = "published", "12,20", 2, taxClass
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-ospite")
	// Older imports may not have supplied timestamps.
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(shop.Context(), db.Values{"created_at": nil, "updated_at": nil}); err != nil {
		t.Fatal(err)
	}
	shop.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/cart?country=IT")
	shop.Get("/checkout?country=IT").AssertRedirect("/login")
	shop.PostJSON("/checkout/guest-details", map[string]any{}).AssertForbidden()
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": true})).AssertRedirect(methods)
	shop.PostJSON("/checkout/guest-details", map[string]any{"kind": "private"}).AssertUnprocessable()
	registered := createVerifiedCustomer(t, shop, "guest-order@example.test", models.PrivateCustomer)
	details := map[string]any{
		"kind":     "private",
		"contact":  map[string]string{"email": "guest-order@example.test", "first_name": "Ada", "last_name": "Rossi"},
		"shipping": map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"},
	}
	shop.PostJSON("/checkout/guest-details", details).AssertRedirect("/checkout")
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Corriere")
	payment := catalogID(t, admin, "shop_checkout_methods", "name", "Bonifico")
	url := fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", shipping, payment)
	admin.PostJSON("/admin/catalog/coupons", map[string]any{"code": "DEMO", "kind": "percent", "value": "10", "active": true, "usage_limit": 1}).AssertRedirect("/admin/catalog/coupons")
	shop.PutJSON("/cart/coupon", map[string]any{"code": " demo ", "revision": 2}).AssertRedirect("/cart?country=IT")
	shop.Get("/cart").AssertProp("quote.coupon.code", "DEMO").AssertProp("quote.coupon.discount", "244").AssertProp("quote.totals.gross", "2196")
	token := shop.Get(url).AssertInertia("Shop/Cart/Checkout").Prop[string]("reviewToken")
	if token == "" {
		t.Fatal("manca il preventivo ospite")
	}
	payload := map[string]any{"review_token": token, "confirm": true}
	shop.NewBrowser().PostJSON("/checkout/guest-orders", payload).AssertNotFound()
	currentCart := catalogID(t, shop, "shop_cart_items", "product_id", product)
	cartID, err := cart.Items.WhereEq("id", currentCart).Value[int64](shop.Context(), "cart_id")
	if err != nil {
		t.Fatal(err)
	}
	expiresAt, err := cart.Carts.WhereEq("id", cartID).Value[time.Time](shop.Context(), "expires_at")
	if err != nil {
		t.Fatal(err)
	}
	setExpiry := func(value time.Time) {
		t.Helper()
		if _, err := cart.Carts.WhereEq("id", cartID).Update(shop.Context(), db.Values{"expires_at": value}); err != nil {
			t.Fatal(err)
		}
	}
	setExpiry(date.Now(shop.Context()))
	shop.PostJSON("/checkout/guest-orders", payload).AssertUnprocessable().AssertSee("Il preventivo è cambiato o è scaduto.")
	shop.AssertDatabaseCount("shop_orders", 0)
	setExpiry(expiresAt)
	shop.WithoutRedirects().PostJSON("/checkout/guest-orders", payload).AssertStatus(302)
	order := catalogID(t, shop, "shop_orders", "cart_revision", 3)
	receipt := "/checkout/receipt/" + orderReference(t, shop, order)
	shop.Get(fmt.Sprintf("/checkout/receipt/%d", order)).AssertProp("order.id", order)
	shop.Get(receipt).AssertProp("order.snapshot.email", "guest-order@example.test").AssertProp("guest", true).AssertProp("order.snapshot.coupon.code", "DEMO").AssertProp("order.snapshot.totals.gross", "2196")
	shop.PostJSON("/checkout/guest-orders", payload).AssertRedirect(receipt)
	setExpiry(date.Now(shop.Context()))
	if err := cart.PruneExpired(shop.Context()); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseMissing("shop_carts", db.Values{"id": cartID})
	shop.Get(receipt).AssertProp("order.id", order)
	shop.PostJSON("/checkout/guest-orders", payload).AssertRedirect(receipt)
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": false})).AssertRedirect(methods)
	shop.PostJSON("/checkout/guest-orders", payload).AssertRedirect(receipt)
	shop.AssertDatabaseCount("shop_orders", 1)
	checkDocument(t, "guest", shop.Get(receipt+"/pdf").AssertDownload("order.pdf").Body)
	shop.NewBrowser().Get(receipt + "/pdf").AssertNotFound()
	shop.AssertDatabaseHas("shop_orders", db.Values{"id": order, "customer_id": nil})
	admin.Get("/admin/orders").AssertProp("orders.data.0.account_type", "guest").AssertPropMissing("orders.data.0.guest_token")
	admin.Get(fmt.Sprintf("/admin/catalog/customers/%d?tab=orders", registered.ID)).AssertProp("orders.total", 0)
	account := shop.NewBrowser().ActingAs(&registered)
	account.Get("/account/orders").AssertProp("orders.total", 0)
	account.Get("/account/orders/" + orderReference(t, shop, order)).AssertNotFound()
	shop.NewBrowser().Get(receipt).AssertNotFound()
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 0})
	admin.Get("/admin/catalog/coupons").AssertInertia("Admin/Coupons/Index").AssertProp("coupons.data.0.uses", 1)

}
