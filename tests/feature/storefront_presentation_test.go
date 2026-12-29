package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/internal/buildidentity"
	"app/models"
	"app/services"
	"app/tests"
)

const presentationPath = "/admin/settings/storefront"

func TestStorefrontSearchOnly(t *testing.T) {
	shop := tests.New(t, laraveltest.Env(map[string]string{"SHOP_AI_ASSISTANT": "true"}))
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	services.From(shop.Context()).AISearch = true
	services.From(admin.Context()).AISearch = true
	shop.GetJSON("/ai-search").AssertOK().AssertJSONPath("assistant", false)
	shop.Get("/").AssertProp("storeStyle.assistant_mode", "search")
	shop.GetJSON("/assistant/products").AssertStatus(404)
	settings := map[string]any{"theme_id": "default", "palette": "forest", "typography": "modern", "density": "compact", "presentation_revision": 0, "assistant_mode": "unknown"}
	admin.PutJSON(presentationPath, settings).AssertUnprocessable()
	settings["assistant_mode"] = "search"
	admin.PutJSON(presentationPath, settings).AssertRedirect(presentationPath)
	shop.Get("/").AssertProp("storeStyle.assistant_mode", "search").AssertProp("aiSearch", true)
	shop.GetJSON("/ai-search").AssertOK().AssertJSONPath("enabled", true).AssertJSONPath("assistant", false)
	query := map[string]string{"locale": "it", "q": "borracce blu"}
	shop.PostJSON("/ai-search", query).AssertOK()
	query["chat"] = "browse"
	shop.PostJSON("/ai-search", query).AssertStatus(404)
	shop.PostJSON("/assistant/conversation", map[string]string{"locale": "it", "message": "Vorrei delle penne"}).AssertStatus(404)
	shop.PostJSON("/assistant/recommendations", map[string]string{}).AssertStatus(404)
	shop.GetJSON("/assistant/products").AssertStatus(404)
	shop.GetJSON("/assistant/products/prova").AssertStatus(404)
	shop.GetJSON("/en/assistant/products").AssertStatus(404)
	delete(settings, "assistant_mode")
	settings["presentation_revision"] = 1
	admin.PutJSON(presentationPath, settings).AssertRedirect(presentationPath)
	admin.Get(presentationPath).AssertPropMissing("settings.assistant_mode")
	tests.New(t).Get("/").AssertProp("storeStyle.assistant_mode", "search")
	settings["presentation_revision"], settings["assistant_mode"] = 2, "full"
	admin.PutJSON(presentationPath, settings).AssertUnprocessable()
	shop.GetJSON("/ai-search").AssertOK().AssertJSONPath("assistant", false)
}

func TestStorefrontPresentationAndLocalizedFeaturedProducts(t *testing.T) {
	env := laraveltest.Env(map[string]string{"APP_URL": "https://shop.example.test"})
	shop := tests.New(t, env)
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	build, err := buildidentity.Current()
	if err != nil {
		t.Fatal(err)
	}
	shop.Get("/").AssertProp("storeStyle.theme_id", "default").AssertProp("storeBuildVersion", build.DisplayVersion())
	admin.Get(presentationPath).AssertInertia("Admin/Settings/Storefront").AssertProp("settings.show_featured", true).
		AssertProp("settings.theme_id", "default").AssertProp("settings.presentation_revision", 0).AssertPropMissing("storeBuildVersion")

	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Table("catalog_tax_settings").WhereEq("id", 1).Update(shop.Context(), db.Values{"price_mode": "exclusive"}); err != nil {
		t.Fatal(err)
	}
	for number := 10; number > 0; number-- {
		item := catalogProductData(fmt.Sprintf("articolo-%02d", number), fmt.Sprintf("VET-%02d", number))
		item["name"], item["status"], item["tax_class_id"], item["price"] = fmt.Sprintf("Articolo %02d", number), "published", taxClass, "10.00"
		if number == 1 {
			item["stock"] = 9
			item["english"] = map[string]any{"name": "A canvas bag", "description": "Padded shoulder strap", "seo_title": "Canvas bag"}
		}
		admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	}
	unpublished := catalogProductData("articolo-00", "VET-00")
	unpublished["name"], unpublished["status"], unpublished["tax_class_id"] = "Articolo 00", "draft", taxClass
	admin.WithoutRedirects().PostJSON(productsPath, unpublished).AssertStatus(302)
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore vetrina", "permissions": []string{"settings.read"}}).AssertRedirect(roles)
	role := catalogID(t, admin, "admin_roles", "name", "Lettore vetrina")
	viewer := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	readOnly := admin.NewBrowser().ActingAs(&viewer)
	readOnly.Get(presentationPath).AssertOK()
	settings := map[string]any{"theme_id": "essential", "palette": "forest", "typography": "editorial", "density": "compact",
		"show_hero": false, "show_featured": true, "heading": "Catalogo RetePromo", "introduction": "Articoli personalizzabili",
		"heading_en": "RetePromo catalogue", "introduction_en": "Custom products", "seo_title_en": "RetePromo store", "presentation_revision": 0}
	readOnly.PutJSON(presentationPath, settings).AssertForbidden()
	settings["theme_id"] = "unsupported"
	admin.PutJSON(presentationPath, settings).AssertUnprocessable()
	settings["theme_id"] = "essential"
	admin.PutJSON(presentationPath, settings).AssertRedirect(presentationPath)
	admin.PutJSON(presentationPath, settings).AssertUnprocessable()
	admin.Get(presentationPath).AssertProp("settings.presentation_revision", 1).AssertProp("settings.density", "compact").AssertPropMissing("storeStyle")
	shop.Get("/").AssertInertia("Home").AssertProp("home.heading", "Catalogo RetePromo").
		AssertProp("home.seo_description", "Articoli personalizzabili").AssertProp("storeStyle.theme_id", "essential").
		AssertProp("storeStyle.palette", "forest").AssertProp("storeLocale", "it").AssertProp("featured.0.name", "Articolo 01").
		AssertProp("featured.0.price_cents", 1220).AssertProp("featured.7.name", "Articolo 08").AssertPropMissing("featured.8").
		AssertProp("publicOrigin", "https://shop.example.test")
	shop.Get("/en").AssertInertia("Home").AssertProp("home.heading", "RetePromo catalogue").
		AssertProp("home.seo_title", "RetePromo store").AssertProp("home.seo_description", "Custom products").AssertProp("storeLocale", "en").
		AssertProp("featured.0.name", "A canvas bag").AssertProp("storeBuildVersion", build.DisplayVersion())
	shop.Get("/en/products?q=shoulder").AssertInertia("Shop/Products/Index").AssertProp("products.total", 1).
		AssertProp("products.data.0.name", "A canvas bag").AssertProp("products.data.0.price_cents", 1220)
	shop.Get("/en/products/articolo-01").AssertInertia("Shop/Products/Show").AssertProp("product.seo_title", "Canvas bag").
		AssertProp("product.description", "Padded shoulder strap").AssertProp("product.totals.gross", 1220)
	shop.Get("/products/articolo-01").AssertProp("product.name", "Articolo 01")
	settings["presentation_revision"], settings["show_featured"] = 1, false
	admin.PutJSON(presentationPath, settings).AssertRedirect(presentationPath)
	shop.Get("/").AssertProp("showFeatured", false).AssertProp("featured", []any{})
}

func TestStorefrontPromotionsPublishOnlySelectedActiveManagedBanners(t *testing.T) {
	env := laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": t.TempDir()})
	shop := tests.New(t, env)
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	admin.Upload(mediaFilesPath, nil, webtest.FakeImage("image", "vetrina.png", 800, 360)).AssertStatus(201)
	picture := catalogID(t, admin, "media_files", "name", "vetrina.png")
	const bannersPath = "/admin/content/banners"
	add := func(label string, active, promotion bool, href string) *webtest.Response {
		t.Helper()
		return admin.PostJSON(bannersPath, map[string]any{"label": label, "alt": label, "alt_en": label + " in English",
			"href": href, "active": active, "promotion": promotion, "media_id": picture})
	}
	add("Collezione", true, false, "/products").AssertRedirect(bannersPath)
	add("Campagna attiva", true, true, "/products?category=demo").AssertRedirect(bannersPath)
	add("Bozza", false, true, "/products").AssertRedirect(bannersPath)
	add("Link mancante", true, true, "").AssertUnprocessable()
	shop.Get("/").AssertProp("banners.0.alt", "Collezione").AssertProp("banners.1.alt", "Campagna attiva").AssertPropMissing("banners.2")
	shop.Get("/promotions").AssertInertia("Promotions/Index").AssertProp("promotions.0.alt", "Campagna attiva").
		AssertProp("promotions.0.href", "/products?category=demo").AssertPropMissing("promotions.1")
	shop.Get("/en/promotions").AssertProp("promotions.0.alt", "Campagna attiva in English")
	const destination = "/products/campagna?value_1=3#foto"
	add("Offerta", true, true, destination).AssertRedirect(bannersPath)
	shop.Get("/").AssertProp("banners.2.href", "/products")
	shop.Get("/en/promotions").AssertProp("promotions.1.href", "/products")
	item := catalogProductData("campagna", "BANNER-01")
	item["name"], item["status"], item["tax_class_id"] = "Campagna", "published", catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	shop.Get("/").AssertProp("banners.2.href", destination)
	shop.Get("/en/promotions").AssertProp("promotions.1.href", destination)
	settings := map[string]any{"theme_id": "default", "palette": "retepromo", "typography": "modern", "density": "comfortable",
		"show_hero": false, "show_featured": true, "presentation_revision": 0}
	admin.PutJSON(presentationPath, settings).AssertRedirect(presentationPath)
	shop.Get("/").AssertProp("banners", []any{})
	shop.Get("/promotions").AssertProp("promotions.0.image", fmt.Sprintf("/catalog-media/%d/original", picture))
	shop.Get(fmt.Sprintf("/catalog-media/%d/original", picture)).AssertOK().AssertHeader("Content-Type", "image/png")
}

func TestAssistantAvatarRequiresModuleAndPersistsInStore(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	settings := map[string]any{"theme_id": "default", "palette": "forest", "typography": "modern", "density": "compact", "presentation_revision": 0, "assistant_avatar": "mia"}
	admin.Get(presentationPath).AssertProp("canChooseAssistant", false)
	admin.PutJSON(presentationPath, settings).AssertUnprocessable()
	shop.Get("/").AssertProp("storeStyle.assistant_avatar", "remo")
	services.From(admin.Context()).AISearch = true
	admin.Get("/admin/settings").AssertProp("canChooseAssistant", true)
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Gestore vetrina", "permissions": []string{"settings.read", "settings.write"}}).AssertRedirect(roles)
	role := catalogID(t, admin, "admin_roles", "name", "Gestore vetrina")
	editor := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	delegate := admin.NewBrowser().ActingAs(&editor)
	delegate.Get(presentationPath).AssertProp("canChooseAssistant", false)
	delegate.PutJSON(presentationPath, settings).AssertUnprocessable()
	delete(settings, "assistant_avatar")
	settings["assistant_mode"] = "search"
	delegate.PutJSON(presentationPath, settings).AssertUnprocessable()
	delete(settings, "assistant_mode")
	settings["assistant_avatar"] = "unknown"
	admin.PutJSON(presentationPath, settings).AssertUnprocessable()
	settings["assistant_avatar"] = "mia"
	for _, invalid := range []string{"1234567890123456789012345", "Nome\nnon valido"} {
		settings["assistant_name"] = invalid
		admin.PutJSON(presentationPath, settings).AssertUnprocessable()
	}
	settings["assistant_name"] = "  Èlia  "
	for i, avatar := range []string{"mia", "zeta", "lumo", "remo", "mia"} {
		settings["presentation_revision"], settings["assistant_avatar"] = i, avatar
		admin.PutJSON(presentationPath, settings).AssertRedirect(presentationPath)
		shop.Get("/").AssertProp("storeStyle.assistant_avatar", avatar).AssertProp("storeStyle.assistant_name", "Èlia")
	}
	delete(settings, "assistant_avatar")
	delete(settings, "assistant_name")
	settings["presentation_revision"] = 5
	admin.PutJSON(presentationPath, settings).AssertRedirect(presentationPath)
	admin.Get(presentationPath).AssertProp("settings.assistant_avatar", "mia").AssertProp("settings.assistant_name", "Èlia")
	settings["assistant_avatar"], settings["assistant_name"], settings["presentation_revision"] = "mia", " ", 6
	admin.PutJSON(presentationPath, settings).AssertRedirect(presentationPath)
	shop.Get("/").AssertProp("storeStyle.assistant_name", "")
	form := url.Values{"_method": {"PUT"}, "presentation[theme_id]": {"default"}, "presentation[palette]": {"forest"}, "presentation[typography]": {"modern"}, "presentation[density]": {"compact"}, "presentation[presentation_revision]": {"7"}, "presentation[assistant_avatar]": {"lumo"}, "presentation[assistant_name]": {"Luce"}}
	delegate.Post("/admin/settings", form).AssertUnprocessable()
	admin.Post("/admin/settings", form).AssertRedirect("/admin/settings")
	shop.Get("/").AssertProp("storeStyle.assistant_avatar", "lumo").AssertProp("storeStyle.assistant_name", "Luce")
	tests.New(t).Get("/").AssertProp("storeStyle.assistant_avatar", "remo").AssertProp("storeStyle.assistant_name", "")
}
