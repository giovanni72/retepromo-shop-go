package feature_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"app/database/factories"
	"app/support/coupons"
	"app/tests"
)

func TestRegionalSettingsApplyToCouponExpiry(t *testing.T) {
	admin := tests.NewAdmin(t)
	const path = "/admin/settings/regional"
	admin.Get(path).AssertRedirect("/admin/login")
	ordinary := admin.Create(factories.User)
	admin.ActingAs(&ordinary).Get(path).AssertForbidden()
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner).TravelTo(time.Date(2026, 3, 28, 23, 15, 0, 0, time.UTC))
	page := admin.Get(path).AssertInertia("Admin/Settings/Regional").AssertProp("settings.time_zone", "Europe/Rome")
	zones := page.Prop[[]string]("timeZones")
	if !slices.Contains(zones, "UTC") || !slices.Contains(zones, "Europe/Rome") || slices.Contains(zones, "localtime") {
		t.Fatal("elenco dei fusi orari non valido")
	}
	settings := map[string]any{"time_zone": "Local", "date_format": "invalid", "revision": 0}
	admin.PutJSON(path, settings).AssertUnprocessable().
		AssertJSONPath("errors.time_zone.0", "Scegli un fuso orario disponibile.").
		AssertJSONPath("errors.date_format.0", "Scegli un formato data disponibile.")
	admin.PostJSON("/admin/catalog/coupons", map[string]any{
		"code": "MEZZANOTTE", "kind": "percent", "value": "10", "active": true, "expires_on": "2026-03-28",
	}).AssertRedirect("/admin/catalog/coupons")
	if _, err := coupons.Available(admin.Context(), "MEZZANOTTE"); !errors.Is(err, coupons.ErrUnavailable) {
		t.Fatalf("coupon scaduto dopo mezzanotte a Roma, ricevuto %v", err)
	}
	settings["time_zone"], settings["date_format"] = "UTC", "ymd"
	admin.PutJSON(path, settings).AssertRedirect(path)
	admin.PutJSON(path, settings).AssertUnprocessable().AssertJSONPath("errors.revision.0", "Le impostazioni sono cambiate. Ricarica e riprova.")
	admin.Get(path).AssertProp("settings.revision", 1).AssertProp("settings.date_format", "ymd").AssertProp("storeRegional.time_zone", "UTC")
	if coupon, err := coupons.Available(admin.Context(), "MEZZANOTTE"); err != nil || coupon.Code != "MEZZANOTTE" {
		t.Fatalf("coupon valido prima di mezzanotte UTC, ricevuto %v", err)
	}
}
