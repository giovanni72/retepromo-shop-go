package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestOrderReferencesFollowStoreYearAndRemainStable(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	owner := createVerifiedCustomer(t, shop, "order-ref@example.test", models.PrivateCustomer)
	stranger := createVerifiedCustomer(t, shop, "other-ref@example.test", models.PrivateCustomer)
	ctx := shop.Context()
	orderAt := func(cartID int64, issued time.Time) int64 {
		t.Helper()
		id, err := db.Table("shop_orders").InsertGetID(ctx, db.Values{
			"cart_id": cartID, "cart_revision": 1, "customer_id": owner.ID,
			"created_at": issued, "gross_cents": 1200, "snapshot": db.NewJSON(map[string]string{"currency": "EUR"}),
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	endOfYear := time.Date(2026, 12, 31, 22, 59, 59, 0, time.UTC)
	first, second := orderAt(1, endOfYear), orderAt(2, endOfYear)
	next := orderAt(3, endOfYear.Add(time.Second))
	shop.AssertDatabaseHas("shop_orders", db.Values{"id": first, "reference": "ORD-2026-1"}).
		AssertDatabaseHas("shop_orders", db.Values{"id": second, "reference": "ORD-2026-2"}).
		AssertDatabaseHas("shop_orders", db.Values{"id": next, "reference": "ORD-2027-1"})
	admin.PutJSON("/admin/settings/regional", map[string]any{"time_zone": "UTC", "date_format": "dmy", "revision": 0}).
		AssertRedirect("/admin/settings/regional")
	remaining := orderAt(4, endOfYear.Add(time.Second))
	shop.AssertDatabaseHas("shop_orders", db.Values{"id": remaining, "reference": "ORD-2026-3"}).
		AssertDatabaseHas("shop_orders", db.Values{"id": next, "reference": "ORD-2027-1"})

	buyer := shop.ActingAs(&owner)
	buyer.Get("/en/account/orders").AssertProp("orders.data.0.reference", "ORD-2026-3")
	buyer.Get("/en/account/orders/ORD-2027-1").AssertProp("order.id", next)
	buyer.Get(fmt.Sprintf("/en/account/orders/%d", next)).AssertProp("order.reference", "ORD-2027-1")
	shop.NewBrowser().ActingAs(&stranger).Get("/en/account/orders/ORD-2027-1").AssertNotFound()
	admin.Get("/admin/orders?q=ord-2027-1").AssertProp("orders.total", 1).
		AssertProp("orders.data.0.reference", "ORD-2027-1")
	admin.Get(fmt.Sprintf("/admin/orders?q=%d", next)).AssertProp("orders.total", 1).
		AssertProp("orders.data.0.reference", "ORD-2027-1")
}

func orderReference(t *testing.T, client *laraveltest.Client, id int64) string {
	t.Helper()
	reference, err := db.Table("shop_orders").WhereEq("id", id).Value[string](client.Context(), "reference")
	if err != nil || !strings.HasPrefix(reference, "ORD-") {
		t.Fatalf("order reference unavailable for %d: %v", id, err)
	}
	return reference
}
