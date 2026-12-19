package feature_test

import (
	"fmt"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func TestDashboardSalesHistoryAndOrderQueues(t *testing.T) {
	admin := tests.NewAdmin(t)
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user).TravelTo(time.Date(2026, 10, 29, 10, 0, 0, 0, time.UTC))
	awaiting := catalogID(t, admin, "shop_order_statuses", "role", "awaiting")
	preparing := catalogID(t, admin, "shop_order_statuses", "role", "preparing")
	cancelled := catalogID(t, admin, "shop_order_statuses", "role", "cancelled")
	shipped := catalogID(t, admin, "shop_order_statuses", "role", "shipped")

	type record struct {
		when, currency, status, payment, fulfillment string
		total, display                               int64
	}
	records := []record{
		{"2026-10-22T21:59:59Z", "EUR", "placed", "paid", "shipped", 9000, shipped},
		{"2026-10-22T22:00:00Z", "EUR", "placed", "pending", "pending", 1000, awaiting},
		{"2026-10-25T00:30:00Z", "EUR", "placed", "paid", "preparing", 1100, preparing},
		{"2026-10-25T01:30:00Z", "USD", "placed", "pending", "pending", 1200, awaiting},
		{"2026-10-25T23:00:00Z", "EUR", "cancelled", "pending", "pending", 300, cancelled},
		{"2026-10-28T12:00:00Z", "USD", "placed", "refunded", "shipped", 1500, shipped},
		{"2026-10-28T18:00:00Z", "", "placed", "pending", "pending", 0, awaiting},
		{"2026-10-29T11:00:00Z", "USD", "placed", "paid", "shipped", 5000, shipped},
	}
	var lastOrder, activeOrder int64
	for i, row := range records {
		when, err := time.Parse(time.RFC3339, row.when)
		if err != nil {
			t.Fatal(err)
		}
		id, err := db.Table("shop_orders").InsertGetID(admin.Context(), db.Values{
			"cart_id": i + 1, "cart_revision": 1, "created_at": when,
			"gross_cents": row.total, "display_status_id": row.display,
			"status": row.status, "payment_status": row.payment, "fulfillment_status": row.fulfillment,
			"snapshot": db.NewJSON(map[string]string{"currency": row.currency, "name": "Cliente demo"}),
		})
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			activeOrder = id
		}
		if i == 6 {
			lastOrder = id
		}
	}

	admin.Get("/admin?period=7d").AssertInertia("Admin/Dashboard").AssertPropMissing("mediaSpace").
		AssertProp("overview.orders.total", 8).AssertProp("overview.orders.payment", 2).AssertProp("overview.orders.shipment", 4).
		AssertProp("recentOrders.0.id", lastOrder).AssertProp("recentOrders.0.currency", "EUR").
		AssertProp("sales.time_zone", "Europe/Rome").
		AssertProp("sales.dates", []string{"2026-10-23", "2026-10-24", "2026-10-25", "2026-10-26", "2026-10-27", "2026-10-28", "2026-10-29"}).
		AssertProp("sales.series.0.currency", "EUR").AssertProp("sales.series.0.values", []string{"1000", "0", "1100", "300", "0", "0", "0"}).
		AssertProp("sales.series.1.currency", "USD").AssertProp("sales.series.1.values", []string{"0", "0", "1200", "0", "0", "1500", "0"})
	admin.Get("/admin?period=7d&metric=orders").AssertProp("sales.series.0.values", []string{"1", "0", "2", "1", "0", "2", "0"})
	admin.Get("/admin?period=12m").AssertProp("sales.dates.0", "2025-11").AssertProp("sales.dates.11", "2026-10").
		AssertProp("sales.series.0.values.11", "11400")
	admin.Get("/admin?period=7d&filtered=1").AssertProp("sales.selected", []int64{}).AssertProp("sales.series", []any{})
	filterURL := fmt.Sprintf("/admin?period=7d&filtered=1&metric=orders&status=%d&status=%d&status=%d", awaiting, preparing, awaiting)
	admin.Get(filterURL).AssertProp("sales.selected", []int64{awaiting, preparing}).
		AssertProp("sales.series.0.values", []string{"1", "0", "2", "0", "0", "1", "0"})
	admin.Get("/admin?metric=other").AssertStatus(400)
	admin.Get("/admin?filtered=1&status=invalid").AssertStatus(400)
	admin.Get("/admin?filtered=1&status=99999").AssertStatus(400)

	admin.Get("/admin/orders?work=payment").AssertProp("orders.total", 2).AssertProp("filters.work", "payment")
	admin.Get("/admin/orders?work=shipment").AssertProp("orders.total", 4).AssertProp("filters.work", "shipment")
	admin.Get(fmt.Sprintf("/admin/orders?work=shipment&status_id=%d", preparing)).AssertProp("orders.total", 1)

	admin.PutJSON(fmt.Sprintf("/admin/orders/%d/status/current", activeOrder), map[string]any{
		"status_id": preparing, "commercial_revision": 0, "status_revision": 0,
	}).AssertRedirect(fmt.Sprintf("/admin/orders/%d", activeOrder))
	admin.Get(fmt.Sprintf("/admin?period=7d&metric=orders&status=%d", preparing)).
		AssertProp("sales.series.0.values", []string{"1", "0", "1", "0", "0", "0", "0"})
	admin.PutJSON("/admin/settings/regional", map[string]any{"time_zone": "UTC", "date_format": "ymd", "revision": 0}).
		AssertRedirect("/admin/settings/regional")
	admin.Get("/admin?period=7d").AssertProp("sales.time_zone", "UTC").AssertProp("storeRegional.date_format", "ymd").
		AssertProp("sales.series.0.values", []string{"0", "0", "1400", "0", "0", "0", "0"})
}
