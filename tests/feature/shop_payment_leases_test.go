package feature_test

import (
	"context"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"

	"app/services"
	"app/support/checkout"
	"app/support/paymentgateways"
	"app/tests"
)

func TestPaymentLeaseSkipsLockedAttempt(t *testing.T) {
	shop := tests.New(t).FreezeSecond()
	// The usual rollback transaction would keep the claim locked throughout Inspect.
	worker, err := db.Open(db.Config{URL: config.From(shop.Context()).Database.URL}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	ctx := worker.Context(shop.Context())
	now := shop.Now()
	order, attempt, gateway := paymentLeaseFixture(t, ctx, now, "open")
	defer func() {
		if _, err := checkout.PaymentAttempts.WhereEq("id", attempt).Delete(ctx); err != nil {
			t.Error(err)
		}
		if _, err := checkout.Orders.WhereEq("id", order).Delete(ctx); err != nil {
			t.Error(err)
		}
	}()
	lock, err := worker.Pool().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	gateway.beforeInspect = func() {
		var locked int64
		if err := lock.QueryRowContext(ctx, "SELECT id FROM shop_payment_attempts WHERE id=$1 FOR UPDATE", attempt).Scan(&locked); err != nil {
			t.Fatal(err)
		}
	}
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if _, err := checkout.ProgressOnlinePayment(bounded, order); err != nil {
		t.Fatal(err)
	}
	if gateway.beforeInspect != nil || gateway.expires != 0 {
		t.Fatal("a contested attempt must be inspected but not expired")
	}
}

func TestPaymentLeaseExpiresDuringInspection(t *testing.T) {
	shop := tests.New(t).FreezeSecond()
	ctx := shop.Context()
	order, _, gateway := paymentLeaseFixture(t, ctx, shop.Now(), "open")
	gateway.beforeInspect = func() { shop.Travel(time.Minute) }
	if _, err := checkout.ProgressOnlinePayment(ctx, order); err != nil {
		t.Fatal(err)
	}
	if gateway.beforeInspect != nil || gateway.expires != 0 {
		t.Fatal("the expired lease must not authorize cancellation")
	}
}

func TestRefundLeaseAndRetryDeadlineDuringHistory(t *testing.T) {
	shop := tests.New(t).FreezeSecond()
	ctx := shop.Context()
	now := shop.Now()
	order, attempt, gateway := paymentLeaseFixture(t, ctx, now, "paid")
	if err := checkout.PaymentRefunds.Insert(ctx, db.Values{"attempt_id": attempt, "intent_id": "pi_lease",
		"reference": "refund-lease", "requested_at": now.Add(-23*time.Hour + 61*time.Second), "next_check_at": now}); err != nil {
		t.Fatal(err)
	}
	gateway.beforeHistory = func() { shop.Travel(time.Minute) }
	if err := checkout.RecheckOnlinePayment(ctx, order); err != nil {
		t.Fatal(err)
	}
	if gateway.beforeHistory != nil || gateway.refundCreates != 0 {
		t.Fatal("the expired lease must not authorize a refund")
	}
	shop.AssertDatabaseHas("shop_payment_refunds", db.Values{"attempt_id": attempt, "state": "queued"})
	gateway.beforeHistory = func() { shop.Travel(time.Second) }
	if err := checkout.RecheckOnlinePayment(ctx, order); err != nil {
		t.Fatal(err)
	}
	if gateway.beforeHistory != nil || gateway.refundCreates != 0 {
		t.Fatal("the next worker must stop at the retry deadline")
	}
	shop.AssertDatabaseHas("shop_payment_refunds", db.Values{"attempt_id": attempt, "state": "review", "issue": "refund-retry-window"})
}

func paymentLeaseFixture(t *testing.T, ctx context.Context, now time.Time, state string) (int64, int64, *onlineGateway) {
	t.Helper()
	session := paymentgateways.Session{ID: "cs_lease", Reference: "payment-lease", Intent: "pi_lease", State: state, Cents: 1220, Currency: "EUR"}
	gateway := &onlineGateway{sessions: map[string]paymentgateways.Session{session.ID: session}, refunds: map[string]paymentgateways.Refund{}}
	services.From(ctx).PaymentGateways["stripe"] = gateway
	values := db.Values{"provider_id": "stripe", "provider_scope": "acct_fixture:test",
		"reference": session.Reference, "return_url": "https://example.test/receipt", "label": "Test", "currency": session.Currency,
		"amount_cents": session.Cents, "expires_at": now.Add(time.Hour), "created_at": now, "next_check_at": now, "state": state,
		"session_id": session.ID, "intent_id": session.Intent}
	if state == "open" {
		values["cancel_requested_at"] = now
	}
	var order, attempt int64
	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		order, err = checkout.Orders.InsertGetID(ctx, db.Values{"cart_id": 1, "cart_revision": 1, "created_at": now,
			"gross_cents": session.Cents, "snapshot": db.NewJSON(map[string]any{})})
		if err != nil {
			return err
		}
		values["order_id"] = order
		attempt, err = checkout.PaymentAttempts.InsertGetID(ctx, values)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return order, attempt, gateway
}
