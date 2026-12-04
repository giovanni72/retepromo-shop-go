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
	"app/tests"
)

func nativeFiscalRevision(t *testing.T, admin *laraveltest.Client) string {
	t.Helper()
	return fmt.Sprint(withFiscalRevision(t, admin, nil)["fiscal_revision"])
}

func TestFiscalNativeDirectoriesFeedCoverageAndStorefrontPricing(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	const overview = "/admin/catalog/taxes"
	const base = "/admin/settings/taxes"
	const rates = base + "/rates"
	const classes = base + "/classes"
	const zones = base + "/zones"
	const coverage = base + "/coverage"
	admin.Get(rates).AssertRedirect("/admin/login")
	admin = admin.ActingAs(&owner)
	admin.PutJSON(overview+"/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "exclusive"})).AssertRedirect(overview)
	const description = "Aliquota campione\nper i prodotti della zona."
	amount := url.Values{"name": {"Aliquota regione prova"}, "percentage": {"120,1"}, "description": {description},
		"active": {"true"}, "fiscal_revision": {nativeFiscalRevision(t, admin)}}
	admin.Post(rates+"/new", amount).AssertUnprocessable().AssertProp("entry.name", "Aliquota regione prova").
		AssertProp("entry.description", description).
		AssertProp("issues.percentage.0", "Inserisci una percentuale da 0 a 100 con al massimo due decimali.")
	amount.Set("percentage", "8,50")
	admin.WithoutRedirects().Post(rates+"/new?q=prova&status=active", amount).AssertStatus(302)
	regionalRate := catalogID(t, admin, "catalog_tax_rates", "name", "Aliquota regione prova")
	ratePath := fmt.Sprintf("%s/%d", rates, regionalRate)
	entry := admin.Get(ratePath+"?q=prova&status=active").AssertInertia("Admin/Taxes/EntryForm").AssertProp("entry.percentage", "8,50").
		AssertProp("entry.description", description).
		AssertProp("backPath", rates+"?q=prova&status=active")
	originalRev := strconv.FormatInt(entry.Prop[int64]("entry.fiscal_revision"), 10)
	admin.Get(rates+"?q=PROVA&status=active").AssertProp("rows.data.0.basis_points", 850).AssertProp("rows.total", 1)
	admin.Get(rates+"?q=prova&status=inactive").AssertProp("rows.total", 0)

	defaultRate := catalogID(t, admin, "catalog_tax_rates", "name", "IVA 22% · IT")
	classForm := url.Values{"name": {"Classe regionale prova"}, "active": {"true"}, "rate_id": {fmt.Sprint(defaultRate)}, "fiscal_revision": {nativeFiscalRevision(t, admin)}}
	admin.WithoutRedirects().Post(classes+"/new", classForm).AssertStatus(302)
	classID := catalogID(t, admin, "catalog_tax_classes", "name", "Classe regionale prova")
	classPath := fmt.Sprintf("%s/%d", classes, classID)
	admin.Get(classes+"?q=regionale").AssertProp("rows.data.0.rate_name", "IVA 22% · IT")
	amount.Set("_method", "PUT")
	amount.Set("fiscal_revision", originalRev)
	amount.Set("name", "Modifica superata")
	admin.Post(ratePath, amount).AssertUnprocessable().AssertProp("entry.name", "Modifica superata").
		AssertProp("issues.fiscal_revision.0", "La configurazione fiscale è cambiata. Ricarica la pagina prima di salvare.")
	admin.PutJSON(overview+"/rates/"+fmt.Sprint(regionalRate), withFiscalRevision(t, admin, map[string]any{
		"name": "Aliquota regione prova", "percentage": "8,50", "active": true,
	})).AssertRedirect(overview)
	admin.Get(ratePath).AssertProp("entry.description", description)
	amount.Set("name", "Aliquota regione prova")
	amount.Set("description", "")
	amount.Set("fiscal_revision", nativeFiscalRevision(t, admin))
	admin.Post(ratePath, amount).AssertRedirect(ratePath)
	admin.Get(ratePath).AssertProp("entry.description", "")

	zone := url.Values{
		"name": {"Zona regionale prova"}, "active": {"true"}, "countries[]": {"DE", "FR"}, "fiscal_revision": {nativeFiscalRevision(t, admin)},
		fmt.Sprintf("rule_rates[%d]", classID): {fmt.Sprint(regionalRate)},
	}
	baseClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	zone.Set(fmt.Sprintf("rule_rates[%d]", baseClass), "")
	admin.WithHeader("Accept", "application/json").WithoutRedirects().Post(zones+"/new", zone).AssertStatus(302)
	zoneID := catalogID(t, admin, "catalog_tax_zones", "name", "Zona regionale prova")
	zonePath := fmt.Sprintf("%s/%d", zones, zoneID)
	admin.Get(zonePath).AssertProp("entry.countries", []string{"DE", "FR"}).AssertProp("entry.rules.0.rate_id", regionalRate)
	admin.Get(zones+"?q=regionale").AssertProp("rows.data.0.country_count", 2).AssertProp("rows.data.0.rule_count", 1)
	admin.Post(zones+"/new", url.Values{
		"name": {"Zona in conflitto"}, "countries[]": {"FR"}, "fiscal_revision": {nativeFiscalRevision(t, admin)},
	}).AssertUnprocessable().AssertProp("issues.countries.0", "Paesi già assegnati a un’altra zona: FR.")
	admin.Post(ratePath, url.Values{"_method": {"DELETE"}, "confirm": {"true"}, "fiscal_revision": {nativeFiscalRevision(t, admin)}}).
		AssertUnprocessable().AssertProp("issues.reference.0", "La voce è in uso. Rimuovi prima i collegamenti.")
	admin.AssertDatabaseHas("catalog_tax_zone_rules", db.Values{"zone_id": zoneID, "class_id": classID, "rate_id": regionalRate})

	admin.PutJSON("/admin/catalog/checkout-methods/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"DE", "FR"}})).AssertStatus(200)
	countryRate := catalogID(t, admin, "catalog_tax_rates", "name", "IVA 0% · IT")
	admin.PostJSON(overview+"/rules", withFiscalRevision(t, admin, map[string]any{"class_id": classID, "rate_id": countryRate, "country": "FR"})).AssertRedirect(overview)
	admin.Get(coverage+"?q=Germania").AssertInertia("Admin/Taxes/CoveragePage").AssertProp("rows.total", 1).
		AssertProp("rows.data.0.country", "DE").AssertProp("rows.data.0.zone_id", zoneID).AssertProp("rows.data.0.zone_rules", 1)
	admin.Get(coverage+"?q=Francia").AssertProp("rows.data.0.zone_rules", 0).AssertProp("rows.data.0.direct_rules", 1)
	admin.Get(coverage+"?q=IT").AssertProp("rows.total", 0)
	admin.Get(coverage+"?q=Italia&all=true").AssertProp("rows.data.0.enabled", false)
	nextLink := admin.Get(coverage + "?q=a&all=true").Prop[string]("rows.next_page_url")
	next, err := url.Parse(nextLink)
	if err != nil {
		t.Fatal(err)
	}
	admin.Get(next.RequestURI()).AssertProp("rows.current_page", 2).AssertProp("filters.q", "a").AssertProp("filters.all", true)

	data := catalogProductData("merce-fiscale-nativa", "NATIVE-TAX-ITEM")
	data["tax_class_id"], data["status"], data["price_mode"], data["price"], data["stock"] = classID, "published", "exclusive", "20,00", 3
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	pdp := "/products/merce-fiscale-nativa"
	shop.Get(pdp+"?country=DE").AssertProp("tariff.zone_name", "Zona regionale prova").AssertProp("product.totals.tax", 170)
	shop.Get(pdp+"?country=FR").AssertProp("product.totals.tax", 0)
	shop.Get(pdp+"?country=AT").AssertProp("product.totals.tax", 440)

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura IVA", "permissions": []string{"taxes.read"}}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Lettura IVA")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	limited := admin.NewBrowser().ActingAs(&reader)
	limited.Get(classPath).AssertProp("canWrite", false)
	limited.Get(zones + "/new").AssertForbidden()
	limited.Post(classPath, url.Values{"_method": {"PUT"}}).AssertForbidden()
	limited.Get(coverage).AssertOK()
	zoneRevision := admin.Get(zonePath).Prop[int64]("entry.revision")
	admin.Post(zonePath, url.Values{"_method": {"DELETE"}, "revision": {fmt.Sprint(zoneRevision + 1)}, "confirm": {"true"}, "fiscal_revision": {nativeFiscalRevision(t, admin)}}).
		AssertUnprocessable().AssertProp("issues.revision.0", "La zona è cambiata. Riapri la modifica e riprova.")
	admin.Post(zonePath, url.Values{"_method": {"DELETE"}, "revision": {fmt.Sprint(zoneRevision)}, "confirm": {"true"}, "fiscal_revision": {nativeFiscalRevision(t, admin)}}).AssertRedirect(zones)
	shop.Get(pdp+"?country=DE").AssertProp("product.totals.tax", 440)
}
