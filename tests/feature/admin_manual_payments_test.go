package feature_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/support/cart"
	"app/support/checkout"
	"app/tests"
)

func TestManualPaymentRecordsTheFrozenOrderAndIsIdempotent(t *testing.T) {
	checkManualPayment(t, tests.NewAdmin(t), false)
}
func TestManualPaymentLostCommit(t *testing.T) {
	for _, before := range []bool{false, true} {
		t.Run(fmt.Sprintf("before=%t", before), func(t *testing.T) {
			shop := commercialFixture(t, &lostReply{prefix: "commit-target", commitOn: "insert into shop_order_manual_payments", before: before})
			checkManualPayment(t, tests.AdminOnSharedDatabase(t, shop), before)
		})
	}
}
func checkManualPayment(t *testing.T, admin *laraveltest.Client, rollback bool) {
	t.Helper()
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	ctx := admin.Context()
	awaiting := catalogID(t, admin, "shop_order_statuses", "role", "awaiting")
	cancelled := catalogID(t, admin, "shop_order_statuses", "role", "cancelled")
	orderAt := func(cartID int64, method, status, paymentStatus string) int64 {
		t.Helper()
		displayStatus := awaiting
		if status == "cancelled" {
			displayStatus = cancelled
		}
		order, err := db.Table("shop_orders").InsertGetID(ctx, db.Values{
			"cart_id": cartID, "cart_revision": 1, "created_at": date.Now(ctx), "gross_cents": 2730, "status": status,
			"payment_status": paymentStatus, "display_status_id": displayStatus, "commercial_revision": 2, "status_revision": 3,
			"snapshot": db.NewJSON(checkout.Snapshot{Currency: "USD", Payment: checkout.Option{Kind: method}}),
		})
		if err != nil {
			t.Fatal(err)
		}
		return order
	}
	id := orderAt(1, checkout.BankTransfer, "placed", "pending")
	path := fmt.Sprintf("/admin/orders/%d", id)
	endpoint := path + "/events"
	form := map[string]any{"action": "payment", "confirm": true, "payment_reference": "  ", "commercial_revision": 2,
		"status_revision": 3, "amount_cents": 1, "currency": "EUR"}
	admin.PostJSON(endpoint, form).AssertUnprocessable().AssertJSONPath("errors.payment_reference.0", "Compila questo campo.")
	form["payment_reference"] = "TRX\ninvalida"
	admin.PostJSON(endpoint, form).AssertUnprocessable().AssertJSONPath("errors.payment_reference.0", "Rimuovi i caratteri non validi.")
	form["payment_reference"], form["commercial_revision"] = " TRX-123 ", 1
	admin.PostJSON(endpoint, form).AssertUnprocessable().
		AssertJSONPath("errors.commercial_revision.0", "Il totale dell’ordine è cambiato. Ricarica la pagina e riprova.")
	form["commercial_revision"], form["status_revision"] = 2, 1
	admin.PostJSON(endpoint, form).AssertUnprocessable().AssertJSONPath("errors.status_revision.0", "Lo stato dell’ordine è cambiato. Ricarica la pagina e riprova.")
	form["status_revision"] = 3
	if rollback {
		admin.PostJSON(endpoint, form).AssertStatus(500)
		admin.AssertDatabaseCount("shop_order_manual_payments", 0)
		admin.AssertDatabaseHas("shop_orders", db.Values{"id": id, "payment_status": "pending"})
	}
	admin.PostJSON(endpoint, form).AssertRedirect(path)
	receipt := db.Values{"order_id": id, "amount_cents": 2730, "currency": "USD", "method_code": checkout.BankTransfer,
		"reference": "TRX-123", "administrator_id": user.ID, "administrator_name": user.Name}
	admin.AssertDatabaseHas("shop_order_manual_payments", receipt)
	admin.AssertDatabaseHas("shop_orders", db.Values{"id": id, "payment_status": "paid", "gross_cents": 2730, "fulfillment_status": "preparing", "status_revision": 4})
	admin.AssertDatabaseHas("shop_order_status_history", db.Values{"order_id": id, "revision": 4, "admin_id": user.ID})
	admin.Get(path).AssertProp("manualPayment.reference", "TRX-123").AssertProp("manualPayment.amount_cents", "2730").
		AssertProp("manualPayment.administrator_name", user.Name)

	form["commercial_revision"], form["status_revision"] = 0, 0
	admin.PostJSON(endpoint, form).AssertRedirect(path)
	form["payment_reference"] = "TRX-999"
	admin.PostJSON(endpoint, form).AssertUnprocessable().
		AssertJSONPath("errors.payment_reference.0", "Per questo ordine è già stato registrato un incasso con un altro riferimento.")
	admin.AssertDatabaseCount("shop_order_manual_payments", 1)
	admin.AssertDatabaseCount("shop_order_events", 1)
	form["commercial_revision"], form["status_revision"] = 2, 3
	for index, state := range []struct{ method, status, payment string }{
		{checkout.OnlineCheckout, "placed", "pending"},
		{checkout.CashOnDelivery, "cancelled", "pending"},
		{checkout.CashOnDelivery, "placed", "paid"},
	} {
		other := orderAt(int64(index+2), state.method, state.status, state.payment)
		admin.PostJSON(fmt.Sprintf("/admin/orders/%d/events", other), form).AssertUnprocessable()
		admin.AssertDatabaseMissing("shop_order_manual_payments", db.Values{"order_id": other})
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		_, err := db.Table("shop_order_manual_payments").WhereEq("order_id", id).Update(ctx, db.Values{"reference": "Alterata"})
		return err
	})
	if err == nil {
		t.Fatal("il riferimento di un incasso registrato è modificabile")
	}
	admin.AssertDatabaseHas("shop_order_manual_payments", receipt)
}

func TestManualPaymentReplacesUnpaidSummaryAndPublishesPaidReceipt(t *testing.T) {
	shop := tests.New(t)
	emails := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const settings = "/admin/settings/email"
	admin.PutJSON(settings, map[string]any{"revision": 0, "locale": "it", "order_receipt_enabled": true,
		"payment_notice_enabled": true}).AssertRedirect(settings)
	admin.Get(settings+"?view=preview&template=payment&locale=en").AssertProp("preview.subject", "Payment received for order ORD-2026-1001").
		AssertSee("Amount paid")
	ctx := shop.Context()
	customer := createVerifiedCustomer(t, shop, "paid-bank@example.test", models.PrivateCustomer)
	const iban = "IT60X0542811101000000123456"
	snapshot := checkout.Snapshot{Locale: "en", Email: customer.Email, Currency: "USD",
		Payment: checkout.Option{Kind: checkout.BankTransfer, Name: "Bonifico", NameEN: "Bank transfer",
			Instructions: "Effettua il bonifico", InstructionsEN: "Send the bank transfer",
			Bank: &checkout.BankDetails{Beneficiary: "Negozio Demo", IBAN: iban, BIC: "BCITITMM"}},
		Totals: cart.Totals{Net: 2200, Tax: 530, Gross: 2730},
		Lines: []cart.Line{{Item: cart.Item{Name: "Prodotto di prova", Quantity: 2}, NameEN: "Sample product",
			Totals: &cart.Totals{Net: 2200, Tax: 530, Gross: 2730}}}}
	place := func(owner db.Values) int64 {
		t.Helper()
		owner["snapshot"], owner["gross_cents"], owner["created_at"] = db.NewJSON(snapshot), 2730, date.Now(ctx)
		id, err := checkout.Orders.InsertGetID(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	id := place(db.Values{"customer_id": customer.ID})
	orderURL := fmt.Sprintf("/admin/orders/%d", id)
	publicURL := fmt.Sprintf("/en/account/orders/%d", id)
	buyer := shop.NewBrowser().ActingAs(&customer)
	buyer.Get(publicURL).AssertProp("order.snapshot.payment.bank.iban", iban).AssertPropMissing("order.paid_at")
	admin.PostJSON(orderURL+"/receipt", nil).AssertRedirect(orderURL)
	prior := checkout.Receipts.WhereEq("order_id", id).WhereEq("kind", checkout.ReceiptKind).WhereEq("sequence", 0)
	priorID, err := prior.Value[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	now := date.Now(ctx)
	const lease = "unpaid-summary-in-flight"
	if _, err := prior.Update(ctx, db.Values{"lease_token": lease, "lease_until": now.Add(5 * time.Minute), "attempts": 1}); err != nil {
		t.Fatal(err)
	}
	if err := checkout.NotificationAttempts.Insert(ctx, db.Values{"notification_id": priorID, "token": lease, "number": 1, "started_at": now}); err != nil {
		t.Fatal(err)
	}
	payment := map[string]any{"action": "payment", "confirm": true, "payment_reference": "PRIVATE-TRX-123", "commercial_revision": 0, "status_revision": 0}
	admin.PostJSON(orderURL+"/events", payment).AssertRedirect(orderURL)
	admin.PostJSON(orderURL+"/events", payment).AssertRedirect(orderURL)
	paidAt := buyer.Get(publicURL).AssertProp("order.payment_status", "paid").AssertPropMissing("order.snapshot.payment.bank").
		AssertProp("order.snapshot.payment.instructions", "").AssertPropMissing("order.snapshot.payment.instructions_en").Prop[string]("order.paid_at")
	if _, err := time.Parse(time.RFC3339, paidAt); err != nil {
		t.Fatalf("data dell’incasso nel riepilogo cliente: %v", err)
	}
	admin.Get(orderURL).AssertProp("order.snapshot.payment.bank.iban", iban).AssertProp("receiptStatus", "")
	shop.AssertDatabaseCount("shop_order_receipts", 2).
		AssertDatabaseHas("shop_order_receipts", db.Values{"id": priorID, "lease_token": lease, "sent_at": nil})
	if err := checkout.SendReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	emails.AssertNothingSent()
	queued := checkout.Receipts.WhereEq("order_id", id).WhereEq("kind", mails.Payment)
	values, err := queued.SelectRaw(`payload->'Receipt'->>'Paid' as paid, payload->'Receipt'->>'BankIBAN' AS iban,
		payload->'Receipt'->>'GrossCents' AS gross`).First[struct{ Paid, IBAN, Gross string }](ctx)
	if err != nil || values.Paid != "true" || values.IBAN != "" || values.Gross != "2730" {
		t.Fatalf("conferma accodata: %v, errore: %v", values, err)
	}
	legacy := db.NewJSON(map[string]any{"Recipient": mail.Addr(customer.Email), "Locale": "en", "Notice": mails.OrderNotice{Kind: mails.Payment}})
	if _, err := queued.Update(ctx, db.Values{"payload": legacy}); err != nil {
		t.Fatal(err)
	}
	shop.Travel(6 * time.Minute)
	if err := checkout.SendReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	emails.AssertSentTimes[mails.OrderReceipt](1)
	emails.AssertSent(func(m mails.OrderReceipt, email *mail.Email) bool {
		return m.Paid && m.ManualPayment && m.GrossCents == 2730 && m.PaymentName == "Bank transfer" &&
			email.HasTo(customer.Email) && strings.Contains(email.Text, "Sample product") && strings.Contains(email.Text, "Amount paid: 27.30 USD") &&
			!strings.Contains(email.Text+email.HTML, iban) && !strings.Contains(email.Text+email.HTML, "Send the bank transfer") &&
			!strings.Contains(email.Text+email.HTML, "PRIVATE-TRX-123")
	})
	shop.AssertDatabaseHas("shop_order_notification_attempts", db.Values{"token": lease, "outcome": "unknown"})
	for range 2 {
		admin.PostJSON(orderURL+"/receipt", nil).AssertRedirect(orderURL)
	}
	if err := checkout.SendReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	admin.Get(orderURL).AssertProp("receiptStatus", "Inviato")
	emails.AssertSentTimes[mails.OrderReceipt](2)
	emails.AssertSent(func(m mails.OrderReceipt, email *mail.Email) bool {
		return m.Paid && !m.ManualPayment && email.HasTo(customer.Email) && !strings.Contains(email.Text, iban)
	})

	admin.PutJSON(settings, map[string]any{"revision": 1, "locale": "it", "order_receipt_enabled": true}).AssertRedirect(settings)
	const guestToken = "manual-bank-payment-fixture"
	guestID := place(db.Values{"guest_token": guestToken})
	guestURL := fmt.Sprintf("/en/checkout/receipt/%d", guestID)
	guest := shop.NewBrowser().WithSession(map[string]any{"shop_guest_receipt": guestToken})
	guest.Get(guestURL).AssertProp("order.snapshot.payment.bank.iban", iban)
	guestOrder := fmt.Sprintf("/admin/orders/%d", guestID)
	admin.PostJSON(guestOrder+"/receipt", nil).AssertRedirect(guestOrder)
	admin.PostJSON(guestOrder+"/events", payment).AssertRedirect(guestOrder)
	guest.Get(guestURL).AssertProp("order.payment_status", "paid").AssertPropMissing("order.snapshot.payment.bank")
	shop.AssertDatabaseMissing("shop_order_receipts", db.Values{"order_id": guestID, "kind": mails.Payment})
	if err := checkout.SendReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	emails.AssertSentTimes[mails.OrderReceipt](3)
	emails.AssertSent(func(m mails.OrderReceipt, email *mail.Email) bool {
		return m.OrderID == guestID && m.Paid && !m.ManualPayment && m.CustomerAreaURL == "" &&
			!strings.Contains(email.Text, iban) && !strings.Contains(email.Text, "Send the bank transfer")
	})
}
