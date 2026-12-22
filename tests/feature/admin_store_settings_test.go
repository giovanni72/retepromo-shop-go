package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestUnifiedStoreSettingsCommitOrRollBackAllSections(t *testing.T) {
	shop, admin := configuredClients(t)
	const path = "/admin/settings"
	admin.Get(path).AssertRedirect("/admin/login")
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	initial := admin.Get(path).AssertInertia("Admin/Settings/Index").
		AssertProp("current.regional.time_zone", "Europe/Rome").AssertProp("current.taxes.currency", "EUR")
	fiscalRevision := fmt.Sprint(initial.Prop[int64]("current.taxes.fiscal_revision"))
	identityRevision := fmt.Sprint(initial.Prop[int64]("current.identity.revision"))
	name := initial.Prop[string]("current.identity.name")
	form := url.Values{
		"_method": {"PUT"}, "section": {"destinations"},
		"configurator_version": {initial.Prop[string]("configuratorViews.digest")},
		"quantity_layout":      {"table"}, "artwork_required": {"true"},
		"identity[revision]": {identityRevision}, "identity[name]": {"Bottega atomica"},
		"identity[contact_email]": {"info@example.test"}, "identity[country]": {"IT"}, "identity[indexing_enabled]": {"false"},
		"presentation[presentation_revision]": {fmt.Sprint(initial.Prop[int64]("current.presentation.presentation_revision"))},
		"presentation[theme_id]":              {"essential"}, "presentation[palette]": {"ocean"}, "presentation[typography]": {"editorial"},
		"presentation[density]": {"compact"}, "presentation[heading_en]": {"New shop headline"}, "presentation[show_featured]": {"true"},
		"languages[revision]": {fmt.Sprint(initial.Prop[int64]("current.languages.revision"))},
		"languages[primary]":  {"it"}, "languages[italian]": {"true"}, "languages[english]": {"true"},
		"regional[revision]":  {fmt.Sprint(initial.Prop[int64]("current.regional.revision"))},
		"regional[time_zone]": {"UTC"}, "regional[date_format]": {"ymd"},
		"taxes[fiscal_revision]": {fiscalRevision}, "taxes[country]": {"IT"}, "taxes[currency]": {"CHF"},
		"taxes[expected_currency]": {"EUR"}, "taxes[price_mode]": {"exclusive"}, "taxes[price_display]": {"both"},
		"destinations[fiscal_revision]": {fiscalRevision}, "destinations[countries][]": {"FR", "XX"},
	}
	admin.Post(path, form).AssertUnprocessable().AssertProp("pending.identity.name", "Bottega atomica").
		AssertProp("pending.quantity_layout", "table").AssertProp("pending.artwork_required", true).
		AssertProp("pending.regional.time_zone", "UTC").
		AssertProp("issues", map[string][]string{"destinations.countries": {"Scegli paesi validi."}})
	admin.Get(path).AssertProp("current.identity.name", name).AssertProp("current.identity.revision", initial.Prop[int64]("current.identity.revision")).
		AssertProp("current.presentation.theme_id", "default").AssertProp("current.regional.time_zone", "Europe/Rome").
		AssertProp("current.taxes.currency", "EUR").AssertProp("current.taxes.fiscal_revision", initial.Prop[int64]("current.taxes.fiscal_revision"))

	form["destinations[countries][]"] = []string{"FR", "IT"}
	form.Set("quantity_layout", "invalid")
	admin.Post(path, form).AssertUnprocessable().AssertProp("issues.quantity_layout.0", "Scegli un layout valido per le quantità.")
	admin.Get(path).AssertProp("current.identity.name", name).AssertProp("current.artwork_required", false)
	form.Set("quantity_layout", "table")
	form.Set("configurator_version", "expired")
	admin.Post(path, form).AssertUnprocessable()
	admin.Get(path).AssertProp("current.quantity_layout", "swatches").AssertProp("current.identity.name", name)
	form.Set("configurator_version", initial.Prop[string]("configuratorViews.digest"))
	admin.Post(path, form).AssertRedirect(path + "?section=destinations")
	admin.Get(path).AssertProp("current.identity.name", "Bottega atomica").AssertProp("current.presentation.theme_id", "essential").
		AssertProp("current.quantity_layout", "table").AssertProp("current.artwork_required", true).
		AssertProp("current.regional.date_format", "ymd").AssertProp("current.taxes.currency", "CHF").AssertProp("current.taxes.price_display", "both").
		AssertProp("current.destinations.countries", []string{"FR", "IT"})
	shop.Get("/en").AssertProp("storeStyle.theme_id", "essential").AssertProp("storeRegional.time_zone", "UTC")
	admin.AssertDatabaseHas("store_identity", db.Values{"id": 1, "heading_en": "New shop headline", "contact_email": "info@example.test"})
	admin.AssertDatabaseHas("catalog_tax_settings", db.Values{"id": 1, "currency": "CHF", "price_mode": "exclusive"})
	admin.AssertDatabaseHas("operation_events", db.Values{"resource": "store_identity", "action": "UPDATE", "administrator_id": owner.ID})

	form.Set("identity[name]", "Tentativo superato")
	admin.Post(path, form).AssertUnprocessable().AssertProp("pending.identity.name", "Tentativo superato").
		AssertProp("issues", map[string][]string{"taxes.fiscal_revision": {"La configurazione fiscale è cambiata. Ricarica la pagina prima di salvare."}})
	admin.Get(path).AssertProp("current.identity.name", "Bottega atomica")
	admin.Post(path, url.Values{"_method": {"PUT"}, "artwork_required": {"false"}, "configurator_version": form["configurator_version"]}).AssertRedirect(path)
	admin.Get(path).AssertProp("current.artwork_required", false).AssertProp("current.quantity_layout", "table")
}

func TestUnifiedStoreSettingsKeepFiscalAndGeneralPermissionsSeparate(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const path = "/admin/settings"
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura negozio unificato", "permissions": []string{"settings.read"}}).
		AssertRedirect("/admin/settings/roles")
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Modifica fiscalità unificata", "permissions": []string{"taxes.read", "taxes.write"}}).
		AssertRedirect("/admin/settings/roles")
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Modifica negozio unificato", "permissions": []string{"settings.read", "settings.write"}}).
		AssertRedirect("/admin/settings/roles")

	for _, spec := range []struct {
		role      string
		view      string
		hidden    string
		deniedKey string
	}{
		{"Lettura negozio unificato", "identity", "taxes", "identity"},
		{"Modifica fiscalità unificata", "taxes", "identity", "identity"},
		{"Modifica negozio unificato", "identity", "taxes", "taxes"},
	} {
		role := catalogID(t, admin, "admin_roles", "name", spec.role)
		user := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
			user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
		}))
		limited := admin.NewBrowser().ActingAs(&user)
		response := limited.Get(path).AssertOK().AssertPropMissing("current." + spec.hidden)
		response.AssertPropMissing("current.module_install")
		if response.Prop[map[string]any]("current."+spec.view) == nil {
			t.Fatalf("manca la sezione %q per il ruolo %q", spec.view, spec.role)
		}
		limited.PutJSON(path, map[string]any{spec.deniedKey: map[string]any{"revision": 0}}).AssertForbidden()
		limited.PutJSON(path, map[string]any{"module_install": map[string]any{"mode": "cli", "revision": 0}}).AssertForbidden()
		if spec.view == "taxes" {
			limited.PutJSON(path, map[string]any{"artwork_required": true}).AssertForbidden()
			limited.PutJSON(path, map[string]any{"taxes": map[string]any{
				"fiscal_revision": response.Prop[int64]("current.taxes.fiscal_revision"), "country": "FR",
				"currency": "EUR", "expected_currency": "EUR", "price_mode": "exclusive",
			}}).AssertRedirect(path)
			limited.Get(path).AssertProp("current.taxes.country", "FR")
		}
	}
}

func TestUnifiedStoreSettingsCheckoutAccess(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const path = "/admin/settings"
	initial := admin.Get(path+"?section=checkout").AssertProp("pending.section", "checkout")
	form := url.Values{
		"_method": {"PUT"}, "section": {"checkout"},
		"checkout[revision]":            {fmt.Sprint(initial.Prop[int64]("current.checkout.revision"))},
		"checkout[guest_enabled]":       {"true"},
		"destinations[fiscal_revision]": {fmt.Sprint(initial.Prop[int64]("current.destinations.fiscal_revision"))},
		"destinations[countries][]":     {"IT", "FR"},
	}
	admin.Post(path, form).AssertRedirect(path + "?section=checkout")
	enabled := admin.Get(path).AssertProp("current.checkout.guest_enabled", true).AssertProp("current.destinations.countries", []string{"FR", "IT"})
	form.Del("checkout[guest_enabled]")
	form.Set("checkout[revision]", fmt.Sprint(enabled.Prop[int64]("current.checkout.revision")))
	form.Set("destinations[fiscal_revision]", fmt.Sprint(enabled.Prop[int64]("current.destinations.fiscal_revision")))
	admin.Post(path, form).AssertRedirect(path + "?section=checkout")
	form.Set("checkout[guest_enabled]", "true")
	form.Del("destinations[countries][]")
	form.Set("destinations[fiscal_revision]", fmt.Sprint(admin.Get(path).Prop[int64]("current.destinations.fiscal_revision")))
	admin.Post(path, form).AssertUnprocessable().AssertProp("issues", map[string][]string{"checkout.revision": {"Le impostazioni di accesso sono cambiate. Ricarica e riprova."}})
	admin.Get(path).AssertProp("current.checkout.guest_enabled", false).AssertProp("current.destinations.countries", []string{"FR", "IT"})
}

func TestStoreOrderRulesRevision(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const path = "/admin/settings"
	admin.Get(path).AssertProp("current.order_rules.mockup_shipping", true).AssertProp("current.order_rules.manual_approval", true)
	form := url.Values{"_method": {"PUT"}, "section": {"checkout"}, "order_rules[revision]": {"0"}, "order_rules[bank_production]": {"true"}}
	admin.Post(path, form).AssertRedirect(path + "?section=checkout")
	admin.Get(path).AssertProp("current.order_rules.revision", 1).AssertProp("current.order_rules.bank_production", true).AssertProp("current.order_rules.manual_approval", false)
	admin.Post(path, form).AssertUnprocessable().AssertProp("issues", map[string][]string{"order_rules.revision": {"Le regole sono cambiate. Ricarica le impostazioni."}})
}
