package feature_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/support/fiscal"
	"app/tests"
)

func withFiscalRevision(t *testing.T, client *laraveltest.Client, input map[string]any) map[string]any {
	t.Helper()
	settings, err := fiscal.Load(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{"fiscal_revision": settings.Revision}
	maps.Copy(fields, input)
	return fields
}

func TestFiscalEditorsRejectStaleSubmissionsAcrossTaxesAndDestinations(t *testing.T) {
	client := tests.NewAdmin(t)
	user := client.Create(factories.User.State(factories.Admin))
	taxEditor := client.NewBrowser().ActingAs(&user)
	checkoutEditor := client.NewBrowser().ActingAs(&user)
	const taxes = "/admin/catalog/taxes"
	const methods = "/admin/catalog/checkout-methods"
	baseRevision := taxEditor.Get(taxes).AssertOK().Prop[int64]("settings.revision")
	initialGuest := checkoutEditor.Get(methods).AssertProp("settings.revision", baseRevision).
		Prop[bool]("checkoutSettings.guest_enabled")

	const outdated = "La configurazione fiscale è cambiata. Ricarica la pagina prima di salvare."
	rate := map[string]any{"name": "IVA coordinata", "percentage": "7,25", "active": true}
	taxEditor.PostJSON(taxes+"/rates", rate).AssertUnprocessable().AssertJSONPath("errors.fiscal_revision.0", outdated)
	taxEditor.Get(taxes).AssertProp("settings.revision", baseRevision)
	rate["fiscal_revision"] = baseRevision
	taxEditor.PostJSON(taxes+"/rates", rate).AssertRedirect(taxes)
	rateID := catalogID(t, client, "catalog_tax_rates", "name", "IVA coordinata")
	afterRate := taxEditor.Get(taxes).Prop[int64]("settings.revision")
	if afterRate <= baseRevision {
		t.Fatal("tax rate creation did not advance the fiscal revision")
	}
	client.AssertDatabaseMissing("operation_events", db.Values{"resource": "catalog_tax_settings", "administrator_id": user.ID})

	countries := map[string]any{"countries": []string{"DE", "FR"}, "guest_enabled": !initialGuest, "fiscal_revision": baseRevision}
	checkoutEditor.PutJSON(methods+"/settings", countries).AssertUnprocessable().AssertJSONPath("errors.fiscal_revision.0", outdated)
	checkoutEditor.Get(methods).AssertProp("settings.revision", afterRate).AssertProp("checkoutSettings.guest_enabled", initialGuest)
	countries["fiscal_revision"] = afterRate
	checkoutEditor.PutJSON(methods+"/settings", countries).AssertRedirect(methods)
	afterDestinations := checkoutEditor.Get(methods).AssertProp("enabledCountries", []string{"DE", "FR"}).
		AssertProp("checkoutSettings.guest_enabled", !initialGuest).Prop[int64]("settings.revision")
	if afterDestinations <= afterRate {
		t.Fatal("checkout destinations did not advance the fiscal revision")
	}
	rate["percentage"], rate["fiscal_revision"] = "9,25", afterRate
	url := fmt.Sprintf("%s/rates/%d", taxes, rateID)
	taxEditor.PutJSON(url, rate).AssertUnprocessable().AssertJSONPath("errors.fiscal_revision.0", outdated)
	taxEditor.DeleteJSON(url, map[string]any{"fiscal_revision": afterRate}).
		AssertUnprocessable().AssertJSONPath("errors.fiscal_revision.0", outdated)
	client.AssertDatabaseHas("catalog_tax_rates", db.Values{"id": rateID, "basis_points": 725})

	checkoutEditor.PutJSON(methods+"/settings", map[string]any{"order_receipt_enabled": false}).AssertRedirect(methods)
	checkoutEditor.Get(methods).AssertProp("enabledCountries", []string{"DE", "FR"}).
		AssertProp("settings.revision", afterDestinations)
	rate["fiscal_revision"] = afterDestinations
	taxEditor.PutJSON(url, rate).AssertRedirect(taxes)
	client.AssertDatabaseHas("catalog_tax_rates", db.Values{"id": rateID, "basis_points": 925})

	current := checkoutEditor.Get(methods).Prop[int64]("settings.revision")
	checkoutEditor.PutJSON(methods+"/settings", map[string]any{
		"countries": []string{}, "fiscal_revision": current,
	}).AssertRedirect(methods)
	checkoutEditor.Get(methods).AssertProp("enabledCountries", []string{})
}

func TestFiscalRevisionTracksDirectWritesAndRollsBackWithTheirData(t *testing.T) {
	client := tests.NewAdmin(t)
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.ActingAs(&owner)
	const taxes = "/admin/catalog/taxes"
	old := admin.Get(taxes).Prop[int64]("settings.revision")
	reject := errors.New("abort fiscal transaction")
	err := db.Transaction(client.Context(), func(tx context.Context) error {
		if err := fiscal.Rates.Insert(tx, db.Values{"name": "Temporanea", "basis_points": 123, "active": true}); err != nil {
			return err
		}
		return reject
	})
	if !errors.Is(err, reject) {
		t.Fatalf("want rollback, got %v", err)
	}
	admin.Get(taxes).AssertProp("settings.revision", old)
	client.AssertDatabaseMissing("catalog_tax_rates", db.Values{"name": "Temporanea"})

	if err := fiscal.Rates.Insert(client.Context(), db.Values{"name": "Gestita da DB", "basis_points": 500, "active": true}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(taxes+"/zones", map[string]any{
		"fiscal_revision": old, "name": "Zona obsoleta", "countries": []string{"US"}, "active": true,
	}).AssertUnprocessable().AssertJSONPath("errors.fiscal_revision.0", "La configurazione fiscale è cambiata. Ricarica la pagina prima di salvare.")
	client.AssertDatabaseMissing("catalog_tax_zones", db.Values{"name": "Zona obsoleta"})
}
