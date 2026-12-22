package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/database/factories"
	"app/support/checkout"
	"app/tests"
)

func TestZeroTotalOrderCanShipWithoutPaymentAfterPreparation(t *testing.T) {
	admin := tests.NewAdmin(t)
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	id, err := db.Table("shop_orders").InsertGetID(admin.Context(), db.Values{
		"cart_id": 1, "cart_revision": 1, "created_at": date.Now(admin.Context()), "gross_cents": 0,
		"snapshot": db.NewJSON(checkout.Snapshot{Currency: "EUR", Payment: checkout.Option{Kind: checkout.BankTransfer}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/orders/%d", id)
	endpoint := path + "/events"
	admin.PostJSON(endpoint, map[string]any{"action": "preparation", "confirm": true, "commercial_revision": 0, "status_revision": 0,
		"tracking_revision": 0, "request_key": "11111111111111111111111111111111"}).AssertRedirect(path)
	shipment := map[string]any{"action": "shipment", "confirm": true, "commercial_revision": 0, "status_revision": 1,
		"tracking_revision": 0, "request_key": "22222222222222222222222222222222"}
	admin.PostJSON(endpoint, shipment).AssertUnprocessable().AssertJSONPath("errors.tracking_carrier.0", "Compila questo campo.")
	shipment["tracking_carrier"] = "Corriere demo"
	delete(shipment, "commercial_revision")
	admin.PostJSON(endpoint, shipment).AssertUnprocessable().AssertInvalid("commercial_revision")
	shipment["commercial_revision"] = 0
	admin.PostJSON(endpoint, shipment).AssertRedirect(path)
	admin.AssertDatabaseHas("shop_orders", db.Values{"id": id, "payment_status": "pending", "fulfillment_status": "shipped"})
	admin.AssertDatabaseCount("shop_order_events", 2)
	closeOrder := map[string]any{"status_id": catalogID(t, admin, "shop_order_statuses", "role", "completed"), "status_revision": 2, "commercial_revision": 0}
	admin.PutJSON(path+"/status/current", closeOrder).AssertUnprocessable()
	admin.PostJSON(endpoint, map[string]any{"action": "delivery", "confirm": true, "commercial_revision": 0, "status_revision": 2, "tracking_revision": 0, "request_key": "33333333333333333333333333333333"}).AssertRedirect(path)
	closeOrder["status_revision"] = 3
	admin.PutJSON(path+"/status/current", closeOrder).AssertRedirect(path)
	admin.PostJSON(endpoint, map[string]any{"action": "payment", "confirm": true, "commercial_revision": 0, "status_revision": 4, "payment_reference": "zero"}).AssertUnprocessable()
	admin.Get(path).AssertProp("order.display_status.role", "completed").AssertProp("order.fulfillment_status", "delivered")
	admin.PutJSON(path+"/status/current", closeOrder).AssertUnprocessable()
}

func TestNativeOrderOperationsRestoreInvalidInputAndRejectStaleState(t *testing.T) {
	admin := tests.NewAdmin(t)
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	id, err := db.Table("shop_orders").InsertGetID(admin.Context(), db.Values{
		"cart_id": 1, "cart_revision": 1, "created_at": date.Now(admin.Context()), "gross_cents": 1220,
		"snapshot": db.NewJSON(checkout.Snapshot{Currency: "EUR", Payment: checkout.Option{Kind: checkout.CashOnDelivery}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/orders/%d", id)
	page := path + "?operation=preparation"
	res := admin.Get(page).AssertProp("orderForms.operation", "preparation")
	key := res.Prop[string]("orderForms.event_key")
	form := url.Values{
		"action": {"preparation"}, "reason": {"Ordine pronto per la lavorazione"}, "native_form": {fmt.Sprintf("event:%d", id)},
		"status_revision": {"0"}, "tracking_revision": {"0"}, "commercial_revision": {"0"}, "request_key": {key},
	}
	admin.From(page).WithoutRedirects().Post(path+"/events", form).AssertRedirect(page)
	admin.Get(page).AssertProp("orderForms.failed", "event").AssertProp("orderForms.event_key", key).
		AssertProp("orderForms.input.reason", "Ordine pronto per la lavorazione").
		AssertProp("orderForms.errors.confirm", "Conferma l’operazione.").
		AssertProp("orderForms.stale", false)
	form.Set("confirm", "true")
	admin.From(page).Post(path+"/events", form).AssertRedirect(path)
	admin.From(page).Post(path+"/events", form).AssertRedirect(path)
	admin.AssertDatabaseCount("shop_order_events", 1)

	form.Set("action", "shipment")
	form.Set("tracking_carrier", "Corriere demo")
	form.Set("reason", "Lasciare al magazzino")
	page = path + "?operation=shipment"
	form.Set("request_key", admin.Get(page).Prop[string]("orderForms.event_key"))
	admin.From(page).WithoutRedirects().Post(path+"/events", form).AssertRedirect(page)
	admin.Get(page).AssertProp("orderForms.stale", true).
		AssertProp("orderForms.input.tracking_carrier", "Corriere demo").
		AssertProp("orderForms.input.reason", "Lasciare al magazzino")
	admin.AssertDatabaseHas("shop_orders", db.Values{"id": id, "fulfillment_status": "preparing"})

	form.Set("status_revision", "1")
	admin.From(page).Post(path+"/events", form).AssertRedirect(path)
	noteKey := admin.Get(path).Prop[string]("orderForms.note_key")
	note := url.Values{"request_key": {noteKey}, "native_form": {fmt.Sprintf("note:%d", id)}, "body": {" "}}
	admin.From(path).WithoutRedirects().Post(path+"/notes", note).AssertRedirect(path)
	admin.Get(path).AssertProp("orderForms.failed", "note").AssertProp("orderForms.note_key", noteKey).
		AssertProp("orderForms.errors.body", "Compila questo campo.").
		AssertProp("orderForms.stale", false)
	note.Set("body", "Nota disponibile solo in amministrazione")
	admin.From(path).Post(path+"/notes", note).AssertRedirect(path)
	admin.From(path).Post(path+"/notes", note).AssertRedirect(path)
	admin.AssertDatabaseCount("shop_order_events", 3)
	admin.AssertDatabaseHas("shop_order_events", db.Values{
		"order_id": id, "action": "note", "note": "Nota disponibile solo in amministrazione", "request_key": noteKey,
	})
}
