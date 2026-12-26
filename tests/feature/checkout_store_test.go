package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/services"
	"app/support/checkout"
	"app/tests"
)

type checkoutStore struct {
	shop, admin       *laraveltest.Client
	shipping, payment int64
}

func newCheckoutStore(t *testing.T, delivery string) checkoutStore {
	t.Helper()
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": true})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Consegna prova", "kind": delivery, "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Bonifico prova", "kind": "bank_transfer", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "bank_beneficiary": "Negozio Demo", "bank_iban": "IT60X0542811101000000123456", "instructions": "Esegui il bonifico"})).AssertRedirect(methods)
	const email = "/admin/settings/email"
	admin.PutJSON(email, map[string]any{"revision": admin.Get(email).Prop[int64]("settings.revision"), "locale": "it", "order_receipt_enabled": true, "shipment_notice_enabled": true, "payment_notice_enabled": false, "tracking_notice_enabled": false, "delivery_notice_enabled": false}).AssertRedirect(email)
	return checkoutStore{shop, admin, catalogID(t, admin, "shop_checkout_methods", "name", "Consegna prova"), catalogID(t, admin, "shop_checkout_methods", "name", "Bonifico prova")}
}

func (a checkoutStore) add(t *testing.T, code, price, special string, stack bool) int64 {
	t.Helper()
	data := catalogProductData(code, code)
	data["status"], data["price"], data["stock"], data["minimum_quantity"], data["packs"] = "published", price, 20, 1, 1
	data["tax_class_id"] = catalogID(t, a.admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	if special != "" {
		data["promotion"] = map[string]any{"mode": "fixed", "enabled": true, "value": special, "stack": stack}
	}
	a.admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	id := catalogID(t, a.admin, "catalog_products", "slug", code)
	a.shop.PostJSON("/cart/items", map[string]any{"product_id": id, "quantity": 1}).AssertRedirect("/cart?country=IT")
	return id
}

func (a checkoutStore) coupon(t *testing.T, percent string) {
	t.Helper()
	const path = "/admin/catalog/coupons"
	a.admin.PostJSON(path, map[string]any{"code": "TEST10", "kind": "percent", "value": percent, "active": true, "usage_limit": 1}).AssertRedirect(path)
	a.shop.PutJSON("/cart/coupon", map[string]any{"code": "TEST10", "revision": a.shop.Get("/cart").Prop[int64]("revision")}).AssertRedirect("/cart?country=IT")
}

func (a checkoutStore) details(t *testing.T) {
	t.Helper()
	a.shop.PostJSON("/checkout/guest-details", map[string]any{
		"kind": "private", "contact": map[string]string{"email": "cliente@example.test", "first_name": "Ada", "last_name": "Rossi"},
		"shipping": map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"},
	}).AssertRedirect("/checkout")
}

func (a checkoutStore) place(t *testing.T, gross string) (int64, string) {
	t.Helper()
	a.details(t)
	token := a.shop.Get(fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", a.shipping, a.payment)).AssertProp("quote.totals.gross", gross).Prop[string]("reviewToken")
	receipt := a.shop.WithoutRedirects().PostJSON("/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302).Header.Get("Location")
	a.shop.Get(receipt).AssertProp("order.snapshot.totals.gross", gross)
	id, err := checkout.Orders.Value[int64](a.shop.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	return id, receipt
}

func (a checkoutStore) event(t *testing.T, id int64, action, tracking string) {
	t.Helper()
	path := fmt.Sprintf("/admin/orders/%d", id)
	order, err := checkout.Orders.Find[checkout.Order](a.shop.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	a.admin.PostJSON(path+"/events", map[string]any{"action": action, "commercial_revision": order.CommercialRevision, "status_revision": order.StatusRevision, "tracking_revision": order.TrackingRevision, "request_key": checkout.NewRequestKey(), "tracking_carrier": "Corriere prova", "tracking": tracking, "payment_reference": "PROVA-1", "confirm": true, "reason": "Verifica funzionale"}).AssertRedirect(path)
}

func (a checkoutStore) send(t *testing.T) {
	t.Helper()
	if err := checkout.SendReceipts(a.shop.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestCheckoutRevisionPreservesExcludedPromotion(t *testing.T) {
	t.Run("current", func(t *testing.T) { checkPromotionRevision(t, false, "10", "8", "100", "1700") })
	t.Run("legacy", func(t *testing.T) { checkPromotionRevision(t, true, "10", "8", "100", "1700") })
	t.Run("legacy rounding", func(t *testing.T) { checkPromotionRevision(t, true, "0,14", "", "2", "13") })
}

func checkPromotionRevision(t *testing.T, legacy bool, price, promo, discount, gross string) {
	t.Helper()
	a := newCheckoutStore(t, checkout.Courier)
	a.add(t, "ordinario", price, "", false)
	second := "10"
	if promo == "" {
		second = "0,01"
	}
	product := a.add(t, "promospeciale", second, promo, false)
	a.coupon(t, "10")
	a.shop.Get("/cart").AssertProp("quote.coupon.discount", discount).AssertProp("quote.lines.1.discount", "0")
	id, _ := a.place(t, gross)
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(a.shop.Context(), db.Values{"promotion_enabled": false}); err != nil {
		t.Fatal(err)
	}
	revision := 0
	if legacy {
		revision = 1
		if _, err := checkout.Orders.WhereEq("id", id).Update(a.shop.Context(), db.Values{
			"commercial_revision": revision,
			"snapshot":            db.Raw(`snapshot #- '{lines,0,coupon_excluded}' #- '{lines,1,coupon_excluded}'`),
		}); err != nil {
			t.Fatal(err)
		}
	}
	draft := a.admin.WithoutRedirects().PostJSON("/admin/orders/drafts", map[string]any{"order_id": id}).AssertStatus(302).Header.Get("Location")
	preview := a.admin.Get(draft + "?review=1").AssertInertia("Admin/Orders/Editor")
	preview.AssertProp("review.snapshot.totals.gross", gross).AssertProp("review.snapshot.lines.1.discount", "0")
	a.admin.PostJSON(draft+"/publication", map[string]any{"token": preview.Prop[string]("review.token"), "reason": "Riconferma condizioni", "confirm": true, "email": false}).AssertRedirect(fmt.Sprintf("/admin/orders/%d", id))
	a.admin.Get(fmt.Sprintf("/admin/orders/%d", id)).AssertProp("order.commercial_revision", revision+1).
		AssertProp("order.snapshot.totals.gross", gross).AssertProp("order.snapshot.lines.1.discount", "0")
	if promo != "" {
		next := a.admin.WithoutRedirects().PostJSON("/admin/orders/drafts", map[string]any{"order_id": id}).AssertStatus(302).Header.Get("Location")
		details := a.admin.Get(next).Prop[checkout.DraftDetails]("draft.details")
		details.Lines[0].Quantity = 2
		a.admin.PutJSON(next, map[string]any{"revision": 0, "details": details, "review": true}).AssertRedirect(next + "?review=1")
		a.admin.Get(next+"?review=1").AssertProp("review.snapshot.totals.gross", "2600").
			AssertProp("review.snapshot.lines.0.discount", "200").AssertProp("review.snapshot.lines.1.discount", "0")
	}
}

func TestCheckoutManualPaymentPreservesSummary(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	emails := mailtest.New(a.shop)
	a.add(t, "singolo", "10", "", false)
	id, _ := a.place(t, "1000")
	a.shop.AssertDatabaseHas("shop_order_receipts", db.Values{"order_id": id, "kind": "receipt", "discarded_at": nil, "sent_at": nil})
	a.event(t, id, "payment", "")
	a.send(t)
	a.shop.AssertDatabaseHas("shop_orders", db.Values{"id": id, "payment_status": "paid"})
	emails.AssertSentTimes[mails.OrderReceipt](1)
	m := emails.Sent[mails.OrderReceipt]()[0].Mailable
	if !m.Paid || m.ManualPayment || m.BankIBAN != "" || m.PaymentInstructions != "" {
		t.Fatal("atteso un solo riepilogo aggiornato, senza richiesta di pagamento")
	}
}

func TestCheckoutManualPaymentDoesNotRepeatSentSummary(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	emails := mailtest.New(a.shop)
	a.add(t, "singolo", "10", "", false)
	id, _ := a.place(t, "1000")
	a.send(t)
	a.event(t, id, "payment", "")
	a.send(t)
	emails.AssertSentTimes[mails.OrderReceipt](1)
	a.shop.AssertDatabaseMissing("shop_order_receipts", db.Values{"order_id": id, "kind": mails.Payment})
}

func TestCheckoutZeroTotalHasNoBankRequest(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	emails := mailtest.New(a.shop)
	a.add(t, "singolo", "10", "", false)
	a.coupon(t, "100")
	id, receipt := a.place(t, "0")
	a.admin.Get(fmt.Sprintf("/admin/orders/%d", id)).AssertProp("revisable", true)
	a.shop.Get(receipt).AssertProp("order.customer_payment", "free").AssertPropMissing("order.snapshot.payment.bank")
	a.send(t)
	emails.AssertSentTimes[mails.OrderReceipt](1)
	m := emails.Sent[mails.OrderReceipt]()[0].Mailable
	if m.BankIBAN != "" || m.PaymentInstructions != "" {
		t.Errorf("totale %d, IBAN presente %t, istruzioni %q", m.GrossCents, m.BankIBAN != "", m.PaymentInstructions)
	}
}

func TestCheckoutCouponLeavesShippingPayable(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	const methods = "/admin/catalog/checkout-methods"
	tax := catalogID(t, a.admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	a.admin.PutJSON(fmt.Sprintf("%s/%d", methods, a.shipping), withMethodRevisions(t, a.admin, map[string]any{
		"name": "Corriere a pagamento", "kind": checkout.Courier, "active": true, "fee_kind": "fixed", "fee": "6,10", "threshold": "0",
		"tax_class_id": tax, "countries": []string{"IT"},
	})).AssertRedirect(methods)
	a.add(t, "singolo", "10", "", false)
	a.coupon(t, "100")
	_, receipt := a.place(t, "610")
	a.shop.Get(receipt).AssertProp("order.snapshot.payment.kind", checkout.BankTransfer).
		AssertProp("order.snapshot.payment.bank.iban", "IT60X0542811101000000123456")
}

func TestCheckoutShipmentNoticeSurvivesCorrection(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	emails := mailtest.New(a.shop)
	a.add(t, "singolo", "10", "", false)
	id, _ := a.place(t, "1000")
	a.event(t, id, "payment", "")
	a.event(t, id, "shipment", "PRIMA")
	a.shop.AssertDatabaseHas("shop_order_receipts", db.Values{"order_id": id, "kind": "shipment", "discarded_at": nil, "sent_at": nil})
	a.event(t, id, "tracking", "INTERMEDIO")
	a.event(t, id, "tracking", "CORRETTO")
	a.send(t)
	emails.AssertSentTimes[mails.OrderNotice](1)
	sent := emails.Sent[mails.OrderNotice]()[0]
	if sent.Mailable.Kind != mails.Shipment || !strings.Contains(sent.Email.Text, "CORRETTO") || strings.Contains(sent.Email.Text, "PRIMA") {
		t.Fatal("avviso senza ultimo tracking")
	}
	a.event(t, id, "tracking", "DOPO")
	a.send(t)
	emails.AssertSentTimes[mails.OrderNotice](1)
}

func TestCheckoutDeliveryNoticeSurvivesCorrection(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	const settings = "/admin/settings/email"
	a.admin.PutJSON(settings, map[string]any{"revision": a.admin.Get(settings).Prop[int64]("settings.revision"), "locale": "it", "shipment_notice_enabled": true, "delivery_notice_enabled": true, "tracking_notice_enabled": false}).AssertRedirect(settings)
	emails := mailtest.New(a.shop)
	a.add(t, "singolo", "10", "", false)
	id, _ := a.place(t, "1000")
	a.event(t, id, "payment", "")
	a.event(t, id, "shipment", "INIZIALE")
	a.event(t, id, "tracking", "INTERMEDIO")
	a.event(t, id, "delivery", "")
	a.event(t, id, "tracking", "CORRETTO")
	a.send(t)
	emails.AssertSentTimes[mails.OrderNotice](1)
	sent := emails.Sent[mails.OrderNotice]()[0]
	if sent.Mailable.Kind != mails.Delivery || !strings.Contains(sent.Email.Text, "CORRETTO") || strings.Contains(sent.Email.Text, "INTERMEDIO") {
		t.Fatal("conferma di consegna senza ultimo tracking")
	}
	a.event(t, id, "tracking", "DOPO")
	a.send(t)
	emails.AssertSentTimes[mails.OrderNotice](1)
}

func TestCheckoutPickupWithoutCarrier(t *testing.T) {
	a := newCheckoutStore(t, checkout.Pickup)
	a.admin.Post("/admin/settings", url.Values{"_method": {"PUT"}, "section": {"checkout"}, "order_rules[revision]": {"0"}, "order_rules[tracking_required]": {"true"}}).AssertRedirect("/admin/settings?section=checkout")
	a.add(t, "singolo", "10", "", false)
	id, _ := a.place(t, "1000")
	a.event(t, id, "payment", "")
	path := fmt.Sprintf("/admin/orders/%d", id)
	order, err := checkout.Orders.Find[checkout.Order](a.shop.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if order.Snapshot.V.Shipping.Kind != checkout.Pickup {
		t.Fatal("atteso ritiro")
	}
	a.admin.PostJSON(path+"/events", map[string]any{"action": "shipment", "commercial_revision": 0, "status_revision": order.StatusRevision, "tracking_revision": 0, "request_key": checkout.NewRequestKey(), "confirm": true}).AssertRedirect(path)
	a.admin.Get("/admin/orders").AssertProp("orders.data.0.pickup_order", true)
	a.event(t, id, "delivery", "")
	a.shop.AssertDatabaseHas("shop_orders", db.Values{"id": id, "fulfillment_status": "delivered", "tracking_carrier": "", "tracking_code": ""})
	a.admin.Get(path+"/status/history").AssertProp("pickup", true).
		AssertProp("history.data.0.role", "delivered").AssertProp("history.data.1.role", "shipped")
	a.admin.Get("/admin").AssertProp("recentOrders.0.pickup_order", true)
}

func TestCheckoutFromPriceIsPurchasable(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	admin, shop := a.admin, a.shop
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Colore", "values": []string{"Giallo", "Blu"}}).AssertRedirect("/admin/catalog/options")
	data := catalogProductData("colori", "COLORI")
	data["option_ids"] = []int64{catalogID(t, admin, "catalog_options", "name", "Colore")}
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "colori")
	path := fmt.Sprintf("%s/%d", productsPath, product)
	for _, v := range []struct {
		name, price string
		stock       int
	}{{"Giallo", "5", 0}, {"Blu", "12", 20}} {
		value := catalogID(t, admin, "catalog_option_values", "name", v.name)
		input := map[string]any{"sku": "SKU-" + v.name, "price": v.price, "stock": v.stock, "active": true, "value_ids": []int64{value}}
		if v.name == "Giallo" {
			input["special_price"] = "3"
		}
		admin.PostJSON(path+"/variants", input).AssertRedirect(path + "/variants")
	}
	data["status"], data["revision"] = "published", 2
	data["promotion"] = map[string]any{"mode": "variant", "enabled": true, "badge": true}
	admin.PutJSON(path, data).AssertRedirect(path)
	shop.Get("/products?available=true").AssertProp("products.data.0.available", true).AssertProp("products.data.0.price_cents", 1200).AssertProp("products.data.0.sale_bp", 0)
	shop.Get("/products/colori").AssertProp("product.available", true).AssertProp("product.totals.gross", 1200).AssertProp("product.sale_bp", 0)
	for _, name := range []string{"Giallo", "Blu"} {
		id := catalogID(t, admin, "catalog_variants", "sku", "SKU-"+strings.ToUpper(name))
		result := shop.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": id, "quantity": 2})
		if name == "Giallo" {
			result.AssertUnprocessable().AssertInvalid("quantity")
		} else {
			result.AssertRedirect("/cart?country=IT")
		}
	}
	shop.Get("/cart").AssertProp("quote.totals.gross", "2400")
	yellow := db.Table("catalog_variants").WhereEq("sku", "SKU-GIALLO")
	for stock, want := range map[int]int{1: 1200, 2: 300} {
		if _, err := yellow.Update(shop.Context(), db.Values{"stock": stock}); err != nil {
			t.Fatal(err)
		}
		shop.Get("/products?available=true").AssertProp("products.data.0.price_cents", want)
		shop.Get("/products/colori").AssertProp("product.totals.gross", want)
	}
}

func TestCheckoutStackChangeAlertsBuyer(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	ctx := a.shop.Context()
	group, err := db.Table("customer_groups").InsertGetID(ctx, db.Values{"name_it": "Fascia prova", "name_en": "Test tier", "quantity_discounts_enabled": true})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("customer_group_quantity_tiers").Insert(ctx, db.Values{"group_id": group, "minimum_quantity": 1, "basis_points": 1000}); err != nil {
		t.Fatal(err)
	}
	if _, err := checkout.SettingsTable.WhereEq("id", 1).Update(ctx, db.Values{"default_customer_group_id": group}); err != nil {
		t.Fatal(err)
	}
	id := a.add(t, "cumulo", "10", "8", true)
	row := a.shop.Get("/cart").AssertProp("quote.totals.gross", "720").AssertPropMissing("quote.changed_price_ids").Prop[int64]("quote.lines.0.id")
	path := fmt.Sprintf("%s/%d", productsPath, id)
	data := catalogProductData("cumulo", "cumulo")
	data["status"], data["price"], data["stock"], data["minimum_quantity"], data["packs"] = "published", "10", 20, 1, 1
	data["tax_class_id"] = catalogID(t, a.admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	data["promotion"] = map[string]any{"mode": "fixed", "enabled": true, "value": "8", "stack": false}
	data["revision"] = a.admin.Get(path).Prop[int64]("product.revision")
	a.admin.PutJSON(path, data).AssertRedirect(path)
	a.shop.Get("/cart").AssertProp("quote.totals.gross", "800").AssertProp("quote.changed_price_ids", []int64{row})
}

func TestCheckoutZeroTotalOnlineOnly(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	const methods = "/admin/catalog/checkout-methods"
	gateway := &onlineGateway{}
	services.From(a.admin.Context()).PaymentGateways["stripe"] = gateway
	services.From(a.shop.Context()).PaymentGateways["stripe"] = gateway
	stripe := catalogID(t, a.admin, "shop_checkout_methods", "provider_id", "stripe")
	a.admin.PutJSON(fmt.Sprintf("%s/%d", methods, stripe), withMethodRevisions(t, a.admin, map[string]any{"name": "Carta", "kind": "online_checkout", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0"})).AssertRedirect(methods)
	if _, err := checkout.Methods.WhereEq("id", a.payment).Update(a.shop.Context(), db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	a.add(t, "gratis", "10", "", false)
	a.shop.Get(fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", a.shipping, stripe)).AssertProp("quote.totals.gross", "1000")
	a.coupon(t, "100")
	a.details(t)
	page := a.shop.Get("/checkout").AssertProp("quote.cart.totals.gross", "0").AssertProp("quote.shipping.0.fee.gross", "0")
	if issue := page.Prop[string]("quote.issue"); issue != "" {
		t.Fatal("ordine gratuito bloccato")
	}
	page.AssertProp("quote.totals.gross", "0").AssertProp("quote.payment.0.kind", "free").AssertPropMissing("quote.payment.0.provider_id")
	confirm := map[string]any{"review_token": page.Prop[string]("reviewToken"), "confirm": true}
	receipt := a.shop.WithoutRedirects().PostJSON("/checkout/guest-orders", confirm).AssertStatus(302).Header.Get("Location")
	a.shop.Get(receipt).AssertProp("order.customer_payment", "free").AssertProp("order.snapshot.totals.gross", "0").AssertProp("order.fulfillment_status", "preparing")
	a.shop.PostJSON("/checkout/guest-orders", confirm).AssertRedirect(receipt)
	a.shop.AssertDatabaseCount("shop_orders", 1).AssertDatabaseCount("shop_payment_attempts", 0).AssertDatabaseCount("shop_order_manual_payments", 0)
}

func TestCheckoutPickupEmailIsNotShipment(t *testing.T) {
	a := newCheckoutStore(t, checkout.Pickup)
	const settings = "/admin/settings/email"
	a.admin.PutJSON(settings, map[string]any{"revision": a.admin.Get(settings).Prop[int64]("settings.revision"), "locale": "it", "shipment_notice_enabled": true, "delivery_notice_enabled": true}).AssertRedirect(settings)
	emails := mailtest.New(a.shop)
	a.add(t, "singolo", "10", "", false)
	id, receipt := a.place(t, "1000")
	a.event(t, id, "payment", "")
	a.event(t, id, "shipment", "")
	// Older pickup orders required a carrier even when no courier was involved.
	if _, err := checkout.Orders.WhereEq("id", id).Update(a.shop.Context(), db.Values{"tracking_carrier": "Corriere prova", "tracking_code": "OLD", "tracking_url": "https://example.test/OLD"}); err != nil {
		t.Fatal(err)
	}
	a.shop.Get(receipt).AssertProp("order.pickup_order", true).AssertProp("order.tracking_carrier", "").
		AssertProp("order.tracking_code", "").AssertProp("order.tracking_url", "")
	a.send(t)
	emails.AssertSentTimes[mails.OrderNotice](1)
	m := emails.Sent[mails.OrderNotice]()[0]
	if strings.Contains(strings.ToLower(m.Email.Text), "spedit") || !strings.Contains(m.Email.Subject, "pronto per il ritiro") || strings.Contains(m.Email.Text, "Corriere prova") {
		t.Errorf("ritiro in sede, oggetto ricevuto %q", m.Email.Subject)
	}
	a.event(t, id, "delivery", "")
	a.send(t)
	emails.AssertSentTimes[mails.OrderNotice](2)
	if !strings.Contains(emails.Sent[mails.OrderNotice]()[1].Email.Subject, "ritirato") {
		t.Fatal("manca la conferma di ritiro")
	}
}
