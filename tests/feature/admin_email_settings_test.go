package feature_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/support/checkout"
	"app/tests"
)

func TestOrderNotificationsUseRecordedRecipientsAndTracking(t *testing.T) {
	shop := tests.New(t)
	emails := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop)
	operator := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&operator)
	const settings = "/admin/settings/email"
	admin.NewBrowser().Get(settings).AssertRedirect("/admin/login")
	admin.Get(settings).AssertInertia("Admin/Settings/Email").AssertHeader("Cache-Control", "no-store").
		AssertProp("settings.locale", "it").AssertProp("log.total", 0)
	config := map[string]any{"revision": 0, "locale": "en", "order_receipt_enabled": true, "order_staff_notice_enabled": true,
		"cancel_staff_notice_enabled": true, "order_cancel_notice_enabled": true, "payment_notice_enabled": true,
		"shipment_notice_enabled": true, "delivery_notice_enabled": true, "tracking_notice_enabled": true}
	admin.PutJSON(settings, config).AssertUnprocessable().AssertJSONPath("errors.recipients.0", "Aggiungi almeno un destinatario per gli avvisi interni.")
	config["recipients"] = "Staff <staff@example.test>"
	admin.PutJSON(settings, config).AssertUnprocessable()
	config["recipients"] = "staff@example.test\nsecond@example.test\nSTAFF@example.test"
	admin.PutJSON(settings, config).AssertRedirect(settings)
	admin.PutJSON(settings, config).AssertUnprocessable()
	admin.Get(settings+"?view=preview&template=tracking&locale=en").
		AssertProp("preview.subject", "Tracking updated for order ORD-2026-1001")
	admin.Get(settings + "?view=preview&template=staff_cancel&locale=en").AssertSee("Items subtotal").AssertSee("T-shirt demo")

	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettura email e ordini", "permissions": []string{"email.read", "settings.write", "orders.read"}}).AssertRedirect(roles)
	roleID := catalogID(t, admin, "admin_roles", "name", "Lettura email e ordini")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	viewer := admin.NewBrowser().ActingAs(&reader)
	viewer.Get(settings).AssertOK()
	viewer.PutJSON(settings, config).AssertForbidden()
	viewer.PostJSON(settings+"/notifications/1/retry", nil).AssertForbidden()
	const methods = "/admin/catalog/checkout-methods"
	viewer.PutJSON(methods+"/settings", map[string]any{"order_receipt_enabled": false}).AssertForbidden()
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}})).AssertRedirect(methods)
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Corriere", "name_en": "Recorded courier", "kind": "courier", "active": true,
		"fee_kind": "fixed", "fee": "3,00", "threshold": "0", "countries": []string{"IT"}, "tax_class_id": taxClass})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Contrassegno", "name_en": "Recorded cash on delivery", "initial_status_id": catalogID(t, admin, "shop_order_statuses", "role", "awaiting"), "kind": "cash_on_delivery", "active": true,
		"instructions_en": "Prepare exact cash", "fee_kind": "fixed", "fee": "0", "threshold": "0"})).AssertRedirect(methods)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Corriere")
	payment := catalogID(t, admin, "shop_checkout_methods", "name", "Contrassegno")
	item := catalogProductData("merce-avvisi", "MERCE-AVVISI")
	item["status"], item["price"], item["stock"] = "published", "12,20", 4
	item["tax_class_id"] = taxClass
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-avvisi")
	ctx := shop.Context()
	translation := db.Table("catalog_products_translations")
	if err := translation.Insert(ctx, db.Values{"entity_id": product, "locale": "en", "name": "Staff <sample>"}); err != nil {
		t.Fatal(err)
	}
	customer := createVerifiedCustomer(t, shop, "notice-customer@example.test", models.PrivateCustomer)
	buyer := shop.ActingAs(&customer)
	address, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": customer.ID,
		"label": "Casa", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_postal": "00100", "shipping_city": "Roma"})
	if err != nil {
		t.Fatal(err)
	}
	place := func() int64 {
		t.Helper()
		buyer.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/cart?country=IT")
		saveCheckoutForAddress(t, buyer, address)
		review := buyer.Get(fmt.Sprintf("/checkout?address=%d&shipping=%d&payment=%d", address, shipping, payment)).Prop[string]("reviewToken")
		payload := map[string]any{"review_token": review, "confirm": true}
		buyer.WithoutRedirects().PostJSON("/checkout/orders", payload).AssertStatus(302)
		id, err := checkout.Orders.WhereEq("customer_id", customer.ID).OrderByDesc("id").Value[int64](shop.Context(), "id")
		if err != nil {
			t.Fatal(err)
		}
		buyer.PostJSON("/checkout/orders", payload).AssertRedirect("/account/orders/" + orderReference(t, shop, id))
		return id
	}
	order := place()
	toCancel := place()
	shop.AssertDatabaseCount("shop_order_receipts", 6)
	if _, err := translation.WhereEq("entity_id", product).WhereEq("locale", "en").Update(ctx, db.Values{"name": "Current catalogue name"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(ctx, db.Values{"price_cents": 4100}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("shop_checkout_methods").WhereEq("id", shipping).Update(ctx, db.Values{"name_en": "Current courier", "fee_value": 1000}); err != nil {
		t.Fatal(err)
	}
	legacyNotice := checkout.Receipts.WhereEq("order_id", order).WhereEq("kind", mails.StaffOrder).WhereEq("recipient_key", "staff@example.test")
	if _, err := legacyNotice.Update(ctx, db.Values{"payload": db.Raw(`payload #- '{Notice,Summary}' #- '{Notice,PaymentInstructions}'`)}); err != nil {
		t.Fatal(err)
	}
	adminOrder := fmt.Sprintf("/admin/orders/%d", order)
	preparation := map[string]any{"action": "preparation", "confirm": true, "commercial_revision": 0, "status_revision": 0, "tracking_revision": 0,
		"request_key": "11111111111111111111111111111111", "reason": "Imballaggio"}
	admin.PostJSON(adminOrder+"/events", preparation).AssertRedirect(adminOrder)
	admin.PostJSON(adminOrder+"/events", preparation).AssertRedirect(adminOrder)
	admin.Get(adminOrder).AssertProp("order.fulfillment_status", "preparing").
		AssertProp("order.display_status.role", "preparing").AssertProp("events.total", 1).
		AssertProp("events.data.0.administrator_name", operator.Name)
	shop.AssertDatabaseCount("shop_order_receipts", 6)
	paymentForm := map[string]any{"action": "payment", "confirm": true, "payment_reference": "TRX-2026-001", "commercial_revision": 0, "status_revision": 1}
	admin.PostJSON(adminOrder+"/events", paymentForm).AssertRedirect(adminOrder)
	admin.PostJSON(adminOrder+"/events", paymentForm).AssertRedirect(adminOrder)
	admin.PostJSON(adminOrder+"/events", map[string]any{"action": "shipment", "confirm": true, "tracking": "OLD123",
		"tracking_carrier": "Corriere demo", "tracking_url": "https://example.test/OLD123", "commercial_revision": 0, "status_revision": 1,
		"tracking_revision": 0, "request_key": "22222222222222222222222222222222"}).AssertRedirect(adminOrder)
	shipment := checkout.Receipts.WhereEq("order_id", order).WhereEq("kind", mails.Shipment)
	shipmentID, err := shipment.Value[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	const shipmentLease = "shipment-in-flight"
	now := date.Now(ctx)
	if _, err := shipment.Update(ctx, db.Values{"lease_token": shipmentLease, "lease_until": now.Add(5 * time.Minute), "attempts": 1}); err != nil {
		t.Fatal(err)
	}
	if err := checkout.NotificationAttempts.Insert(ctx, db.Values{"notification_id": shipmentID, "token": shipmentLease,
		"number": 1, "started_at": now}); err != nil {
		t.Fatal(err)
	}
	tracking := map[string]any{"action": "tracking", "confirm": true, "tracking": "MIDDLE123", "tracking_carrier": "Corriere demo",
		"tracking_url": "javascript:alert(1)", "commercial_revision": 0, "status_revision": 2, "tracking_revision": 0, "request_key": "33333333333333333333333333333333"}
	admin.PostJSON(adminOrder+"/events", tracking).AssertUnprocessable()
	tracking["tracking_url"] = "https://example.test/MIDDLE123"
	firstTracking := maps.Clone(tracking)
	admin.PostJSON(adminOrder+"/events", tracking).AssertRedirect(adminOrder)
	admin.PostJSON(adminOrder+"/events", tracking).AssertRedirect(adminOrder)
	tracking["tracking_revision"], tracking["tracking"], tracking["tracking_url"] = 1, "NEW123", "https://example.test/NEW123"
	admin.PostJSON(adminOrder+"/events", tracking).AssertUnprocessable().
		AssertJSONPath("errors.request_key.0", "Questa richiesta è già associata a un’altra operazione.")
	tracking["request_key"] = "44444444444444444444444444444444"
	admin.PostJSON(adminOrder+"/events", tracking).AssertRedirect(adminOrder)
	admin.PostJSON(adminOrder+"/events", map[string]any{"action": "delivery", "confirm": true, "commercial_revision": 0, "status_revision": 2,
		"tracking_revision": 2, "request_key": "55555555555555555555555555555555"}).AssertRedirect(adminOrder)
	admin.PostJSON(adminOrder+"/events", firstTracking).AssertRedirect(adminOrder)
	tracking["request_key"] = "66666666666666666666666666666666"
	admin.PostJSON(adminOrder+"/events", tracking).AssertUnprocessable()
	tracking["status_revision"], tracking["tracking_revision"] = 3, 2
	admin.PostJSON(adminOrder+"/events", tracking).AssertRedirect(adminOrder)
	const key = "c902f8f6bbac4833b3cf983ac4c35643"
	const body = "Controllo interno\n<em>Imballaggio verificato</em>"
	notes := adminOrder + "/notes"
	note := map[string]any{"body": body, "request_key": key}
	admin.NewBrowser().PostJSON(notes, note).AssertUnauthorized()
	viewer.Get(adminOrder).AssertOK()
	viewer.PostJSON(notes, note).AssertForbidden()
	admin.PostJSON(notes, map[string]any{"body": "   ", "request_key": key}).AssertUnprocessable()
	admin.PostJSON(notes, map[string]any{"body": body, "request_key": "invalid"}).AssertUnprocessable()
	admin.PostJSON(notes, map[string]any{"body": strings.Repeat("è", 2001), "request_key": key}).AssertUnprocessable()
	admin.PostJSON(notes, map[string]any{"body": "Imballaggio", "request_key": preparation["request_key"]}).AssertUnprocessable()
	admin.PostJSON(notes, note).AssertRedirect(adminOrder)
	admin.PostJSON(notes, note).AssertRedirect(adminOrder)
	admin.PostJSON(adminOrder+"/events", map[string]any{"action": "note", "confirm": true}).AssertUnprocessable()
	admin.PostJSON(notes, map[string]any{"body": "Contenuto cambiato", "request_key": key}).AssertUnprocessable()
	admin.PostJSON(notes, map[string]any{"body": body, "request_key": "016e79899c6b483b90a0e00a9573f35b"}).AssertRedirect(adminOrder)
	admin.Get(adminOrder).AssertProp("events.total", 8).AssertProp("events.data.0.note", body).
		AssertProp("events.data.0.administrator_id", operator.ID).
		AssertProp("events.data.1.note", body).AssertPropMissing("events.data.0.request_key").
		AssertProp("events.data.2.tracking.url", "https://example.test/NEW123").
		AssertProp("events.data.3.tracking.code", "NEW123").
		AssertProp("events.data.4.tracking.code", "MIDDLE123").
		AssertProp("events.data.5.tracking.carrier", "Corriere demo").
		AssertProp("events.data.5.tracking.code", "OLD123").
		AssertProp("events.data.5.tracking.url", "https://example.test/OLD123")
	buyer.Get(fmt.Sprintf("/account/orders/%d", order)).AssertProp("order.tracking_url", "https://example.test/NEW123").
		AssertProp("order.fulfillment_status", "delivered").AssertPropMissing("events")
	cancellation := map[string]any{"action": "cancel", "commercial_revision": 0, "status_revision": 0, "confirm": true, "reason": "Richiesta di prova"}
	cancelPath := fmt.Sprintf("/admin/orders/%d", toCancel)
	admin.PostJSON(cancelPath+"/events", cancellation).AssertRedirect(cancelPath)
	admin.PostJSON(cancelPath+"/events", cancellation).AssertRedirect(cancelPath)
	admin.PostJSON(cancelPath+"/notes", note).AssertRedirect(cancelPath)
	admin.Get(cancelPath).AssertProp("order.status", "cancelled").AssertProp("events.data.0.note", body)
	config["revision"], config["recipients"], config["locale"] = 1, "new-staff@example.test", "it"
	admin.PutJSON(settings, config).AssertRedirect(settings)
	if err := checkout.SendReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	log := settings + fmt.Sprintf("?view=log&order=%d", order)
	admin.Get(log).AssertProp("log.data.0.kind", "delivery").AssertProp("log.data.0.state", "queued").
		AssertProp("log.data.1.state", "obsolete").AssertProp("log.data.2.state", "obsolete").
		AssertProp("log.data.3.kind", "shipment").AssertProp("log.data.3.state", "sending")
	emails.AssertSentTimes[mails.OrderOutcome](1)
	emails.AssertSent(func(m mails.OrderOutcome, email *mail.Email) bool {
		return m.OrderID == toCancel && email.HasTo(customer.Email) && strings.Contains(email.Text, "2 × Staff <sample>") &&
			strings.Contains(email.Text, "Total including tax: 27.40") && !strings.Contains(email.Text, "Prepare exact cash")
	})
	shop.Travel(6 * time.Minute)
	for range 3 {
		if err := checkout.SendReceipts(ctx); err != nil {
			t.Fatal(err)
		}
	}
	emails.AssertSentTimes[mails.OrderReceipt](1)
	emails.AssertSent(func(m mails.OrderReceipt, email *mail.Email) bool {
		return m.ManualPayment && m.Paid && m.OrderID == order && email.HasTo(customer.Email)
	})
	emails.AssertSentTimes[mails.OrderOutcome](1)
	emails.AssertSent(func(m mails.OrderNotice, email *mail.Email) bool {
		return m.Kind == mails.Delivery && email.HasTo(customer.Email) && strings.Contains(email.Text, "NEW123") &&
			strings.Contains(email.HTML, "Track your shipment")
	})
	for _, entry := range emails.Sent[mails.OrderNotice]() {
		if entry.Mailable.Locale != "en" || entry.Email.HasTo("new-staff@example.test") ||
			entry.Mailable.Kind == mails.Shipment || entry.Mailable.Kind == mails.Tracking {
			t.Fatal("inviata una notifica con dati diversi dall’evento")
		}
		if entry.Mailable.Kind == mails.StaffOrder || entry.Mailable.Kind == mails.StaffCancel {
			for _, want := range []string{"2 × Staff <sample> · 24.40", "Recorded courier", "Recorded cash on delivery",
				"Shipping charge: 3.00", "Items subtotal: 24.40", "Included tax: 4.94", "Total including tax: 27.40"} {
				if !strings.Contains(entry.Email.Text, want) {
					t.Errorf("riepilogo staff privo di %q: %s", want, entry.Email.Text)
				}
			}
			if !strings.Contains(entry.Email.HTML, "Staff &lt;sample&gt;") || strings.Contains(entry.Email.HTML, "Current courier") ||
				!strings.Contains(entry.Email.HTML, fmt.Sprintf("/admin/orders/%d", entry.Mailable.OrderID)) ||
				strings.Contains(entry.Email.Text, "Prepare exact cash") != (entry.Mailable.Kind == mails.StaffOrder) {
				t.Fatal("il riepilogo staff deve rispettare il destinatario, la lingua e il tipo di avviso")
			}
		}
	}
	emails.AssertSentTimes[mails.OrderNotice](5)
	admin.Get(log).AssertProp("log.total", 8).AssertProp("log.data.0.kind", "delivery").
		AssertProp("log.data.0.state", "accepted").AssertProp("log.data.0.recipient", customer.Email).
		AssertProp("log.data.3.state", "obsolete").AssertProp("log.data.3.last_outcome", "unknown")
	tracking["tracking"], tracking["tracking_url"], tracking["request_key"] = "AFTER123", "https://example.test/AFTER123", "77777777777777777777777777777777"
	admin.PostJSON(adminOrder+"/events", tracking).AssertRedirect(adminOrder)
	if err := checkout.SendReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	emails.AssertSent(func(m mails.OrderNotice, email *mail.Email) bool {
		return m.Kind == mails.Tracking && email.HasTo(customer.Email) && m.TrackingCode == "AFTER123" &&
			strings.Contains(email.Text, "dopo la consegna") && strings.Contains(email.Text, "Totale IVA inclusa: 27,40")
	})
	admin.Get(log).AssertProp("log.data.0.state", "accepted").AssertProp("log.data.1.kind", "delivery").AssertProp("log.data.1.state", "accepted")
	tracking["tracking_revision"], tracking["tracking"], tracking["tracking_url"], tracking["request_key"] = 3, "QUEUED123",
		"https://example.test/QUEUED123", "88888888888888888888888888888888"
	admin.PostJSON(adminOrder+"/events", tracking).AssertRedirect(adminOrder)
	config["revision"], config["tracking_notice_enabled"] = admin.Get(settings).Prop[int64]("settings.revision"), false
	admin.PutJSON(settings, config).AssertRedirect(settings)
	tracking["tracking_revision"], tracking["tracking"], tracking["tracking_url"], tracking["request_key"] = 4, "QUIET123",
		"https://example.test/QUIET123", "99999999999999999999999999999999"
	admin.PostJSON(adminOrder+"/events", tracking).AssertRedirect(adminOrder)
	if err := checkout.SendReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	admin.Get(log).AssertProp("log.total", 10).AssertProp("log.data.0.state", "obsolete").AssertProp("log.data.1.state", "accepted")
	emails.AssertSentTimes[mails.OrderNotice](6)
}

func notificationTestShop(t *testing.T, transport *notificationTransport) *laraveltest.Client {
	t.Helper()
	return tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "notification_test"}),
		laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
			register := options.Register
			options.Register = func(app *laravel.Registrar) error {
				app.Mailer("notification_test", transport)
				return register(app)
			}
		}))
}

func TestOrderCancellationWaitsForAnOrderSummaryInFlight(t *testing.T) {
	transport := &notificationTransport{}
	shop := notificationTestShop(t, transport)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const settings = "/admin/settings/email"
	admin.PutJSON(settings, map[string]any{"revision": 0, "locale": "it", "order_receipt_enabled": true,
		"order_cancel_notice_enabled": true}).AssertRedirect(settings)
	ctx := shop.Context()
	id, err := checkout.Orders.InsertGetID(ctx, db.Values{"gross_cents": 1200, "created_at": date.Now(ctx),
		"snapshot": db.NewJSON(checkout.Snapshot{Email: "cancel-while-sending@example.test", Name: "Cliente demo", Currency: "EUR"})})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkout.QueueCurrentReceipt(ctx, id); err != nil {
		t.Fatal(err)
	}
	log := settings + fmt.Sprintf("?view=log&order=%d", id)
	transport.beforeSend = func() {
		transport.beforeSend = nil
		order := fmt.Sprintf("/admin/orders/%d", id)
		admin.PostJSON(order+"/events", map[string]any{"action": "cancel", "commercial_revision": 0, "status_revision": 0, "confirm": true, "reason": "Ordine duplicato"}).AssertRedirect(order)
		admin.Get(log).AssertProp("log.data.0.kind", "cancelled").AssertProp("log.data.0.state", "queued").
			AssertProp("log.data.1.kind", "receipt").AssertProp("log.data.1.state", "sending")
		if err := checkout.SendReceipts(ctx); err != nil {
			t.Fatal(err)
		}
		if len(transport.ids) != 1 {
			t.Fatal("l’annullamento deve attendere che finisca il riepilogo in corso")
		}
	}
	if err := checkout.SendReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	if len(transport.ids) != 2 || transport.ids[0] == transport.ids[1] {
		t.Fatal("attesi due invii distinti, riepilogo seguito dall’annullamento")
	}
	admin.Get(log).AssertProp("log.data.0.state", "accepted").AssertProp("log.data.1.state", "accepted")
	shop.AssertDatabaseHas("shop_order_receipts", db.Values{"order_id": id, "kind": checkout.ReceiptKind, "discarded_at": nil})
}

func TestOrderEmailFailureCanBeRetriedWithoutLosingAttemptHistory(t *testing.T) {
	transport := &notificationTransport{failing: true}
	shop := notificationTestShop(t, transport)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := shop.Context()
	orderID, err := checkout.Orders.InsertGetID(ctx, db.Values{"gross_cents": 1200, "created_at": date.Now(ctx),
		"snapshot": db.NewJSON(checkout.Snapshot{Email: "retry@example.test", Name: "Cliente demo", Currency: "EUR"})})
	if err != nil {
		t.Fatal(err)
	}
	id, err := checkout.Receipts.InsertGetID(ctx, db.Values{"order_id": orderID, "attempts": 7, "next_attempt_at": date.Now(ctx)})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkout.SendReceipts(ctx); err == nil {
		t.Fatal("il test deve produrre un errore di trasporto")
	}
	const path = "/admin/settings/email"
	log := fmt.Sprintf("%s?notification=%d&view=log", path, id)
	retry := fmt.Sprintf("%s/notifications/%d/retry", path, id)
	admin.Get(log).AssertProp("log.data.0.state", "failed").AssertProp("attempts.0.outcome", "transient")
	admin.PostJSON(retry, nil).AssertRedirect(log)
	admin.PostJSON(retry, nil).AssertUnprocessable()
	if err := checkout.SendReceipts(ctx); err == nil {
		t.Fatal("il primo tentativo del nuovo ciclo deve registrare l’errore temporaneo")
	}
	admin.Get(log).AssertProp("log.data.0.state", "queued").AssertProp("attempts.0.outcome", "transient").AssertProp("attempts.0.number", 9)
	transport.failing = false
	shop.Travel(time.Minute)
	if err := checkout.SendReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	admin.Get(log).AssertProp("log.data.0.state", "accepted").AssertProp("attempts.0.number", 10).
		AssertProp("attempts.0.outcome", "accepted").AssertProp("attempts.2.number", 8)
	admin.PostJSON(retry, nil).AssertUnprocessable()
	if len(transport.ids) != 3 || transport.ids[0] != transport.ids[1] || transport.ids[1] != transport.ids[2] {
		t.Fatalf("identità di trasporto diverse tra i tentativi: %v", transport.ids)
	}

	now := date.Now(ctx)
	const expiredLease = "expired-email-attempt"
	interruptedID, err := checkout.Receipts.InsertGetID(ctx, db.Values{"order_id": orderID, "kind": mails.StaffOrder,
		"attempts": 8, "next_attempt_at": now, "lease_token": expiredLease, "lease_until": now.Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkout.NotificationAttempts.Insert(ctx, db.Values{"notification_id": interruptedID, "token": expiredLease,
		"number": 8, "started_at": now.Add(-6 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	status := fmt.Sprintf("%s?notification=%d&view=log", path, interruptedID)
	admin.Get(status).AssertProp("log.data.0.last_outcome", "unknown").AssertProp("attempts.0.finished_at", nil)
	if err := checkout.SendReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseHas("shop_order_notification_attempts", db.Values{"token": expiredLease, "outcome": "unknown"})
	shop.AssertDatabaseHas("shop_order_receipts", db.Values{"id": interruptedID, "lease_token": nil, "sent_at": nil, "attempts": 8})
	admin.Get(status).AssertProp("log.data.0.state", "failed").AssertProp("attempts.0.outcome", "unknown")
	if len(transport.ids) != 3 {
		t.Fatal("l’esito sconosciuto all’ultimo tentativo non deve causare un nuovo invio automatico")
	}
}

type notificationTransport struct {
	failing    bool
	ids        []string
	beforeSend func()
}

func (transport *notificationTransport) Send(_ context.Context, email *mail.Email) error {
	transport.ids = append(transport.ids, email.ID)
	if transport.beforeSend != nil {
		transport.beforeSend()
	}
	if transport.failing {
		return errors.New("SMTP di prova non disponibile")
	}
	return nil
}
