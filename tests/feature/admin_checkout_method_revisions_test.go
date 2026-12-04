package feature_test

import (
	"fmt"
	"maps"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/support/checkout"
	"app/support/fiscal"
	"app/tests"
)

func withMethodRevisions(t *testing.T, client *laraveltest.Client, input map[string]any) map[string]any {
	t.Helper()
	revisions, err := checkout.LoadMethodRevisions(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings, err := fiscal.Load(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{
		"shipping_revision": revisions.Shipping, "payment_revision": revisions.Payment,
		"currency": settings.Currency, "price_mode": settings.PriceMode,
	}
	maps.Copy(fields, input)
	return fields
}

func TestCheckoutMethodEditorsRejectStaleChangesAcrossMethodFamilies(t *testing.T) {
	admin := tests.NewAdmin(t)
	user := admin.Create(factories.User.State(factories.Admin))
	first := admin.NewBrowser().ActingAs(&user)
	second := admin.NewBrowser().ActingAs(&user)
	const methods = "/admin/catalog/checkout-methods"
	const outdated = "La configurazione del metodo è cambiata. Ricarica la pagina prima di proseguire."

	courier := map[string]any{"name": "Corriere revisione", "kind": "courier", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"},
		"name_en": "Courier", "instructions_en": nil}
	first.PostJSON(methods, courier).AssertUnprocessable().AssertJSONPath("errors.method_revision.0", outdated)
	first.PostJSON(methods, withMethodRevisions(t, admin, courier)).AssertRedirect(methods)
	id := catalogID(t, admin, "shop_checkout_methods", "name", courier["name"])
	path := fmt.Sprintf("%s/%d", methods, id)
	snapshot := second.Get(methods).AssertInertia("Admin/Checkout/Methods").
		Prop[checkout.MethodRevisions]("methodRevisions")
	stale := withMethodRevisions(t, admin, courier)
	current := withMethodRevisions(t, admin, courier)
	current["countries"], current["name_en"] = []string{"IT", "FR"}, nil
	first.PutJSON(path, current).AssertRedirect(methods)
	first.Get(methods).AssertProp("methodRevisions.payment_revision", snapshot.Payment)
	admin.AssertDatabaseHas("shop_checkout_destinations", db.Values{"method_id": id, "country": "FR"})

	stale["name"] = "Scrittura obsoleta"
	second.PutJSON(path, stale).AssertUnprocessable().AssertJSONPath("errors.method_revision.0", outdated)
	second.DeleteJSON(path, stale).AssertUnprocessable().AssertJSONPath("errors.method_revision.0", outdated)
	admin.AssertDatabaseHas("shop_checkout_methods", db.Values{"id": id, "name": courier["name"], "name_en": "", "instructions_en": ""})

	// A shipping-only change must leave a previously opened payment form valid.
	payment := map[string]any{"name": "Contrassegno revisione", "kind": "cash_on_delivery", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "payment_revision": snapshot.Payment}
	second.PostJSON(methods, withMethodRevisions(t, admin, payment)).AssertRedirect(methods)
	transfer := withMethodRevisions(t, admin, courier)
	transfer["kind"], transfer["countries"], transfer["payment_revision"] = "cash_on_delivery", []string{}, snapshot.Payment
	first.PutJSON(path, transfer).AssertUnprocessable().AssertJSONPath("errors.method_revision.0", outdated)
	afterPayment := first.Get(methods).Prop[checkout.MethodRevisions]("methodRevisions")
	transfer["payment_revision"] = afterPayment.Payment
	first.PutJSON(path, transfer).AssertRedirect(methods)
	afterTransfer := first.Get(methods).Prop[checkout.MethodRevisions]("methodRevisions")
	if afterTransfer.Shipping <= afterPayment.Shipping || afterTransfer.Payment <= afterPayment.Payment {
		t.Fatal("moving a method must advance both revisions")
	}
	admin.AssertDatabaseMissing("shop_checkout_destinations", db.Values{"method_id": id})

	fresh := withMethodRevisions(t, admin, courier)
	fresh["kind"], fresh["countries"] = "cash_on_delivery", []string{}
	if _, err := fiscal.SettingsTable.WhereEq("id", 1).Update(admin.Context(), db.Values{"price_mode": "exclusive"}); err != nil {
		t.Fatal(err)
	}
	first.PutJSON(path, fresh).AssertUnprocessable().AssertJSONPath("errors.method_revision.0", outdated)
	first.DeleteJSON(path, withMethodRevisions(t, admin, nil)).AssertRedirect(methods)
	admin.AssertDatabaseMissing("shop_checkout_methods", db.Values{"id": id})
}
