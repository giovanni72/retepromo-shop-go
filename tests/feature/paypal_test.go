package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"testing"
	"time"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/services"
	"app/support/checkout"
	pg "app/support/paymentgateways"
	"app/tests"
	"go.laravel.com/db"
)

type paypalFixture struct {
	*onlineGateway
	captures int
	lose     bool
}

func (g *paypalFixture) Create(ctx context.Context, c pg.Charge) (pg.Session, error) {
	s, err := g.onlineGateway.Create(ctx, c)
	s.URL = "https://www.sandbox.paypal.com/checkoutnow?token=" + s.ID
	g.sessions[s.ID] = s
	return s, err
}
func (g *paypalFixture) Capture(ctx context.Context, id, ref string) (pg.Session, error) {
	s := g.sessions[id]
	if ref != s.Reference || s.State != pg.Approved {
		return pg.Session{}, errors.New("unexpected capture")
	}
	g.captures++
	s.Intent = "CAP"
	s.State = pg.Paid
	g.sessions[id] = s
	if g.lose {
		return pg.Session{}, errors.New("lost response")
	}
	return s, nil
}
func (g *paypalFixture) Event(body []byte, signature string, _ time.Time) (pg.Event, error) {
	var headers map[string]string
	var event pg.Event
	if json.Unmarshal([]byte(signature), &headers) != nil || len(headers) != 5 || headers["transmission_sig"] != "signed" || json.Unmarshal(body, &event) != nil {
		return event, pg.ErrInvalidEvent
	}
	return event, nil
}
func TestPayPalCheckout(t *testing.T) {
	for _, scenario := range []string{"guest", "registered", "lost", "mismatch", "cancel", "pending", "expired", "external-refund", "admin-refund", "partial", "reversal", "no-webhook", "return", "lease-lost", "cancel-race", "uncertain", "pending-complete"} {
		t.Run(scenario, func(t *testing.T) {
			shop := tests.New(t).FreezeSecond()
			admin := tests.AdminOnSharedDatabase(t, shop)
			owner := admin.Create(factories.User.State(factories.Admin))
			admin = admin.ActingAs(&owner)
			const methods = "/admin/catalog/checkout-methods"
			admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": true})).AssertRedirect(methods)
			admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Corriere", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)

			g := &paypalFixture{onlineGateway: &onlineGateway{sessions: map[string]pg.Session{}, refunds: map[string]pg.Refund{}}, lose: scenario == "lost"}
			ctx := shop.Context()
			services.From(ctx).PaymentGateways[shopmodules.PayPal] = g
			services.From(admin.Context()).PaymentGateways[shopmodules.PayPal] = g
			payment, err := checkout.Methods.InsertGetID(ctx, db.Values{"name": "PayPal", "kind": checkout.OnlineCheckout, "provider_id": shopmodules.PayPal, "fee_kind": checkout.Fixed, "sort_order": 51})
			if err != nil {
				t.Fatal(err)
			}
			method := map[string]any{"name": "PayPal", "kind": "online_checkout", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0"}
			admin.PutJSON(fmt.Sprintf("%s/%d", methods, payment), withMethodRevisions(t, admin, method)).AssertRedirect(methods)
			input := catalogProductData("merce-ospite", "MERCE-OSPITE")
			taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
			input["status"], input["price"], input["stock"], input["tax_class_id"] = "published", "12,20", 2, taxClass
			admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
			product := catalogID(t, admin, "catalog_products", "slug", "merce-ospite")

			shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Corriere")
			browser := shop
			endpoint := "/checkout/guest-orders"
			preview := fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", shipping, payment)
			if scenario == "registered" {
				customer := createVerifiedCustomer(t, shop, "paypal@test.example", "private")
				browser = shop.ActingAs(&customer)
				address, err := db.Table("customer_addresses").InsertGetID(ctx, db.Values{"customer_id": customer.ID, "label": "Casa", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_postal": "00100", "shipping_city": "Roma"})
				if err != nil {
					t.Fatal(err)
				}
				browser.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/cart?country=IT")
				saveCheckoutForAddress(t, browser, address)
				preview += fmt.Sprintf("&address=%d", address)
				endpoint = "/checkout/orders"
			} else {
				shop.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/cart?country=IT")
				details := map[string]any{
					"kind":     "private",
					"contact":  map[string]string{"email": "guest-order@example.test", "first_name": "Ada", "last_name": "Rossi"},
					"shipping": map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"},
				}
				shop.PostJSON("/checkout/guest-details", details).AssertRedirect("/checkout")

			}
			token := browser.Get(preview).Prop[string]("reviewToken")
			browser.WithoutRedirects().PostJSON(endpoint, map[string]any{"review_token": token, "confirm": true}).AssertStatus(302).AssertHeader("Location", "https://www.sandbox.paypal.com/checkoutnow?token=cs_test_1")
			if g.charge.Shipping == nil || g.charge.Shipping.Street != "Via Roma" {
				t.Fatal("missing shipping")
			}
			dest, err := url.Parse(g.charge.ReturnURL)
			if err != nil {
				t.Fatal(err)
			}
			browser.Get(dest.Path).AssertOK()
			if scenario == "registered" {
				shop.NewBrowser().WithoutRedirects().Get(dest.Path).AssertRedirect("/login")
			} else {
				shop.NewBrowser().Get(dest.Path).AssertStatus(404)
			}
			session := g.sessions["cs_test_1"]
			session.State = pg.Approved
			session.URL = ""
			if scenario == "mismatch" {
				session.Cents++
			}
			if scenario == "pending" || scenario == "pending-complete" {
				session.State = pg.Processing
				session.Intent = "CAP"
			}
			if scenario == "expired" {
				shop.Travel(3 * time.Hour)
			}
			if scenario == "cancel" {
				if _, err := checkout.PaymentAttempts.WhereEq("session_id", session.ID).Update(ctx, db.Values{"cancel_requested_at": shop.Now()}); err != nil {
					t.Fatal(err)
				}
			}
			g.sessions[session.ID] = session
			if scenario == "lease-lost" {
				g.beforeInspect = func() { shop.Travel(time.Minute) }
			}
			if scenario == "cancel-race" {
				g.beforeInspect = func() {
					if _, err := checkout.PaymentAttempts.WhereEq("session_id", session.ID).Update(ctx, db.Values{"cancel_requested_at": shop.Now()}); err != nil {
						t.Fatal(err)
					}
				}
			}
			if scenario == "uncertain" {
				if _, err := checkout.PaymentAttempts.WhereEq("session_id", session.ID).Update(ctx, db.Values{"cancel_requested_at": shop.Now(), "capture_requested_at": shop.Now()}); err != nil {
					t.Fatal(err)
				}
			}
			path := "/api/payments/payment-paypal/webhook"
			event := pg.Event{ID: "event", SessionID: session.ID}
			shop.PostJSON(path, event).AssertStatus(400)
			send := func(e pg.Event, status int) {
				shop.WithHeader("Paypal-Auth-Algo", "algo").WithHeader("Paypal-Cert-Url", "url").WithHeader("Paypal-Transmission-Id", "fixture").WithHeader("Paypal-Transmission-Time", "now").WithHeader("Paypal-Transmission-Sig", "signed").PostJSON(path, e).AssertStatus(status)
			}
			send(pg.Event{ID: "early", SessionID: "unbound"}, 503)
			if scenario == "return" {
				browser.WithoutRedirects().PostJSON(dest.Path+"/payment", map[string]any{"refresh": true}).AssertStatus(302)
			} else if scenario == "no-webhook" {
				shop.Travel(2 * time.Minute)
			} else {
				send(event, 204)
				send(event, 204)
				shop.AssertDatabaseCount("shop_payment_events", 1)
			}
			if scenario == "lease-lost" || scenario == "cancel-race" {
				attempt, e := checkout.PaymentAttempts.WhereEq("session_id", session.ID).First[checkout.PaymentAttempt](ctx)
				if e != nil {
					t.Fatal(e)
				}
				_, err = checkout.ProgressOnlinePayment(ctx, attempt.OrderID)
			} else {
				err = checkout.RunOnlinePayments(ctx)
			}
			if scenario == "lost" {
				if err == nil {
					t.Fatal("expected timeout")
				}
				shop.Travel(2 * time.Minute)
				err = checkout.RunOnlinePayments(ctx)
			}
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "mismatch" {
				session.Cents--
				g.sessions[session.ID] = session
				send(pg.Event{ID: "late-approval", SessionID: session.ID}, 204)
				if err := checkout.RunOnlinePayments(ctx); err != nil {
					t.Fatal(err)
				}
			}
			want := "paid"
			captures := 1
			switch scenario {
			case "cancel", "expired":
				want = "expired"
				captures = 0
			case "mismatch", "uncertain":
				want = "review"
				captures = 0
			case "pending", "pending-complete", "lease-lost", "cancel-race":
				want = "processing"
				captures = 0
			}
			shop.AssertDatabaseHas("shop_payment_attempts", db.Values{"session_id": session.ID, "state": want})
			if g.captures != captures {
				t.Fatalf("captures %d", g.captures)
			}
			if scenario == "pending-complete" {
				session.State = pg.Paid
				g.sessions[session.ID] = session
				send(pg.Event{ID: "confirmed", SessionID: session.ID}, 204)
				if err := checkout.RunOnlinePayments(ctx); err != nil {
					t.Fatal(err)
				}
				shop.AssertDatabaseHas("shop_orders", db.Values{"payment_status": "paid"})
				if g.captures != 0 {
					t.Fatal("captured twice")
				}
			}
			if scenario == "reversal" {
				send(pg.Event{ID: "reversed", IntentID: "CAP", Reversal: true}, 204)
				shop.AssertDatabaseHas("shop_payment_refunds", db.Values{"issue": "capture-reversed", "state": "review"})
			}
			if scenario == "admin-refund" {
				order, err := checkout.Orders.First[checkout.Order](ctx)
				if err != nil {
					t.Fatal(err)
				}
				for range 2 {
					if err := checkout.RequestOnlineRefund(ctx, order.ID, order.StatusRevision, owner.ID, "Test rimborso"); err != nil {
						t.Fatal(err)
					}
					if err := checkout.RunOnlinePayments(ctx); err != nil {
						t.Fatal(err)
					}
				}
				if g.refundCreates != 1 {
					t.Fatal(g.refundCreates)
				}
				shop.AssertDatabaseHas("shop_payment_refunds", db.Values{"state": "pending", "admin_id": owner.ID})
			}
			if scenario == "external-refund" || scenario == "partial" {
				if scenario == "partial" {
					session.Cents--
				}
				g.refunds["REF"] = pg.Refund{ID: "REF", IntentID: "CAP", State: pg.RefundSucceeded, Currency: session.Currency, Cents: session.Cents}
				send(pg.Event{ID: "refund", IntentID: "CAP", RefundID: "REF"}, 204)
				if err := checkout.RunOnlinePayments(ctx); err != nil {
					t.Fatal(err)
				}
				if scenario == "partial" {
					shop.AssertDatabaseHas("shop_payment_refunds", db.Values{"state": "review"})
				} else {
					shop.AssertDatabaseHas("shop_orders", db.Values{"payment_status": "refunded"})
				}
			}
		})
	}
}
