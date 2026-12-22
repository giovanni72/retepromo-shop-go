package feature_test

import (
	"fmt"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func TestAdminOrderArchiveFiltersSnapshotAndPaginatesInNumericReferenceOrder(t *testing.T) {
	admin := tests.NewAdmin(t)
	const archive = "/admin/orders"
	admin.Get(archive + "?customer=ada").AssertRedirect("/admin/login")
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := admin.Context()

	awaiting := catalogID(t, admin, "shop_order_statuses", "role", "awaiting")
	shipped := catalogID(t, admin, "shop_order_statuses", "role", "shipped")
	cancelled := catalogID(t, admin, "shop_order_statuses", "role", "cancelled")
	const ada = "Ada Rossi"
	start := time.Date(2026, 10, 24, 22, 0, 0, 0, time.UTC)
	end := start.Add(25 * time.Hour)
	cart := 0
	insert := func(name string, at time.Time, cents int64, status, payment, fulfillment string, display int64) int64 {
		t.Helper()
		cart++
		id, err := db.Table("shop_orders").InsertGetID(ctx, db.Values{
			"cart_id": cart, "cart_revision": 1, "created_at": at, "gross_cents": cents, "display_status_id": display,
			"status": status, "payment_status": payment, "fulfillment_status": fulfillment,
			"snapshot": db.NewJSON(map[string]string{"currency": "EUR", "name": name, "email": fmt.Sprintf("ordine%d@example.test", cart)}),
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	before := insert(ada, start.Add(-time.Second), 1234, "placed", "paid", "shipped", shipped)
	inDay := insert(ada, start, 1234, "placed", "pending", "pending", awaiting)
	late := insert(ada, end.Add(-time.Second), 2999, "placed", "paid", "shipped", shipped)
	after := insert(ada, end, 100, "placed", "pending", "pending", awaiting)
	ended := insert("Annullato", start, 2222, "cancelled", "pending", "pending", cancelled)
	const largeTotal = 1_234_567_890_100
	for i := 0; i < 7; i++ {
		insert("Ordine ricorrente", end.Add(time.Duration(i)*time.Minute), largeTotal, "placed", "pending", "pending", awaiting)
	}

	admin.Get(archive+"?date=2026-10-25&customer=ada&sort=created&dir=asc").
		AssertProp("orders.total", 2).AssertProp("orders.data.0.id", inDay).AssertProp("orders.data.1.id", late)
	admin.Get(archive+"?customer=ORDINE2%40example.test&date=2026-10-25&payment=pending&fulfillment=pending&total=12%2C34").
		AssertProp("orders.total", 1).AssertProp("orders.data.0.id", inDay).
		AssertProp("orders.data.0.status_revision", 0).AssertProp("orders.data.0.commercial_revision", 0).AssertProp("orders.data.0.tracking_revision", 0).AssertProp("orders.data.0.customer_email", "ordine2@example.test").AssertProp("orders.data.0.account_type", "unlinked")
	admin.Get(archive+"?customer=ada&total=12.34&total_op=gt&payment=paid&fulfillment=shipped").
		AssertProp("orders.total", 1).AssertProp("orders.data.0.id", late)
	admin.Get(archive+"?customer=ada&total=12.34&total_op=lt").
		AssertProp("orders.total", 1).AssertProp("orders.data.0.id", after)
	admin.Get(archive+"?total=12345678901.00").AssertProp("orders.total", 7)
	admin.Get(archive+"?fulfillment=unshipped").AssertProp("orders.total", 1).AssertProp("orders.data.0.id", ended)
	admin.Get(archive+"?customer=%25").AssertProp("orders.total", 0)
	admin.Get(fmt.Sprintf("%s?q=%d", archive, before)).AssertProp("orders.data.0.id", before)
	admin.Get(fmt.Sprintf("%s?reference=%d", archive, before)).AssertProp("orders.data.0.id", before)

	first := admin.Get(archive+"?reference=ORD-2026&sort=reference&dir=asc&per_page=10").
		AssertProp("orders.total", 12).AssertProp("orders.data.1.id", inDay).
		AssertProp("orders.data.9.reference", "ORD-2026-10")
	next, err := url.Parse(first.Prop[string]("orders.next_page_url"))
	if err != nil {
		t.Fatal(err)
	}
	admin.Get(next.RequestURI()).AssertProp("filters.reference", "ORD-2026").AssertProp("orders.current_page", 2).
		AssertProp("orders.data.0.reference", "ORD-2026-11")
	admin.Get(archive+"?page=9223372036854775807&sort=reference&dir=asc").
		AssertProp("filters.per_page", "10").AssertProp("orders.current_page", 2).
		AssertProp("orders.data.1.reference", "ORD-2026-12")

	admin.Get(archive+"?date=2026-02-29&total=92233720368547758.08&sort=unsafe&per_page=500").
		AssertUnprocessable().AssertProp("orders.total", 0).AssertProp("filters.date", "2026-02-29").
		AssertProp("filterIssues.date.0", "Scegli una data valida.").
		AssertProp("filterIssues.total.0", "Inserisci un importo valido con al massimo due decimali.").
		AssertProp("filterIssues.sort.0", "Scegli una colonna valida per l’ordinamento.").
		AssertProp("filterIssues.per_page.0", "Scegli un numero di ordini per pagina disponibile.")

	admin.Get(archive+"?payment=not_due").AssertProp("orders.total", 1).AssertProp("orders.data.0.id", ended)
	insert("Omaggio", end, 0, "placed", "pending", "pending", awaiting)
	admin.Get(archive+"?payment=not_due").AssertProp("orders.total", 2)
	admin.Get(archive+"?payment=pending").AssertProp("orders.total", 9)
	admin.Get(archive+"?payment=pending&status=cancelled").AssertProp("orders.total", 0)
}
