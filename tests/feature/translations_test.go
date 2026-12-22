package feature_test

import (
	"app/database/factories"
	"app/mails"
	"app/models"
	"app/tests"
	"fmt"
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
