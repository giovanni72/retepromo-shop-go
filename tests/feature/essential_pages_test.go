package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/storecontent"
	"app/tests"
)

const infoPath = "/admin/content/pages"
const templatesPath = "/admin/content/templates"

func TestEssentialCentralTemplateManagement(t *testing.T) {
	central := tests.NewAdmin(t)
	central.Get(templatesPath).AssertRedirect("/admin/login")
	owner := central.Create(factories.User.State(factories.Admin))
	admin := central.ActingAs(&owner)
	svc := services.From(central.Context())
	svc.Network = &shops.Network{}
	admin.Get(templatesPath).AssertInertia("Admin/Content/Templates").AssertProp("templates.0.version", 1)
	admin.PostJSON(templatesPath, map[string]any{"kind": "terms", "body": "{{unknown}}", "body_en": "English", "version": 1}).AssertUnprocessable()
	ownerText := map[string]any{"kind": "terms", "body": "Vendita di {{nome_negozio}}", "body_en": "Sold by {{nome_negozio}}", "version": 1}
	admin.PostJSON(templatesPath, ownerText).AssertRedirect(templatesPath)
	central.AssertDatabaseHas("operation_events", db.Values{"resource": "information_templates", "resource_key": "terms", "action": "INSERT", "administrator_id": owner.ID})
	admin.PostJSON(templatesPath, ownerText).AssertUnprocessable()
	admin.Get(templatesPath).AssertProp("templates.0.version", 2)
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
