package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/support/checkout"
	"app/tests"
)

func nativeMethodForm(t *testing.T, admin *laraveltest.Client) url.Values {
	t.Helper()
	settings := withMethodRevisions(t, admin, nil)
	return url.Values{
		"shipping_revision": {fmt.Sprint(settings["shipping_revision"])},
		"payment_revision":  {fmt.Sprint(settings["payment_revision"])},
		"currency":          {fmt.Sprint(settings["currency"])},
		"price_mode":        {fmt.Sprint(settings["price_mode"])},
		"fee_kind":          {"fixed"}, "fee": {"0"}, "threshold": {"0"},
	}
}

func TestCheckoutMethodDirectoriesSupportNativeEditorsAndScopeWrites(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin.Get("/admin/settings/shipping").AssertRedirect("/admin/login")
	admin = admin.ActingAs(&owner)
	const shipping = "/admin/settings/shipping"
	const payments = "/admin/settings/payments"
	const newShipping = shipping + "/new?kind=free_shipping"
	admin.Get(shipping).AssertInertia("Admin/Checkout/MethodDirectory").AssertProp("methods", []any{})
	admin.Get(payments).AssertProp("methods.0.kind", checkout.OnlineCheckout)
	admin.Get(payments + "/new?kind=online_checkout").AssertNotFound()
	admin.Get(shipping + "/new?kind=bank_transfer").AssertNotFound()
	admin.Get(newShipping).AssertInertia("Admin/Checkout/MethodForm").AssertProp("method.kind", checkout.FreeShipping).
		AssertProp("editorPath", newShipping)

	form := nativeMethodForm(t, admin)
	form.Set("kind", checkout.FreeShipping)
	form.Set("name", "Spedizione nativa")
	form.Set("name_en", "Native shipping")
	form.Set("instructions_en", "Delivery to your address")
	form.Set("active", "true")
	form.Set("delivery_days", "3")
	admin.Post(newShipping, form).AssertUnprocessable().AssertProp("draft.name_en", "Native shipping").
		AssertProp("issues.countries.0", "Scegli almeno un paese servito.")
	form["countries[]"] = []string{"IT", "FR"}
	admin.WithoutRedirects().Post(newShipping, form).AssertStatus(302)
	id := catalogID(t, admin, "shop_checkout_methods", "name", "Spedizione nativa")
	admin.AssertDatabaseHas("shop_checkout_destinations", db.Values{"method_id": id, "country": "FR"})
	path := shipping + "/" + strconv.FormatInt(id, 10)
	wrong := payments + "/" + strconv.FormatInt(id, 10)
	admin.Get(path).AssertProp("method.name_en", "Native shipping").AssertProp("method.countries", []string{"FR", "IT"})
	admin.Get(wrong).AssertNotFound()
	admin.Get(shipping).AssertProp("methods.0.id", id)

	form.Set("_method", "PUT")
	form.Set("name", "Modifica superata")
	admin.Post(path, form).AssertUnprocessable().AssertProp("draft.name", "Modifica superata").
		AssertProp("issues.method_revision.0", "La configurazione del metodo è cambiata. Ricarica la pagina prima di proseguire.")
	admin.Post(wrong, form).AssertNotFound()
	for key, value := range nativeMethodForm(t, admin) {
		form[key] = value
	}
	form.Set("name", "Spedizione aggiornata")
	form.Set("name_en", "")
	form["countries[]"] = []string{"IT"}
	admin.Post(path, form).AssertRedirect(path)
	admin.AssertDatabaseMissing("shop_checkout_destinations", db.Values{"method_id": id, "country": "FR"})
	admin.Get(path).AssertProp("method.name_en", "").AssertProp("method.name", "Spedizione aggiornata")

	bank := nativeMethodForm(t, admin)
	bank.Set("kind", checkout.BankTransfer)
	bank.Set("name", "Bonifico nativo")
	bank.Set("active", "true")
	const newBank = payments + "/new?kind=bank_transfer"
	admin.Post(newBank, bank).AssertUnprocessable().AssertProp("draft.name", "Bonifico nativo").
		AssertProp("issues.bank_beneficiary.0", "Compila questo campo.").
		AssertProp("issues.bank_iban.0", "Inserisci un IBAN con formato e cifre di controllo validi.")
	admin.AssertDatabaseMissing("shop_checkout_methods", db.Values{"name": "Bonifico nativo"})
	bank.Del("active")
	bank.Set("bank_beneficiary", "Negozio Demo")
	admin.WithoutRedirects().Post(newBank, bank).AssertStatus(302)
	bankID := catalogID(t, admin, "shop_checkout_methods", "name", "Bonifico nativo")
	bankPath := fmt.Sprintf("%s/%d", payments, bankID)
	admin.AssertDatabaseHas("shop_checkout_methods", db.Values{
		"id": bankID, "active": false, "bank_beneficiary": "Negozio Demo", "bank_iban": "",
	})
	for key, value := range nativeMethodForm(t, admin) {
		bank[key] = value
	}
	bank.Set("_method", "PUT")
	bank.Set("active", "true")
	admin.Post(bankPath, bank).AssertUnprocessable().AssertProp("issues.bank_iban.0", "Inserisci un IBAN con formato e cifre di controllo validi.")
	bank.Set("bank_iban", "IT60 X054 2811 1010 0000 0123 456")
	bank.Set("bank_bic", "bcititmm")
	admin.Post(bankPath, bank).AssertRedirect(bankPath)
	admin.Get(bankPath).AssertProp("method.bank_iban", "IT60X0542811101000000123456").AssertProp("method.bank_bic", "BCITITMM")
	admin.Get(payments).AssertPropMissing("methods.0.bank_iban")

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura configurazione", "permissions": []string{"payment_methods.read"}}).
		AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Lettura configurazione")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	limited := admin.NewBrowser().ActingAs(&reader)
	limited.Get(bankPath).AssertProp("canWrite", false)
	limited.Get(newShipping).AssertForbidden()
	limited.Post(bankPath, url.Values{"_method": {"PUT"}}).AssertForbidden()

	remove := nativeMethodForm(t, admin)
	remove.Set("_method", "DELETE")
	admin.Post(path, remove).AssertUnprocessable().AssertProp("issues.confirm.0", "Conferma l’eliminazione del metodo.")
	remove.Set("confirm", "true")
	admin.Post(path, remove).AssertRedirect(shipping)
	admin.Get(path).AssertNotFound()
}

func TestCheckoutCountriesNativeEditorPreservesTheCurrentRevisionAndCheckoutPolicy(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const path = "/admin/settings/countries"
	const overview = "/admin/catalog/checkout-methods"
	admin.PutJSON(overview+"/settings", withFiscalRevision(t, admin, map[string]any{"guest_enabled": true})).AssertRedirect(overview)
	page := admin.Get(path).AssertInertia("Admin/Checkout/Countries").AssertProp("enabled", []string{})
	version := strconv.FormatInt(page.Prop[int64]("revision"), 10)
	form := url.Values{"_method": {"PUT"}, "fiscal_revision": {version}, "countries[]": {"IT", "FR"}, "guest_enabled": {"false"}}
	admin.Post(path, form).AssertRedirect(path)
	admin.Get(path).AssertProp("enabled", []string{"FR", "IT"})
	admin.Get(overview).AssertProp("checkoutSettings.guest_enabled", true)
	form["countries[]"] = []string{"DE"}
	admin.Post(path, form).AssertUnprocessable().AssertProp("enabled", []string{"FR", "IT"}).
		AssertProp("selected", []string{"DE"}).AssertPropMissing("issues.countries")
	current := admin.Get(path).Prop[int64]("revision")
	form.Set("fiscal_revision", strconv.FormatInt(current, 10))
	form.Del("countries[]")
	admin.Post(path, form).AssertRedirect(path)
	admin.Get(path).AssertProp("enabled", []string{})
}
