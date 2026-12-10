package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/support/checkout"
	"app/tests"
)

func TestFiscalPreferencesProtectSavedAmountsAndPreviewCurrentRules(t *testing.T) {
	admin := tests.NewAdmin(t)
	const preferences = "/admin/settings/taxes"
	const preview = preferences + "/preview"
	const overview = "/admin/catalog/taxes"
	admin.Get(preferences).AssertRedirect("/admin/login")
	admin.Get(preview).AssertRedirect("/admin/login")
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	standard := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	reduced := catalogID(t, admin, "catalog_tax_rates", "name", "IVA 10% · IT")
	admin.Get(preferences).AssertInertia("Admin/Taxes/Preferences").AssertProp("currencyLocked", false).
		AssertProp("priceModeLocked", false).AssertProp("canWrite", true).AssertPropMissing("issues")
	revision := nativeFiscalRevision(t, admin)
	form := url.Values{
		"_method": {"PUT"}, "fiscal_revision": {revision}, "country": {"XX"},
		"currency": {"CHF"}, "expected_currency": {"EUR"}, "price_mode": {"exclusive"}, "default_class_id": {fmt.Sprint(standard)},
	}
	admin.Post(preferences, form).AssertUnprocessable().AssertProp("settingsDraft.currency", "CHF").
		AssertProp("issues.country.0", "Scegli un paese esistente.")
	form.Set("country", "IT")
	admin.Post(preferences, form).AssertRedirect(preferences)
	admin.AssertDatabaseHas("catalog_tax_settings", db.Values{"id": 1, "currency": "CHF", "price_mode": "exclusive", "default_class_id": standard})
	form.Set("country", "FR")
	admin.Post(preferences, form).AssertUnprocessable().AssertProp("issues.fiscal_revision.0", "La configurazione fiscale è cambiata. Ricarica la pagina prima di salvare.")

	admin.Post(preferences+"/charge-classes", url.Values{
		"_method": {"PUT"}, "fiscal_revision": {nativeFiscalRevision(t, admin)}, "shipping_class_id": {fmt.Sprint(standard)},
	}).AssertRedirect(preferences)
	admin.PostJSON(overview+"/rules", withFiscalRevision(t, admin, map[string]any{"country": "DE", "class_id": standard, "rate_id": reduced})).
		AssertRedirect(overview)
	admin.Get(preview).AssertInertia("Admin/Taxes/Preview").AssertProp("settings.default_class_id", standard).AssertPropMissing("quote")
	admin.Get(preview+"?preview_product=true").AssertProp("quoteError", "Scegli una classe fiscale attiva.")
	admin.Get(fmt.Sprintf("%s?preview_product=true&class_id=%d&amount=12,34&quantity=2&country=DE", preview, standard)).
		AssertProp("quote.country", "DE").AssertProp("quote.currency", "CHF").AssertProp("quote.basis_points", 1000).
		AssertProp("quote.net", "2468").AssertProp("quote.tax", "247").AssertProp("quote.gross", "2715")
	admin.Get(preview+"?preview_charges=true&shipping=8,50&payment=0&charge_country=DE").
		AssertProp("chargeQuote.shipping.basis_points", 1000).AssertProp("chargeQuote.tax", 85).AssertProp("chargeQuote.gross", 935)

	item := catalogProductData("prova-preferenze-iva", "FISCAL-PREFERENCES-ITEM")
	item["price_mode"], item["currency"], item["tax_class_id"] = "exclusive", "CHF", standard
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	admin.Get(preferences).AssertProp("currencyLocked", true).AssertProp("priceModeLocked", true)
	form.Set("fiscal_revision", nativeFiscalRevision(t, admin))
	form.Set("expected_currency", "CHF")
	form.Set("currency", "EUR")
	admin.Post(preferences, form).AssertUnprocessable().AssertProp("issues.currency.0", "La valuta è vincolata da prodotti, ordini o importi già salvati.")
	form.Set("currency", "CHF")
	form.Set("price_mode", "inclusive")
	admin.Post(preferences, form).AssertUnprocessable().AssertProp("issues.price_mode.0", "Il cambio di modalità richiede una conversione dei prezzi di catalogo o di stampa già salvati.")

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettore simulatore IVA", "permissions": []string{"taxes.read"}}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Lettore simulatore IVA")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	limited := admin.NewBrowser().ActingAs(&reader)
	limited.Get(preferences).AssertProp("canWrite", false)
	limited.Get(preview).AssertOK()
	limited.Post(preferences, form).AssertForbidden()
	limited.Post(preferences+"/charge-classes", url.Values{"_method": {"PUT"}}).AssertForbidden()
}

func TestFiscalPaymentFallbackRemainsWhilePaidOnlineMethodUsesIt(t *testing.T) {
	admin := tests.NewAdmin(t)
	const preferences = "/admin/settings/taxes"
	const chargeClasses = preferences + "/charge-classes"
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	standard := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	form := url.Values{"_method": {"PUT"}, "fiscal_revision": {nativeFiscalRevision(t, admin)}, "payment_class_id": {fmt.Sprint(standard)}}
	admin.Post(chargeClasses, form).AssertRedirect(preferences)
	method := checkout.Methods.WhereEq("kind", checkout.OnlineCheckout).WhereEq("provider_id", "stripe")
	count, err := method.Update(admin.Context(), db.Values{"active": true, "fee_kind": "percent", "fee_value": 250})
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("aggiornati %d metodi di pagamento online, atteso 1", count)
	}
	form.Set("payment_class_id", "")
	form.Set("fiscal_revision", nativeFiscalRevision(t, admin))
	admin.Post(chargeClasses, form).AssertUnprocessable().
		AssertProp("chargeDraft.payment_class_id", nil).
		AssertProp("issues.payment_class_id.0", "Un metodo attivo con costo usa questa classe predefinita.")
	admin.Get(preferences).AssertProp("settings.payment_class_id", standard)
	_, err = method.Update(admin.Context(), db.Values{"tax_class_id": standard})
	if err != nil {
		t.Fatal(err)
	}
	form.Set("fiscal_revision", nativeFiscalRevision(t, admin))
	admin.Post(chargeClasses, form).AssertRedirect(preferences)
	admin.Get(preferences).AssertProp("settings.payment_class_id", nil)
}
