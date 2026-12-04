package feature_test

import (
	"fmt"
	"testing"

	"app/database/factories"
	"app/tests"
)

func TestFiscalChargeClassesAndDestinationTotals(t *testing.T) {
	admin := tests.NewAdmin(t)
	const path = "/admin/catalog/taxes"
	const preview = path + "?preview_charges=true"
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(preview+"&shipping=0&payment=0").AssertProp("chargeQuote.shipping.class_id", nil).AssertProp("chargeQuote.gross", 0)
	admin.Get(preview+"&shipping=10&payment=0").AssertProp("chargeError", "Assegna una classe fiscale attiva alla spedizione.")
	admin.Get(preview+"&shipping=0&payment=2").AssertProp("chargeError", "Assegna una classe fiscale attiva alla commissione.")
	shipping := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	payment := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 0% · IT")
	rate := catalogID(t, admin, "catalog_tax_rates", "name", "IVA 10% · IT")
	admin.PutJSON(path+"/charge-classes", withFiscalRevision(t, admin, map[string]any{"shipping_class_id": shipping, "payment_class_id": 99999})).AssertUnprocessable()
	admin.Get(path).AssertProp("settings.shipping_class_id", nil)
	admin.PutJSON(path+"/charge-classes", withFiscalRevision(t, admin, map[string]any{"shipping_class_id": shipping, "payment_class_id": payment})).AssertRedirect(path)
	admin.Get(path).AssertProp("settings.shipping_class_id", shipping).AssertProp("settings.payment_class_id", payment)
	admin.PostJSON(path+"/rules", withFiscalRevision(t, admin, map[string]any{"class_id": shipping, "rate_id": rate, "country": "DE"})).AssertRedirect(path)
	admin.Get(preview+"&shipping=12.20&payment=2").AssertProp("chargeQuote.country", "IT").
		AssertProp("chargeQuote.shipping.net", 1000).AssertProp("chargeQuote.shipping.tax", 220).
		AssertProp("chargeQuote.payment.class_id", payment).AssertProp("chargeQuote.payment.tax", 0).
		AssertProp("chargeQuote.net", 1200).AssertProp("chargeQuote.gross", 1420)
	admin.PutJSON(path+"/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "exclusive"})).AssertRedirect(path)
	admin.Get(preview+"&shipping=10&payment=2&charge_country=DE").AssertProp("chargeQuote.country", "DE").
		AssertProp("chargeQuote.shipping.basis_points", 1000).AssertProp("chargeQuote.net", 1200).
		AssertProp("chargeQuote.tax", 100).AssertProp("chargeQuote.gross", 1300)
	admin.Get(preview+"&shipping=10&payment=2&charge_country=XX").AssertProp("chargeError", "Scegli un paese esistente.")
	rateZero := catalogID(t, admin, "catalog_tax_rates", "name", "IVA 0% · IT")
	admin.PutJSON(fmt.Sprintf("%s/classes/%d", path, payment), withFiscalRevision(t, admin, map[string]any{"name": "IVA 0% · IT", "rate_id": rateZero, "active": false})).AssertUnprocessable()
	admin.DeleteJSON(fmt.Sprintf("%s/classes/%d", path, payment), withFiscalRevision(t, admin, nil)).AssertUnprocessable()
	admin.PutJSON(path+"/charge-classes", withFiscalRevision(t, admin, map[string]any{"shipping_class_id": shipping, "payment_class_id": nil})).AssertRedirect(path)
	admin.Get(preview+"&shipping=10&payment=2").AssertProp("chargeError", "Assegna una classe fiscale attiva alla commissione.")
}
