package feature_test

import (
	"app/database/factories"
	"app/mails"
	"app/models"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"testing"
)

func TestTranslationEditorPublication(t *testing.T) {
	shop := tests.New(t)
	client := tests.AdminOnSharedDatabase(t, shop)
	const path = "/admin/settings/translations"
	client.Get(path).AssertRedirect("/admin/login")
	admin := client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	admin.Get(path+"?locale=fr").AssertOK().AssertInertia("Admin/Settings/Translations").AssertProp("revision", 0)
	admin.Get(path + "?locale=zz").AssertNotFound()
	for _, payload := range []string{`[{"key":"unknown","value":"No"}]`, `[{"key":":value0 cart lines","value":"test"}]`, `[{"key":"Cart","value":"one"},{"key":"Cart","value":"two"}]`} {
		admin.PutJSON(path, map[string]any{"locale": "fr", "area": "shop", "revision": 0, "payload": payload}).AssertUnprocessable()
	}
	edit := map[string]any{"locale": "fr", "area": "shop", "revision": 0, "payload": `[{"key":"Cart","value":"Mon panier"}]`}
	admin.PutJSON(path, edit).AssertRedirect(path + "?area=shop&locale=fr")
	admin.PutJSON(path, edit).AssertUnprocessable()
	admin.Get(path+"?locale=fr").AssertProp("changes.Cart", "Mon panier").AssertProp("revision", 1)
	admin.PutJSON(presentationPath+"/languages", map[string]any{"order": "it,fr", "primary": "it", "italian": true, "revision": 0}).AssertRedirect(presentationPath)
	shop.Get("/fr/login").AssertProp("phrases.shop.Cart", "Mon panier")
	admin.Get(path).AssertProp("revision", 0)
	edit["payload"] = "[]"
	edit["revision"] = 1
	admin.PutJSON(path, edit).AssertRedirect(path + "?area=shop&locale=fr")
	admin.Get(path+"?locale=fr&version=1").AssertProp("changes.Cart", "Mon panier").AssertProp("revision", 2)
	admin.Get(path+"?locale=fr").AssertProp("history.0.revision", 2)
	edit["area"] = "emails"
	edit["revision"] = 0
	edit["payload"] = `[{"key":"Order %s summary","value":"Commande %d"}]`
	admin.PutJSON(path, edit).AssertUnprocessable()
	edit["payload"] = `[{"key":"Activate your account","value":"Activer mon compte"}]`
	admin.PutJSON(path, edit).AssertRedirect(path + "?area=emails&locale=fr")
	layout, err := mails.LoadLayout(admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := (mails.CustomerActivation{Layout: layout, Locale: "fr"}).Build(admin.Context()).Subject; got != "Activer mon compte" {
		t.Fatal(got)
	}
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettore traduzioni", "permissions": []string{"settings.read"}}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Lettore traduzioni")
	operator := client.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &role }))
	reader := client.NewBrowser().ActingAs(&operator)
	reader.Get(path).AssertOK()
	reader.Get(path + "?area=emails").AssertNotFound()
	reader.PutJSON(path, edit).AssertForbidden()
}

func TestAdditionalProductTranslation(t *testing.T) {
	shop := tests.New(t)
	client := tests.AdminOnSharedDatabase(t, shop)
	admin := client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	admin.PutJSON(presentationPath+"/languages", map[string]any{"order": "it,fr", "primary": "it", "italian": true, "revision": 0}).AssertRedirect(presentationPath)
	data := catalogProductData("borsa-fr", "BORSA-FR")
	data["status"], data["price"], data["stock"] = "published", "12,20", 10
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	data["translations"] = map[string]any{"fr": map[string]string{"name": "Sac bleu", "description": "Une poignée solide"}}
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "borsa-fr")
	admin.Get(fmt.Sprintf("%s/%d", productsPath, id)).AssertProp("translations.fr.name", "Sac bleu")
	shop.Get("/fr/products/borsa-fr").AssertProp("product.name", "Sac bleu")
	shop.Get("/fr/products?q=bleu").AssertProp("products.data.0.name", "Sac bleu")
	shop.Get("/products/borsa-fr").AssertProp("product.name", "borsa-fr")
}

func TestLanguageRegistryRegional(t *testing.T) {
	shop := tests.New(t)
	client := tests.AdminOnSharedDatabase(t, shop)
	admin := client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	path := "/admin/settings/translations"
	d := map[string]any{"name": "Português", "fallback": "en", "state": "available", "shop": true}
	save := func(code string, v int) map[string]any {
		return map[string]any{"version": v, "definitions": map[string]any{code: d}}
	}
	admin.PutJSON(path+"/registry", save("it", 0)).AssertUnprocessable()
	admin.PutJSON(path+"/registry", save("pt-br", 0)).AssertRedirect(path)
	languages := map[string]any{"order": "it,pt-br", "primary": "it", "italian": true, "revision": 1}
	admin.PutJSON(presentationPath+"/languages", languages).AssertUnprocessable()
	d["state"] = "active"
	admin.PutJSON(path+"/registry", save("pt-br", 0)).AssertUnprocessable()
	admin.PutJSON(path+"/registry", save("pt-br", 1)).AssertRedirect(path)
	languages["revision"] = 2
	admin.PutJSON(presentationPath+"/languages", languages).AssertRedirect(presentationPath)
	admin.Get(path + "?locale=pt-br").AssertOK()
	shop.Get("/l/pt-br/login").AssertProp("storeLocale", "pt-br").AssertProp("languageFallback", "en")
	shop.Get("/l/xx/login").AssertNotFound()
	admin.PutJSON(path, map[string]any{"locale": "pt-br", "area": "shop", "revision": 0, "payload": `[{"key":":count products [other]","value":":count produtos"}]`}).AssertRedirect(path + "?area=shop&locale=pt-br")
	shop.Get("/l/pt-br/products").AssertMeta("og:locale", "pt_BR").AssertProp("phrases.shop.:count products [other]", ":count produtos")
	d["state"] = "suspended"
	admin.PutJSON(path+"/registry", save("pt-br", 3)).AssertRedirect(path)
	shop.Get("/l/pt-br/login").AssertProp("storeLocale", "pt-br")
	languages["order"] = "it"
	languages["revision"] = 4
	admin.PutJSON(presentationPath+"/languages", languages).AssertRedirect(presentationPath)
	languages["order"] = "it,pt-br"
	languages["revision"] = 5
	admin.PutJSON(presentationPath+"/languages", languages).AssertUnprocessable()
	shop.WithoutRedirects().Get("/l/pt-br/login").AssertRedirect("/login")
	shop.Get("/l/en/login").AssertNotFound()
}

func TestRegionalPanelLanguageIndependentOfShop(t *testing.T) {
	shop := tests.New(t)
	client := tests.AdminOnSharedDatabase(t, shop)
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client
	admin.Post("/admin/login", credentials(owner.Email, "password")).AssertRedirect("/admin")
	path := "/admin/settings/translations"
	d := map[string]any{"name": "Português", "fallback": "en", "state": "active", "admin": true}
	admin.PutJSON(path+"/registry", map[string]any{"version": 0, "definitions": map[string]any{"pt-br": d}}).AssertRedirect(path)
	admin.PutJSON(adminAccount+"/language", map[string]string{"locale": "pt-br"}).AssertRedirect(adminAccount)
	admin.Get(adminAccount).AssertProp("adminLocale", "pt-br").AssertProp("languageFallback", "en")
	shop.Get("/l/pt-br/login").AssertNotFound()
	d["state"] = "suspended"
	admin.PutJSON(path+"/registry", map[string]any{"version": 1, "definitions": map[string]any{"pt-br": d}}).AssertRedirect(path)
	admin.Get(adminAccount).AssertProp("adminLocale", "it")
}

func TestCatalogEntryLocales(t *testing.T) {
	shop := tests.New(t)
	client := tests.AdminOnSharedDatabase(t, shop)
	admin := client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	admin.PutJSON(presentationPath+"/languages", map[string]any{"order": "it,fr", "primary": "it", "italian": true, "revision": 0}).AssertRedirect(presentationPath)
	const refs = "/admin/catalog/references"
	admin.PostJSON(refs+"/categories", map[string]any{"name": "Borse"}).AssertRedirect(refs)
	const path = "/admin/settings/translations/entries"
	for _, kind := range []string{"brands", "groups", "options", "values", "attributes", "specifications"} {
		admin.Get(path + "?kind=" + kind + "&locale=fr&search=abc").AssertOK()
	}
	admin.Get(path+"?kind=categories&locale=fr").AssertProp("rows.0.source", "Borse").AssertProp("rows.0.id", catalogID(t, admin, "catalog_categories", "name", "Borse"))
	id := catalogID(t, admin, "catalog_categories", "name", "Borse")
	version, err := db.Table("catalog_categories").WhereEq("id", id).SelectRaw("xmin::text").First[string](admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"kind": "categories", "locale": "fr", "id": id, "version": version, "name": "Sacs", "description": "Une sélection"}
	admin.PutJSON(path, input).AssertRedirect(path + "?kind=categories&locale=fr&page=0&search=")
	admin.PutJSON(path, input).AssertUnprocessable()
	shop.Get("/fr/catalog/borse").AssertProp("selectedCategory.name", "Sacs").AssertProp("catalogNavigation.categories.0.name", "Sacs")
	shop.Get("/catalog/borse").AssertProp("selectedCategory.name", "Borse")
}

func TestLocalizedContentPublication(t *testing.T) {
	shop := tests.New(t)
	client := tests.AdminOnSharedDatabase(t, shop)
	admin := client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	admin.PutJSON(presentationPath+"/languages", map[string]any{"order": "it,fr", "primary": "it", "italian": true, "revision": 0}).AssertRedirect(presentationPath)
	const path = "/admin/settings/translations/entries"
	const pages = "/admin/content/pages"
	admin.WithoutRedirects().PostJSON(pages, map[string]any{"slug": "info", "name": "Info", "published": true, "header_menu": true, "body": "Originale"}).AssertStatus(302)
	const popups = "/admin/content/popups"
	admin.PostJSON(popups, map[string]any{"kind": "modal", "tone": "light", "body": "Novità", "title": "Estate", "targets": "/", "active": true}).AssertRedirect(popups)
	for _, kind := range []string{"pages", "popups", "banners", "home"} {
		admin.Get(path + "?kind=" + kind + "&locale=fr").AssertOK()
		if kind == "banners" {
			admin.PutJSON(path, map[string]any{"kind": kind, "locale": "fr", "version": "1", "id": 1, "description": "javascript:alert(1)"}).AssertUnprocessable()
			continue
		}
		table := "store_" + kind
		if kind == "home" {
			table = "store_identity"
		}
		id, err := db.Table(table).Select("id").First[int64](admin.Context())
		if err != nil {
			t.Fatal(err)
		}
		version, err := db.Table(table).WhereEq("id", id).SelectRaw("xmin::text").First[string](admin.Context())
		if err != nil {
			t.Fatal(err)
		}
		in := map[string]any{"kind": kind, "locale": "fr", "version": version, "id": id, "name": "Été", "description": "Nouveautés"}
		if kind == "pages" {
			in["rich"] = true
			in["description"] = "<p onclick=\"ignored()\">Bonjour</p>"
			in["seoTitle"] = "Informations"
		}
		admin.PutJSON(path, in).AssertRedirect(path + "?kind=" + kind + "&locale=fr&page=0&search=")
	}
	shop.Get("/fr/pages/info").AssertProp("body", "<p>Bonjour</p>").AssertProp("rich", true).AssertProp("seoTitle", "Informations").AssertProp("contentNavigation.0.name", "Été")
	shop.Get("/pages/info").AssertProp("body", "Originale")
	shop.Get("/fr").AssertProp("popups.0.body", "Nouveautés").AssertProp("home.heading", "Été")
	shop.Get("/").AssertProp("popups.0.body", "Novità")
}
