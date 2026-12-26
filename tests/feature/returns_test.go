package feature_test

import (
	"fmt"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/support/cart"
	"app/support/checkout"
	"app/support/paymentgateways"
	"app/tests"
)

func TestReturnsSplitStockManualRefundAndPrivacy(t *testing.T) {
	shop := tests.New(t).FreezeSecond()
	ctx := shop.Context()
	admin := tests.AdminOnSharedDatabase(t, shop)
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	owner := createVerifiedCustomer(t, shop, "customer@example.test", models.PrivateCustomer)
	other := createVerifiedCustomer(t, shop, "other@example.test", models.PrivateCustomer)
	buyer := shop.ActingAs(&owner)
	input := catalogProductData("merce-reso", "RESO-BLU")
	input["status"], input["price"], input["stock"], input["tax_class_id"] = "published", "12,20", 3, catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-reso")
	stamp := shop.Now()
	snapshot := checkout.Snapshot{Name: "Cliente", Email: owner.Email, Currency: "EUR", Payment: checkout.Option{Kind: checkout.BankTransfer}, Shipping: checkout.Option{Fee: cart.Totals{Gross: 610}}, Totals: cart.Totals{Gross: 11590}, Lines: []cart.Line{{Item: cart.Item{ProductID: product, Code: "RESO-BLU", Name: "Maglietta", Quantity: 10}, Image: "/images/resobl.jpg", Discount: 1000, StockManaged: true, Totals: &cart.Totals{Gross: 10980, Tax: 1980, Net: 9000}}}}
	id, err := checkout.Orders.InsertGetID(ctx, db.Values{"cart_id": 1, "cart_revision": 1, "customer_id": owner.ID, "created_at": stamp.Add(-24 * time.Hour), "gross_cents": 11590, "payment_status": "paid", "fulfillment_status": "delivered", "delivered_at": stamp, "display_status_id": catalogID(t, admin, "shop_order_statuses", "role", "delivered"), "snapshot": db.NewJSON(snapshot)})
	if err != nil {
		t.Fatal(err)
	}
	path := "/account/orders/" + orderReference(t, shop, id)
	open := map[string]any{"kind": "return", "reason": "Taglia", "key": "return-test-key-0001", "lines": []map[string]int{{"position": 0, "quantity": 4}}}
	buyer.PostJSON(path+"/returns", open).AssertUnprocessable()
	admin.Get("/admin/settings?section=returns").AssertProp("current.returns.revision", 1)
	admin.PutJSON("/admin/settings", map[string]any{"section": "returns", "returns": map[string]any{"revision": 1, "enabled": true, "partial": true, "photos": true, "notify": true, "address": "Via Test", "reasons": "Taglia", "recipients": "staff@example.test"}}).AssertRedirect("/admin/settings?section=returns")
	shop.NewBrowser().ActingAs(&other).PostJSON(path+"/returns", open).AssertNotFound()
	withPhoto := url.Values{"kind": {"return"}, "reason": {"Taglia"}, "key": {"return-test-key-0001"}, "revision": {"0"}, "lines[0][position]": {"0"}, "lines[0][quantity]": {"4"}}
	buyer.WithoutRedirects().Upload(path+"/returns", withPhoto, webtest.FakeImage("photo", "merce.png", 20, 20)).AssertStatus(302)
	buyer.WithoutRedirects().PostJSON(path+"/returns", open).AssertStatus(302)
	shop.AssertDatabaseCount("shop_returns", 1)
	rid := catalogID(t, admin, "shop_returns", "order_id", id)
	ep := fmt.Sprintf("/admin/returns/%d", rid)
	admin.Get("/admin/returns?search=RESO-BLU").AssertInertia("Admin/Returns/Index").AssertProp("cases.total", 1).AssertProp("returnCount", 1)
	admin.Get("/admin/returns?search=RES-"+fmt.Sprint(rid)+"&stage=closed").AssertProp("cases.total", 0)
	admin.Get(ep).AssertInertia("Admin/Returns/Show").AssertProp("entry.items.0.requested", 4).AssertProp("lineDetails.0.image", "/images/resobl.jpg")
	admin.PostJSON(ep, map[string]any{"action": "note", "version": 1, "message": "Solo negozio"}).AssertRedirect(ep)
	buyer.Get(path).AssertProp("afterSales.available.0", 6).AssertProp("afterSales.events.0.actor", "Cliente").AssertProp("afterSales.events.0.photo", true)
	history, err := checkout.ReturnHistory(ctx, []int64{rid}, false)
	if err != nil || len(history) != 1 {
		t.Fatalf("history %#v %v", history, err)
	}
	shop.AssertDatabaseCount("shop_order_receipts", 2)
	buyer.PostJSON(path+fmt.Sprintf("/returns/%d", rid), map[string]any{"action": "approve", "version": 2}).AssertUnprocessable()
	admin.PostJSON(ep, map[string]any{"action": "approve", "version": 2, "lines": []map[string]int{{"position": 0, "quantity": 3}}}).AssertRedirect(ep)
	buyer.Get(path).AssertProp("afterSales.available.0", 7)
	receive := map[string]any{"action": "receive", "version": 3, "lines": []map[string]int{{"position": 0, "quantity": 1, "resell": 1}}}
	admin.PostJSON(ep, receive).AssertRedirect(ep)
	admin.PostJSON(ep, receive).AssertUnprocessable()
	admin.Get(ep).AssertProp("balance.suggested", 1098).AssertProp("entry.stage", "receiving")
	receive["version"] = 4
	receive["lines"] = []map[string]int{{"position": 0, "quantity": 2, "resell": 1}}
	admin.PostJSON(ep, receive).AssertRedirect(ep)
	admin.Get(ep).AssertProp("balance.suggested", 3294).AssertProp("entry.items.0.tax", 594).AssertProp("entry.items.0.received", 3).AssertProp("entry.items.0.resell", 2)
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 5})
	shop.AssertDatabaseCount("shop_order_stock_movements", 2)
	pay := map[string]any{"action": "manual", "version": 5, "amount": 11591, "reference": "TRX-1234", "method": "Bonifico", "message": "Reso", "paid_on": stamp.Format(time.DateOnly), "confirm": true}
	admin.PostJSON(ep, pay).AssertUnprocessable()
	pay["amount"] = 3294
	admin.PostJSON(ep, pay).AssertRedirect(ep)
	admin.PostJSON(ep, pay).AssertUnprocessable()
	admin.Get(ep).AssertProp("balance.remaining", 8296).AssertProp("entry.stage", "closed")
	admin.Get("/admin/orders").AssertProp("orders.data.0.part_refund", true)
	shop.AssertDatabaseCount("shop_return_refunds", 1)
	shop.AssertDatabaseHas("shop_orders", db.Values{"id": id, "payment_status": "paid", "fulfillment_status": "delivered"})
}

func TestReturnsGuestPhotoAccessAndPermissions(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const token = "guest-example-private-receipt"
	id, err := checkout.Orders.InsertGetID(ctx, db.Values{"cart_id": 1, "cart_revision": 1, "guest_token": token, "created_at": shop.Now(), "gross_cents": 1200, "snapshot": db.NewJSON(checkout.Snapshot{Currency: "EUR", Email: "guest@example.test"})})
	if err != nil {
		t.Fatal(err)
	}
	ep := "/checkout/receipt/" + orderReference(t, shop, id) + "/returns"
	guest := shop.NewBrowser().WithSession(map[string]any{"shop_guest_receipt": token})
	form := url.Values{"kind": {"support"}, "reason": {"Problema"}, "key": {"case-guest-photo-1234"}, "revision": {"0"}}
	shop.Post(ep, form).AssertNotFound()
	guest.WithHeader("Accept", "application/json").Upload(ep, form, webtest.File{Field: "photo", Name: "fake.png", Content: []byte("fake")}).AssertUnprocessable()
	guest.WithoutRedirects().Upload(ep, form, webtest.FakeImage("photo", "return.png", 20, 20)).AssertStatus(302)
	rid := catalogID(t, admin, "shop_returns", "order_id", id)
	event := catalogID(t, admin, "shop_return_events", "return_id", rid)
	guest.Get(fmt.Sprintf("%s/photos/%d", ep, event)).AssertOK().AssertHeader("Content-Type", "image/jpeg")
	shop.NewBrowser().Get(fmt.Sprintf("%s/photos/%d", ep, event)).AssertNotFound()
	admin.Get(fmt.Sprintf("/admin/returns/photos/%d", event)).AssertOK()
	role, err := db.Table("admin_roles").InsertGetID(ctx, db.Values{"name": "Ricezione", "permissions": db.NewJSON([]string{"returns.read", "returns.receive"})})
	if err != nil {
		t.Fatal(err)
	}
	user := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &role }))
	clerk := admin.NewBrowser().ActingAs(&user)
	path := fmt.Sprintf("/admin/returns/%d", rid)
	clerk.Get(path).AssertOK()
	clerk.PostJSON(path, map[string]any{"version": 1, "action": "manual"}).AssertForbidden()
	clerk.PostJSON(path, map[string]any{"version": 1, "action": "approve"}).AssertForbidden()
	admin.PostJSON(path, map[string]any{"version": 1, "action": "ask", "message": "Altre informazioni?"}).AssertRedirect(path)
	guest.WithoutRedirects().PostJSON(ep+fmt.Sprintf("/%d", rid), map[string]any{"version": 2, "action": "message", "message": "Dettagli"}).AssertStatus(302)
	admin.Get(path).AssertProp("entry.stage", "new").AssertProp("events.2.body", "Dettagli")
	admin.PostJSON(path, map[string]any{"version": 3, "action": "close", "message": "Risolto"}).AssertRedirect(path)
	guest.PostJSON(ep+fmt.Sprintf("/%d", rid), map[string]any{"version": 4, "action": "message", "message": "Ancora"}).AssertUnprocessable()
}

func TestReturnsPaidCancellationRequiresFullAmount(t *testing.T) {
	admin := tests.NewAdmin(t).FreezeSecond()
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	ctx := admin.Context()
	snapshot := checkout.Snapshot{Currency: "EUR", Payment: checkout.Option{Kind: checkout.BankTransfer}, Shipping: checkout.Option{Fee: cart.Totals{Gross: 100}}, Totals: cart.Totals{Gross: 1200}}
	order, err := checkout.Orders.InsertGetID(ctx, db.Values{"cart_id": 1, "cart_revision": 1, "created_at": admin.Now().Add(-48 * time.Hour), "gross_cents": 1200, "payment_status": "paid", "snapshot": db.NewJSON(snapshot)})
	if err != nil {
		t.Fatal(err)
	}
	key := "return-cancel-paid"
	admin.WithoutRedirects().PostJSON(fmt.Sprintf("/admin/orders/%d/returns", order), map[string]any{"key": key, "kind": "cancel", "reason": "Annullamento"}).AssertStatus(302)
	ep := fmt.Sprintf("/admin/returns/%d", catalogID(t, admin, "shop_returns", "request_key", key))
	role, err := db.Table("admin_roles").InsertGetID(ctx, db.Values{"name": "Assistenza", "permissions": db.NewJSON([]string{"returns.read", "returns.write"})})
	if err != nil {
		t.Fatal(err)
	}
	operator := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &role }))
	clerk := admin.NewBrowser().ActingAs(&operator)
	clerk.PostJSON(ep, map[string]any{"version": 1, "action": "close", "message": "Richiesta chiusa"}).AssertForbidden()
	admin.PostJSON(ep, map[string]any{"version": 1, "action": "direct"}).AssertRedirect(ep)
	form := map[string]any{"version": 2, "action": "manual", "method": "Bonifico", "reference": "REF-11", "amount": 1100, "paid_on": admin.Now().Format(time.DateOnly), "confirm": true}
	admin.PostJSON(ep, form).AssertUnprocessable()
	form["shipping"] = 100
	form["amount"] = 1200
	admin.PostJSON(ep, form).AssertRedirect(ep)
	admin.AssertDatabaseHas("shop_orders", db.Values{"id": order, "status": "cancelled", "payment_status": "refunded"})
	admin.Get(ep).AssertProp("balance.remaining", 0).AssertProp("entry.stage", "closed")
}

func TestReturnsPaymentAfterCancellationApproval(t *testing.T) {
	admin := tests.NewAdmin(t).FreezeSecond()
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	ctx := admin.Context()
	snapshot := checkout.Snapshot{Currency: "EUR", Payment: checkout.Option{Kind: checkout.BankTransfer}, Totals: cart.Totals{Gross: 1200}}
	order, err := checkout.Orders.InsertGetID(ctx, db.Values{"cart_id": 1, "cart_revision": 1, "created_at": admin.Now(), "gross_cents": 1200, "snapshot": db.NewJSON(snapshot)})
	if err != nil {
		t.Fatal(err)
	}
	key := "late-paid-cancellation"
	admin.WithoutRedirects().PostJSON(fmt.Sprintf("/admin/orders/%d/returns", order), map[string]any{"key": key, "kind": "cancel", "reason": "Annulla"}).AssertStatus(302)
	ep := fmt.Sprintf("/admin/returns/%d", catalogID(t, admin, "shop_returns", "request_key", key))
	admin.PostJSON(ep, map[string]any{"action": "direct", "version": 1}).AssertRedirect(ep)
	admin.Get(ep).AssertProp("entry.stage", "approved")
	var revision int64
	if err := checkout.RecordManualPayment(ctx, order, &user, "BON-555", "", &revision, &revision); err != nil {
		t.Fatal(err)
	}
	admin.Get(ep).AssertProp("entry.stage", "new").AssertProp("balance.paid", 1200)
	admin.PostJSON(ep, map[string]any{"action": "direct", "version": 2}).AssertUnprocessable()
	admin.PostJSON(ep, map[string]any{"action": "direct", "version": 3}).AssertRedirect(ep)
	admin.Get(ep).AssertProp("entry.stage", "refund").AssertProp("balance.suggested", 1200)
	admin.AssertDatabaseCount("shop_return_refunds", 0)
}

func TestReturnsOnlineCancellationAfterFailedRefund(t *testing.T) {
	admin := tests.NewAdmin(t).FreezeSecond()
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	ctx := admin.Context()
	order, _, gateway := paymentLeaseFixture(t, ctx, admin.Now(), "paid")
	snapshot := checkout.Snapshot{Currency: "EUR", Payment: checkout.Option{Kind: checkout.OnlineCheckout, ProviderID: "stripe", ProviderScope: gateway.Scope()}, Totals: cart.Totals{Gross: 1220}}
	_, err := checkout.Orders.WhereEq("id", order).Update(ctx, db.Values{"commercial_revision": 1, "snapshot": db.NewJSON(snapshot), "payment_status": "paid"})
	if err != nil {
		t.Fatal(err)
	}
	key := "returns-payment-hold"
	path := fmt.Sprintf("/admin/orders/%d", order)
	admin.WithoutRedirects().PostJSON(path+"/returns", map[string]any{"key": key, "kind": "cancel", "reason": "Annulla", "revision": 1}).AssertStatus(302)
	ep := fmt.Sprintf("/admin/returns/%d", catalogID(t, admin, "shop_returns", "request_key", key))
	admin.PostJSON(ep, map[string]any{"action": "direct", "version": 1}).AssertRedirect(ep)
	process := func() {
		t.Helper()
		if err := checkout.RunOnlinePayments(ctx); err != nil {
			t.Fatal(err)
		}
	}
	refund := map[string]any{"version": 2, "action": "online", "amount": 1220, "confirm": true}
	admin.PostJSON(ep, refund).AssertRedirect(ep)
	process()
	first := gateway.refunds["re_fixture1"]
	first.State = paymentgateways.RefundFailed
	gateway.refunds[first.ID] = first
	admin.Travel(2 * time.Minute)
	process()
	admin.Get(ep).AssertProp("entry.stage", "refund").AssertProp("balance.remaining", 1220)
	if err := checkout.RememberPaymentEvent(ctx, "stripe", gateway.Scope(), paymentgateways.Event{ID: "rejected-case", IntentID: first.IntentID}); err != nil {
		t.Fatal(err)
	}
	process()
	admin.AssertDatabaseCount("shop_payment_refunds", 1)
	admin.Get("/admin/orders").AssertProp("orders.data.0.can_refund", true).AssertProp("orders.data.0.refund_hold", false)
	refund["version"] = 4
	admin.PostJSON(ep, refund).AssertRedirect(ep)
	process()
	admin.Get("/admin/orders").AssertProp("orders.data.0.can_refund", false).AssertProp("orders.data.0.refund_hold", true)
	admin.Get(path).AssertProp("canRefund", false).AssertProp("returnRefundHold", true)
	second := gateway.refunds["re_fixture2"]
	second.State = paymentgateways.RefundSucceeded
	gateway.refunds[second.ID] = second
	admin.Travel(2 * time.Minute)
	process()
	admin.Get(ep).AssertProp("entry.stage", "closed").AssertProp("balance.refunded", 1220)
	admin.AssertDatabaseHas("shop_orders", db.Values{"id": order, "status": "cancelled", "payment_status": "refunded"})
}

func TestReturnsOnlineMultipleAndUncertain(t *testing.T) {
	shop := tests.New(t).FreezeSecond()
	admin := tests.AdminOnSharedDatabase(t, shop).FreezeSecond()
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	ctx := admin.Context()
	order, _, gateway := paymentLeaseFixture(t, ctx, admin.Now(), "paid")
	snapshot := checkout.Snapshot{Currency: "EUR", Payment: checkout.Option{Kind: checkout.OnlineCheckout, ProviderID: "stripe", ProviderScope: gateway.Scope()}, Totals: cart.Totals{Gross: 1220}}
	_, err := checkout.Orders.WhereEq("id", order).Update(ctx, db.Values{"guest_token": "returns-paid-guest", "commercial_revision": 1, "snapshot": db.NewJSON(snapshot), "payment_status": "paid", "fulfillment_status": "delivered", "display_status_id": catalogID(t, admin, "shop_order_statuses", "role", "delivered"), "status_revision": 1})
	if err != nil {
		t.Fatal(err)
	}
	guest := shop.NewBrowser().WithSession(map[string]any{"shop_guest_receipt": "returns-paid-guest"})
	statusPath := "/checkout/receipt/" + orderReference(t, shop, order) + "/payment-status"
	refund := func(i, amount int) string {
		t.Helper()
		key := fmt.Sprintf("refund-example-%d", i)
		admin.WithoutRedirects().PostJSON(fmt.Sprintf("/admin/orders/%d/returns", order), map[string]any{"key": key, "kind": "refund", "reason": "Compensazione", "revision": 1}).AssertStatus(302)
		rid := catalogID(t, admin, "shop_returns", "request_key", key)
		ep := fmt.Sprintf("/admin/returns/%d", rid)
		admin.PostJSON(ep, map[string]any{"action": "direct", "version": 1}).AssertRedirect(ep)
		form := map[string]any{"action": "online", "amount": amount, "version": 2, "confirm": true, "message": "Compensazione concordata"}
		admin.PostJSON(ep, form).AssertRedirect(ep)
		admin.PostJSON(ep, form).AssertUnprocessable()
		if err := checkout.RunOnlinePayments(ctx); err != nil {
			t.Fatal(err)
		}
		return ep
	}
	for i, amount := range []int{200, 600} {
		ep := refund(i, amount)
		guest.GetJSON(statusPath).AssertOK().AssertJSONPath("attempt", "paid").AssertJSONPath("refund", "")
		key := fmt.Sprintf("re_fixture%d", i+1)
		r := gateway.refunds[key]
		if r.Cents != int64(amount) {
			t.Fatalf("refund %d: %#v", i, r)
		}
		for range 2 {
			if err := checkout.RememberPaymentEvent(ctx, "stripe", gateway.Scope(), paymentgateways.Event{ID: "event-" + key, IntentID: r.IntentID, RefundID: key}); err != nil {
				t.Fatal(err)
			}
		}
		r.State = paymentgateways.RefundSucceeded
		gateway.refunds[key] = r
		admin.Travel(2 * time.Minute)
		if err := checkout.RunOnlinePayments(ctx); err != nil {
			t.Fatal(err)
		}
		admin.Get(ep).AssertProp("entry.stage", "closed")
	}
	gateway.refunds["re_other"] = paymentgateways.Refund{ID: "re_other", Cents: 420, Currency: "EUR", IntentID: "pi_lease", State: "succeeded"}
	ep := refund(3, 420)
	admin.Get(ep).AssertProp("entry.stage", "review").AssertProp("balance.reserved", 420)
	if gateway.refundCreates != 2 {
		t.Fatal("unexpected external refund")
	}
	gateway.refunds["re_wrong"] = paymentgateways.Refund{ID: "re_wrong", Cents: 420, Currency: "EUR", IntentID: "pi_another", State: "succeeded"}
	admin.PostJSON(ep, map[string]any{"action": "recheck", "confirm": true, "reference": "re_wrong", "version": 4}).AssertRedirect(ep)
	if err := checkout.RunOnlinePayments(ctx); err != nil {
		t.Fatal(err)
	}
	admin.Get(ep).AssertProp("entry.stage", "review").AssertProp("balance.reserved", 420)
	admin.PostJSON(ep, map[string]any{"action": "recheck", "confirm": true, "reference": "re_unknown", "version": 6}).AssertRedirect(ep)
	if err := checkout.RunOnlinePayments(ctx); err != nil {
		t.Fatal(err)
	}
	admin.Get(ep).AssertProp("entry.stage", "review").AssertProp("balance.reserved", 420)
	admin.PostJSON(ep, map[string]any{"action": "recheck", "confirm": true, "reference": "re_other", "version": 8}).AssertRedirect(ep)
	if err := checkout.RunOnlinePayments(ctx); err != nil {
		t.Fatal(err)
	}
	admin.Get(ep).AssertProp("entry.stage", "closed").AssertProp("balance.remaining", 0)
	admin.AssertDatabaseHas("shop_orders", db.Values{"id": order, "status": "placed", "fulfillment_status": "delivered", "payment_status": "refunded"})
	admin.AssertDatabaseCount("shop_order_stock_movements", 0)
	if gateway.refundCreates != 2 {
		t.Fatal("checking an existing refund must never create a new one")
	}
}
