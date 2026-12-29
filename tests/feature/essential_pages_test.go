package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/database/migrations"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/storecontent"
	"app/tests"
)

const infoPath = "/admin/content/pages"
const templatesPath = "/admin/content/templates"

func TestEssentialDoctorDistinguishesTheCentralRegistryBeforeNetworkStartup(t *testing.T) {
	client := tests.New(t)
	client.Command("doctor").AssertOutputContains("Informative essenziali")
	if _, err := db.Exec(client.Context(), "CREATE TABLE managed_shops (id text PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	client.Command("doctor").AssertOutputContains("Modelli delle informative").AssertOutputContains("5 modelli disponibili")
}

func TestEssentialCentralTemplateManagement(t *testing.T) {
	central := tests.NewAdmin(t)
	central.Get(templatesPath).AssertRedirect("/admin/login")
	owner := central.Create(factories.User.State(factories.Admin))
	admin := central.ActingAs(&owner)
	svc := services.From(central.Context())
	svc.Network = &shops.Network{}
	admin.Get("/admin").AssertPropMissing("informationProgress").AssertProp("informationTemplates", 5)
	admin.Get(infoPath).AssertPropMissing("coverage")
	admin.Get(templatesPath).AssertInertia("Admin/Content/Templates").AssertProp("templates.0.version", 1)
	admin.PostJSON(templatesPath, map[string]any{"kind": "terms", "body": "{{unknown}}", "body_en": "English", "version": 1}).AssertUnprocessable()
	admin.PostJSON(templatesPath, map[string]any{"kind": "terms", "body": "Termini", "body_en": "<IMG src='/picture'>", "version": 1}).AssertUnprocessable()
	ownerText := map[string]any{"kind": "terms", "body": "Vendita di {{nome_negozio}}", "body_en": "Sold by {{nome_negozio}}", "version": 1}
	admin.PostJSON(templatesPath, ownerText).AssertRedirect(templatesPath)
	central.AssertDatabaseHas("operation_events", db.Values{"resource": "information_templates", "resource_key": "terms", "action": "INSERT", "administrator_id": owner.ID})
	admin.PostJSON(templatesPath, ownerText).AssertUnprocessable()
	admin.Get(templatesPath).AssertProp("templates.0.version", 2).AssertProp("templates.2.version", 2)
	for _, field := range []string{"body", "body_en"} {
		body := admin.Get(templatesPath).Prop[string]("templates.2." + field)
		for _, marker := range []string{"30", "180", "7", "localStorage", "sessionStorage"} {
			if !strings.Contains(body, marker) {
				t.Errorf("missing %s in cookie template %s", marker, field)
			}
		}
	}
	cookies := map[string]any{"kind": "cookies", "version": 2, "body": "Cookie del negozio", "body_en": "Store cookies"}
	admin.PostJSON(templatesPath, cookies).AssertRedirect(templatesPath)
	admin.Get(templatesPath).AssertProp("templates.2.version", 3).AssertProp("templates.2.body", "Cookie del negozio")
}

func TestEssentialCentralVersionsReachShopsWithoutCatalogOrOverwrites(t *testing.T) {
	central := tests.NewAdmin(t)
	ownerText := db.Values{"actor": 1, "kind": "terms", "body": "Vendita di {{nome_negozio}}", "body_en": "Sold by {{nome_negozio}}", "version": 2}
	if err := storecontent.Templates.Insert(central.Context(), ownerText); err != nil {
		t.Fatal(err)
	}
	source := &services.CentralCatalog{Context: func(context.Context) context.Context { return central.Context() }}
	dir, err := os.MkdirTemp("/tmp", "rpinfo")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "templates.sock")
	stop, err := source.ListenFeed(socket)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	tenant := tests.NewAdmin(t)
	local := services.From(tenant.Context())
	local.Managed = true
	local.OwnerEmail = setupEmail
	local.Central = &services.CentralCatalog{Upstream: services.RemoteCatalog(socket)}
	bridge := local.CatalogHandler(func(context.Context) context.Context { return tenant.Context() })
	rec := httptest.NewRecorder()
	bridge.ServeHTTP(rec, httptest.NewRequest("POST", "/", strings.NewReader(`{"Action":"information_templates"}`)))
	var list []storecontent.Template
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list) != 5 || list[0].Version != 2 || local.CentralEnabled() {
		t.Fatalf("invalid template bridge %d %#v", rec.Code, list)
	}
	tenant.Post(setupURL, setupValues(setupCode(t, tenant))).AssertRedirect("/admin/login")
	tenant.AssertDatabaseCount("store_pages", 5).AssertDatabaseCount("store_page_roles", 5)
	tenant.AssertDatabaseHas("store_pages", db.Values{"template_kind": "terms", "body": "Vendita di Negozio iniziale", "published": false, "template_version": 2})
	owner, err := db.Table("users").WhereEq("email", setupEmail).First[models.User](tenant.Context())
	if err != nil {
		t.Fatal(err)
	}
	shop := tenant.ActingAs(&owner)
	shop.Get(templatesPath).AssertNotFound()
	shop.PostJSON(templatesPath, ownerText).AssertNotFound()
	shop.Get(infoPath).AssertProp("coverage.ready", 0).AssertProp("coverage.required", true).AssertProp("coverage.items.0.version", 2)
	ownerText["version"], ownerText["body"] = 3, "Nuovo modello"
	if err := storecontent.Templates.Insert(central.Context(), ownerText); err != nil {
		t.Fatal(err)
	}
	shop.Get(infoPath+"?compare=terms").AssertProp("templates.0.body", "Nuovo modello").AssertProp("comparison.body", "Vendita di Negozio iniziale")
	shop.WithoutRedirects().PostJSON(infoPath+"/drafts", map[string]any{"kind": "terms", "version": 3, "revision": 1}).AssertStatus(302)
	tenant.AssertDatabaseCount("store_pages", 6).AssertDatabaseCount("store_page_roles", 5)
	shop.Get(infoPath).AssertProp("coverage.items.0.version", 2)
	local.Central = nil
	shop.Get(infoPath).AssertProp("offline", true).AssertProp("coverage.items.0.version", 2)
	central.AssertDatabaseCount("store_pages", 0)
}

func TestEssentialPagesProtectPublicationAndReassignment(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get("/admin").AssertProp("informationProgress.ready", 0)
	admin.Get(infoPath).AssertProp("coverage.required", false)
	const drafts = infoPath + "/drafts"
	const assignments = infoPath + "/assignments"
	admin.NewBrowser().Post(drafts, nil).AssertRedirect("/admin/login")
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Legge pagine", "permissions": []string{"pages.read"}}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Legge pagine")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) {
		u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &role
	}))
	readOnly := admin.NewBrowser().ActingAs(&reader)
	readOnly.Get(infoPath).AssertOK()
	readOnly.PostJSON(drafts, nil).AssertForbidden()
	readOnly.PostJSON(assignments, nil).AssertForbidden()
	services.From(admin.Context()).Network = &shops.Network{}
	readOnly.PostJSON(templatesPath, nil).AssertForbidden()
	services.From(admin.Context()).Network = nil
	admin.PostJSON(drafts, map[string]any{"kind": "other", "revision": 0, "version": 1}).AssertUnprocessable()
	request := map[string]any{"kind": "privacy", "revision": 0, "version": 1}
	admin.WithoutRedirects().PostJSON(drafts, request).AssertStatus(302)
	admin.PostJSON(drafts, request).AssertUnprocessable()
	id := catalogID(t, admin, "store_pages", "slug", "privacy")
	edit := fmt.Sprintf("%s/%d", infoPath, id)
	admin.Get(edit).AssertProp("linked", true)
	shop.Get("/pages/privacy").AssertNotFound()
	page := map[string]any{"slug": "informativa", "name": "I tuoi dati", "body": "[[da sostituire]]", "revision": 0, "published": true}
	admin.PutJSON(edit, page).AssertUnprocessable()
	page["body"] = "{{email}}"
	admin.PutJSON(edit, page).AssertUnprocessable()
	page["body"], page["name_en"], page["body_en"], page["rich_en"] = "Dati", "Your data", "<p>[<strong>[unfinished]</strong>]</p>", true
	admin.PutJSON(edit, page).AssertUnprocessable()
	page["rich_en"], page["body_en"], page["seo_title_en"] = false, "Privacy", "[[title]]"
	admin.PutJSON(edit, page).AssertUnprocessable()
	delete(page, "seo_title_en")
	page["body"], page["name_en"], page["body_en"] = "Protezione dati", "Your data", "Privacy and cookies"
	admin.PutJSON(edit, page).AssertRedirect(edit)
	admin.DeleteJSON(edit, map[string]any{"revision": 1, "confirm": true}).AssertUnprocessable()
	page["published"], page["revision"] = false, 1
	admin.PutJSON(edit, page).AssertUnprocessable()
	admin.PostJSON(assignments, map[string]any{"kind": "cookies", "page_id": id, "revision": 0, "page_revision": 1}).AssertRedirect(infoPath)
	admin.PostJSON(assignments, map[string]any{"kind": "cookies", "page_id": id, "revision": 0, "page_revision": 1}).AssertUnprocessable()
	shop.Get("/register").AssertProp("contentNavigation.0.roles", "cookies,privacy").AssertProp("contentNavigation.0.footer_menu", true).AssertProp("contentNavigation.0.slug", "informativa")
	admin.Get("/admin").AssertProp("informationProgress.ready", 2)
	admin.Get(infoPath).AssertProp("coverage.ready", 2)
	shop.Get("/en/pages/informativa").AssertProp("body", "Privacy and cookies")
	shop.WithoutRedirects().Get("/pages/privacy").AssertRedirect("/pages/informativa")

	admin.WithoutRedirects().PostJSON(drafts, map[string]any{"kind": "privacy", "revision": 1, "version": 1}).AssertStatus(302)
	next := catalogID(t, admin, "store_pages", "slug", "privacy-2")
	replace := map[string]any{"kind": "privacy", "page_id": next, "revision": 1, "page_revision": 0}
	admin.PostJSON(assignments, replace).AssertUnprocessable()
	nextEdit := fmt.Sprintf("%s/%d", infoPath, next)
	admin.PutJSON(nextEdit, map[string]any{"slug": "privacy-2", "name": "Privacy", "body": "Nuova edizione", "published": true, "revision": 0}).AssertRedirect(nextEdit)
	replace["page_revision"] = 1
	admin.PostJSON(assignments, replace).AssertUnprocessable()
	admin.PutJSON(nextEdit, map[string]any{"slug": "privacy-2", "name": "Privacy", "body": "Nuova edizione", "name_en": "Privacy", "body_en": "New edition", "published": true, "revision": 1}).AssertRedirect(nextEdit)
	replace["page_revision"] = 2
	admin.PostJSON(assignments, replace).AssertRedirect(infoPath)
	shop.AssertDatabaseHas("operation_events", db.Values{"resource": "store_page_roles", "resource_key": "privacy", "action": "UPDATE", "administrator_id": owner.ID})
	shop.Get("/register").AssertProp("contentNavigation.0.roles", "cookies").AssertProp("contentNavigation.1.roles", "privacy")
}

func TestEssentialFrenchPrimaryWithNoItalianOrEnglish(t *testing.T) {
	shop := tests.New(t)
	client := tests.AdminOnSharedDatabase(t, shop)
	form := setupValues(setupCode(t, client))
	form.Del("english")
	form.Del("italian")
	form.Set("fr", "on")
	form.Set("de", "on")
	form.Set("primary", "fr")
	client.Post(setupURL, form).AssertRedirect("/admin/login")
	owner, err := db.Table("users").WhereEq("email", setupEmail).First[models.User](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	admin := client.ActingAs(&owner)
	id := catalogID(t, admin, "store_pages", "slug", "privacy")
	edit := fmt.Sprintf("%s/%d", infoPath, id)
	admin.Get(edit).AssertProp("form.body", "").AssertProp("form.body_en", "")
	const path = "/admin/settings/translations/entries"
	query := fmt.Sprintf("?kind=pages&locale=fr&search=%d", id)
	version := admin.Get(path + query).Prop[string]("rows.0.version")
	translation := map[string]any{"kind": "pages", "id": id, "locale": "fr", "version": version, "name": "Confidentialité", "description": "Vos données"}
	admin.PutJSON(path, translation).AssertRedirect(path + "?kind=pages&locale=fr&page=0&search=")
	admin.PutJSON(edit, map[string]any{"slug": "privacy", "name": "Privacy", "published": true, "revision": 1}).AssertRedirect(edit)
	admin.Get(infoPath).AssertProp("coverage.ready", 0).AssertProp("coverage.items.1.missing.0", "de")
	translation["version"] = admin.Get(path + query).Prop[string]("rows.0.version")
	translation["description"] = "[[à compléter]]"
	admin.PutJSON(path, translation).AssertUnprocessable()
	shop.Get("/pages/privacy").AssertProp("body", "Vos données")
	shop.Get("/de/pages/privacy").AssertProp("body", "Vos données")
}

func TestEssentialExistingStoreAdoptsTermsOnlyWhenPublished(t *testing.T) {
	a := newCheckoutStore(t, checkout.Courier)
	a.add(t, "termini", "10", "", false)
	a.details(t)
	url := fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", a.shipping, a.payment)
	a.admin.WithoutRedirects().PostJSON(infoPath+"/drafts", map[string]any{"kind": "terms", "revision": 0, "version": 1}).AssertStatus(302)
	token := a.shop.Get(url).AssertPropMissing("terms").Prop[string]("reviewToken")
	id := catalogID(t, a.admin, "store_pages", "slug", "condizioni-di-vendita")
	edit := fmt.Sprintf("%s/%d", infoPath, id)
	a.admin.PutJSON(edit, map[string]any{"slug": "vendita", "name": "Condizioni", "body": "Testo pubblicato", "published": true, "revision": 0}).AssertRedirect(edit)
	a.shop.PostJSON("/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	a.shop.Get(url).AssertProp("terms.body", "Testo pubblicato")
}

func TestEssentialTermsArchiveGuestAndRegistered(t *testing.T) {
	for _, guest := range []bool{false, true} {
		t.Run(fmt.Sprint("guest-", guest), func(t *testing.T) {
			a := newCheckoutStore(t, checkout.Courier)
			endpoint := "/checkout/guest-orders"
			if !guest {
				customer := createVerifiedCustomer(t, a.shop, "terms@example.test", models.PrivateCustomer)
				a.shop = a.shop.ActingAs(&customer)
				endpoint = "/checkout/orders"
				a.add(t, "termini", "10", "", false)
				address, err := db.Table("customer_addresses").InsertGetID(a.shop.Context(), db.Values{"customer_id": customer.ID, "label": "Casa", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_postal": "00100", "shipping_city": "Roma"})
				if err != nil {
					t.Fatal(err)
				}
				saveCheckoutForAddress(t, a.shop, address)
			} else {
				a.add(t, "termini", "10", "", false)
				a.details(t)
			}
			url := fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", a.shipping, a.payment)
			token := a.shop.Get(url).Prop[string]("reviewToken")
			if _, err := storecontent.IdentityTable.WhereEq("id", 1).Update(a.shop.Context(), db.Values{"require_information": true}); err != nil {
				t.Fatal(err)
			}
			a.shop.Get(url).AssertPropMissing("reviewToken")
			page := map[string]any{"slug": "acquisti", "name": "Acquisti", "body": "Prima versione", "published": true}
			a.admin.WithoutRedirects().PostJSON(infoPath, page).AssertStatus(302)
			id := catalogID(t, a.admin, "store_pages", "slug", "acquisti")
			edit := fmt.Sprintf("%s/%d", infoPath, id)
			for _, topic := range storecontent.Definitions {
				a.admin.PostJSON(infoPath+"/assignments", map[string]any{"kind": topic.Kind, "page_id": id, "revision": 0, "page_revision": 0}).AssertRedirect(infoPath)
			}
			input := map[string]any{"review_token": token, "confirm": true, "accept_terms": true}
			a.shop.PostJSON(endpoint, input).AssertUnprocessable()
			input["review_token"] = a.shop.Get(url).AssertProp("terms.body", "Prima versione").Prop[string]("reviewToken")
			input["accept_terms"] = false
			a.shop.PostJSON(endpoint, input).AssertUnprocessable()
			page["revision"], page["body"] = 0, "Seconda versione"
			a.admin.PutJSON(edit, page).AssertRedirect(edit)
			input["accept_terms"] = true
			a.shop.PostJSON(endpoint, input).AssertUnprocessable()
			a.shop.AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("shop_order_terms", 0)
			input["review_token"] = a.shop.Get(url).AssertProp("terms.body", "Seconda versione").Prop[string]("reviewToken")
			receipt := a.shop.WithoutRedirects().PostJSON(endpoint, input).AssertStatus(302).Header.Get("Location")
			a.shop.WithoutRedirects().PostJSON(endpoint, input).AssertStatus(302)
			a.shop.AssertDatabaseCount("shop_order_terms", 1)
			page["revision"], page["body"] = 1, "Versione successiva"
			a.admin.PutJSON(edit, page).AssertRedirect(edit)
			orderID := a.shop.Get(receipt).AssertProp("acceptedTerms.body", "Seconda versione").AssertProp("acceptedTerms.locale", "it").Prop[int64]("order.id")
			a.admin.Get(fmt.Sprintf("/admin/orders/%d", orderID)).AssertProp("acceptedTerms.revision", 1).AssertProp("acceptedTerms.body", "Seconda versione")
		})
	}
}

func TestEssentialEditsCannotDisableAnActiveCheckout(t *testing.T) {
	a := newCheckoutStore(t, checkout.Pickup)
	a.add(t, "verifica-lingua", "10", "", false)
	a.details(t)
	if _, err := storecontent.IdentityTable.WhereEq("id", 1).Update(a.shop.Context(), db.Values{"require_information": true}); err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"slug": "informative", "name": "Informative", "body": "Tutte le informazioni", "name_en": "Policies", "body_en": "All policies", "published": true}
	a.admin.WithoutRedirects().PostJSON(infoPath, input).AssertStatus(302)
	id := catalogID(t, a.admin, "store_pages", "slug", "informative")
	edit := fmt.Sprintf("%s/%d", infoPath, id)
	for _, def := range storecontent.Definitions {
		a.admin.PostJSON(infoPath+"/assignments", map[string]any{"kind": def.Kind, "page_id": id, "revision": 0, "page_revision": 0}).AssertRedirect(infoPath)
	}
	url := fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", a.shipping, a.payment)
	input["revision"], input["body_en"] = 0, ""
	a.admin.PutJSON(edit, input).AssertUnprocessable()
	input["body_en"], input["rich_en"] = "<p><br></p>", true
	a.admin.PutJSON(edit, input).AssertUnprocessable()
	a.admin.WithoutRedirects().PostJSON(infoPath, map[string]any{"name": "Resi", "body": "Resi nazionali", "slug": "altro-reso", "published": true}).AssertStatus(302)
	replacement := catalogID(t, a.admin, "store_pages", "slug", "altro-reso")
	a.admin.PostJSON(infoPath+"/assignments", map[string]any{"kind": "returns", "page_id": replacement, "revision": 1, "page_revision": 0}).AssertUnprocessable()
	a.shop.Get(url).AssertProp("terms.locale", "it")
	a.shop.Get("/en"+url).AssertProp("terms.locale", "en").AssertProp("terms.body", "All policies")
	a.admin.PutJSON(presentationPath+"/languages", map[string]any{"primary": "en", "english": true, "italian": true, "revision": 0}).AssertRedirect(presentationPath)
	input["body"], input["body_en"], input["rich_en"] = "", "All policies", false
	a.admin.PutJSON(edit, input).AssertUnprocessable()
	a.shop.Get("/it"+url).AssertProp("terms.locale", "it")
}

func TestEssentialPagesOnlyIndexCompleteEditions(t *testing.T) {
	a := newCheckoutStore(t, checkout.Pickup)
	settings := presentationPath + "/languages"
	a.admin.PutJSON("/admin/content/identity", map[string]any{"revision": 0, "indexing_enabled": true}).AssertRedirect("/admin/content/identity")
	a.admin.PutJSON(settings, map[string]any{"primary": "it", "english": false, "italian": true, "revision": 0}).AssertRedirect(presentationPath)
	a.admin.WithoutRedirects().PostJSON(infoPath+"/drafts", map[string]any{"kind": "privacy", "version": 1, "revision": 0}).AssertStatus(302)
	id := catalogID(t, a.admin, "store_pages", "slug", "privacy")
	edit := fmt.Sprintf("%s/%d", infoPath, id)
	a.admin.Get(edit).AssertProp("form.body_en", "").AssertProp("form.name_en", "")
	a.admin.PutJSON(edit, map[string]any{"name": "Privacy", "slug": "privacy", "name_en": "Privacy policy", "body": "Testo soltanto in italiano", "revision": 0, "published": true}).AssertRedirect(edit)
	a.admin.PutJSON(settings, map[string]any{"primary": "it", "english": true, "italian": true, "revision": 1}).AssertRedirect(presentationPath)
	a.shop.Get("/en/pages/privacy").AssertProp("language", "it").AssertProp("fallback", true).AssertProp("name", "Privacy").AssertProp("hasEnglish", false).AssertHeader("X-Robots-Tag", "noindex, nofollow")
	a.shop.Get("/sitemap-catalog.xml").AssertSee("/pages/privacy").AssertDontSee("/en/pages/privacy")
	a.admin.PutJSON(edit, map[string]any{"name": "Privacy", "slug": "privacy", "name_en": "Privacy policy", "body": "Testo soltanto in italiano", "body_en": "Privacy details", "revision": 1, "published": true}).AssertRedirect(edit)
	a.shop.Get("/en/pages/privacy").AssertProp("language", "en").AssertProp("fallback", false).AssertHeader("X-Robots-Tag", "index, follow")
	a.shop.Get("/sitemap-catalog.xml").AssertSee("/en/pages/privacy")
}

func TestEssentialTermsExcludeManagedAndExternalImagesInEveryLanguage(t *testing.T) {
	a := newCheckoutStore(t, checkout.Pickup)
	admin := a.admin
	admin.PutJSON(presentationPath+"/languages", map[string]any{"primary": "it", "order": "it,en,fr", "english": true, "italian": true, "revision": 0}).AssertRedirect(presentationPath)
	admin.WithoutRedirects().PostJSON(infoPath+"/drafts", map[string]any{"kind": "terms", "version": 1, "revision": 0}).AssertStatus(302)
	id := catalogID(t, admin, "store_pages", "slug", "condizioni-di-vendita")
	edit := fmt.Sprintf("%s/%d", infoPath, id)
	admin.Get(edit).AssertProp("termsPage", true).AssertProp("canReadMedia", false)
	admin.Post(edit, url.Values{"revision": {"0"}, "picker_action": {"open:it"}}).AssertUnprocessable().AssertPropMissing("picker")
	page := map[string]any{"slug": "vendita", "name": "Vendita", "rich": true, "body": `<p>Testo</p><IMG src="https://example.test/terms.png">`, "revision": 0}
	admin.PutJSON(edit, page).AssertUnprocessable()
	page["body"], page["name_en"], page["body_en"], page["rich_en"], page["published"] = "<p>Testo</p>", "Terms", `<p>Text</p><img data-media-id="10" alt="">`, true, true
	admin.PutJSON(edit, page).AssertUnprocessable()
	page["body_en"] = "<p>Text</p>"
	admin.PutJSON(edit, page).AssertRedirect(edit)
	const path = "/admin/settings/translations/entries"
	version := admin.Get(path + "?kind=pages&locale=fr").Prop[string]("rows.0.version")
	admin.PutJSON(path, map[string]any{"kind": "pages", "locale": "fr", "version": version, "id": id, "name": "Conditions", "description": `<p>Texte</p><img src="/terms.png">`, "rich": true}).AssertUnprocessable()
	admin.WithoutRedirects().PostJSON(infoPath, map[string]any{"slug": "altra", "name": "Altra", "body": "Testo", "rich_en": true, "name_en": "Other", "body_en": `<p>Text</p><img src="/terms.png">`, "published": true}).AssertStatus(302)
	other := catalogID(t, admin, "store_pages", "slug", "altra")
	admin.PostJSON(infoPath+"/assignments", map[string]any{"page_id": other, "kind": "terms", "revision": 1, "page_revision": 0}).AssertUnprocessable()
	admin.PostJSON(infoPath+"/assignments", map[string]any{"page_id": other, "kind": "privacy", "revision": 0, "page_revision": 0}).AssertRedirect(infoPath)
	admin.Get(infoPath).AssertProp("coverage.items.0.page_id", id)

	// A store upgraded with illustrated terms must not archive a new order with mutable assets.
	a.add(t, "termini-illustrati", "10", "", false)
	a.details(t)
	checkoutURL := fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", a.shipping, a.payment)
	if _, err := storecontent.Pages.WhereEq("id", id).Update(a.shop.Context(), db.Values{"body": `<p>Testo</p><img src="/old.png">`}); err != nil {
		t.Fatal(err)
	}
	admin.Get(infoPath).AssertProp("coverage.items.0.images", true)
	a.shop.Get(checkoutURL).AssertPropMissing("reviewToken")
	page["revision"] = 1
	admin.PutJSON(edit, page).AssertRedirect(edit)
	a.shop.Get(checkoutURL).AssertProp("terms.body", "<p>Testo</p>")
}

func TestEssentialPageReviewTracksTemplateDataWithoutRewritingText(t *testing.T) {
	a := newCheckoutStore(t, checkout.Pickup)
	const identity = "/admin/content/identity"
	a.admin.PutJSON(identity, map[string]any{"revision": 0, "vat_number": "IT001", "address": "Via Roma"}).AssertRedirect(identity)
	for _, kind := range []string{"terms", "privacy"} {
		a.admin.WithoutRedirects().PostJSON(infoPath+"/drafts", map[string]any{"kind": kind, "version": 1, "revision": 0}).AssertStatus(302)
	}
	id := catalogID(t, a.admin, "store_pages", "slug", "condizioni-di-vendita")
	edit := fmt.Sprintf("%s/%d", infoPath, id)
	form := url.Values{"slug": {"vendita"}, "name": {"Vendita"}, "body": {"IT001, Via Roma, Bonifico prova"}, "published": {"true"}, "revision": {"0"}}
	a.admin.WithoutRedirects().Post(edit, form).AssertStatus(303)
	a.admin.Get(infoPath).AssertProp("coverage.review", false)
	a.admin.PutJSON(identity, map[string]any{"revision": 1, "vat_number": "IT002", "address": "Via Roma"}).AssertRedirect(identity)
	a.admin.Get(infoPath).AssertProp("coverage.items.0.changes.0", "partita_iva").AssertPropMissing("coverage.items.1.changes")
	a.admin.Get("/admin").AssertProp("informationProgress.review", true)
	token := a.admin.Get(edit).AssertProp("form.body", form.Get("body")).Prop[string]("reviewToken")
	if token == "" {
		t.Fatal("missing review token")
	}
	if _, err := db.Table("shop_checkout_methods").WhereEq("id", a.payment).Update(a.admin.Context(), db.Values{"name_en": "Bank transfer"}); err != nil {
		t.Fatal(err)
	}
	form.Set("revision", "1")
	form.Set("review_token", token)
	a.admin.Post(edit, form).AssertStatus(409)
	form.Del("review_token")
	a.admin.WithoutRedirects().Post(edit, form).AssertStatus(303)
	a.shop.Get("/pages/vendita").AssertProp("body", form.Get("body"))
	form.Set("revision", "2")
	form.Set("body", "IT002, Via Roma, Bonifico prova")
	form.Set("review_token", a.admin.Get(edit).AssertProp("changes.1", "metodi_pagamento").Prop[string]("reviewToken"))
	a.admin.WithoutRedirects().Post(edit, form).AssertStatus(303)
	a.admin.Get(infoPath).AssertProp("coverage.review", false)
	a.admin.PutJSON(identity, map[string]any{"revision": 2, "vat_number": "IT002", "address": "Via Milano"}).AssertRedirect(identity)
	a.admin.Get(infoPath).AssertProp("coverage.items.0.changes.0", "indirizzo").AssertProp("coverage.items.1.changes.0", "indirizzo")
}

func TestEssentialPageReviewUpgradePreservesPublishedText(t *testing.T) {
	a := newCheckoutStore(t, checkout.Pickup)
	ctx := a.admin.Context()
	a.admin.WithoutRedirects().PostJSON(infoPath+"/drafts", map[string]any{"kind": "terms", "version": 1, "revision": 0}).AssertStatus(302)
	id := catalogID(t, a.admin, "store_pages", "slug", "condizioni-di-vendita")
	edit := fmt.Sprintf("%s/%d", infoPath, id)
	a.admin.PutJSON(edit, map[string]any{"name": "Vendita", "name_en": "Terms", "body": "Condizioni originali", "published": true, "revision": 0}).AssertRedirect(edit)
	if _, err := db.Exec(ctx, "ALTER TABLE store_pages DROP COLUMN review_data"); err != nil {
		t.Fatal(err)
	}
	for _, migration := range migrations.All {
		if migration.Name == "2026_12_29_000176_page_review" {
			if err := db.Transaction(ctx, migration.Run); err != nil {
				t.Fatal(err)
			}
		}
	}
	a.admin.Get(infoPath).AssertProp("coverage.review", false)
	a.shop.AssertDatabaseHas("store_pages", db.Values{"id": id, "body": "Condizioni originali", "published": true, "revision": 1})
	a.admin.PutJSON("/admin/content/identity", map[string]any{"revision": 0, "vat_number": "IT123"}).AssertRedirect("/admin/content/identity")
	a.admin.Get(infoPath).AssertProp("coverage.items.0.changes.0", "partita_iva")
	a.add(t, "edizione-italiana", "10", "", false)
	a.details(t)
	a.shop.Get(fmt.Sprintf("/en/checkout?country=IT&shipping=%d&payment=%d", a.shipping, a.payment)).AssertProp("terms.locale", "it").AssertProp("terms.title", "Vendita")
}
