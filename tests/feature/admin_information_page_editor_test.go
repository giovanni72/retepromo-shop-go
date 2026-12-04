package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestInformationPageNativeEditorPublishesTranslationsMenusAndManagedImages(t *testing.T) {
	storage := laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": t.TempDir()})
	shop := tests.New(t, storage)
	admin := tests.AdminOnSharedDatabase(t, shop, storage)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const pages = "/admin/content/pages"
	const create = pages + "/new"
	const original = "/pages/guida-nativa"
	admin.Upload(mediaFilesPath, nil, webtest.FakeImage("image", "guida-nativa.png", 880, 440)).AssertStatus(201)
	picture := catalogID(t, admin, "media_files", "name", "guida-nativa.png")
	imagePath := fmt.Sprintf("/catalog-media/%d/card", picture)

	admin.NewBrowser().Get(create).AssertRedirect("/admin/login")
	admin.Get(create).AssertInertia("Admin/Content/PageForm").AssertProp("activeLanguage", "it")
	form := url.Values{
		"slug": {"guida-nativa"}, "name": {"Guida nativa"}, "name_en": {"Native guide"}, "sort_order": {"8"},
		"header_menu": {"true"}, "footer_menu": {"true"}, "published": {"true"}, "active_language": {"en"},
	}
	admin.Post(create, form).AssertUnprocessable().AssertProp("issues.body.0", "Inserisci il contenuto della pagina prima di pubblicarla.").
		AssertProp("form.name_en", "Native guide").AssertProp("activeLanguage", "it")
	admin.AssertDatabaseCount("store_pages", 0)

	form.Del("published")
	admin.WithoutRedirects().Post(create, form).AssertStatus(http.StatusSeeOther)
	id := catalogID(t, admin, "store_pages", "slug", "guida-nativa")
	editor := fmt.Sprintf("%s/%d", pages, id)
	admin.Get(editor+"?language=en").AssertProp("activeLanguage", "en").AssertProp("entry.published", false)
	shop.Get(original).AssertNotFound()
	form.Set("revision", "0")
	form.Set("body", "Consegna e ritiro")
	form.Set("body_en", "<p>Delivery and pickup</p>")
	form.Set("rich_en", "true")
	form.Set("picker_action", "open:en")
	admin.Post(editor, form).AssertProp("picker.locale", "en").AssertProp("form.body_en", "<p>Delivery and pickup</p>").
		AssertProp("picker.images.total", 1)
	form.Set("picker_locale", "en")
	form.Set("image_search", "guida")
	form.Set("picker_action", fmt.Sprintf("choose:%d", picture))
	admin.Post(editor, form).AssertProp("picker.selected.id", picture)
	form.Set("picker_action", "insert")
	form.Set("image_id", fmt.Sprint(picture))
	form.Set("image_alt", `Guide "image" & dimensions`)
	withImage := admin.Post(editor, form).AssertProp("activeLanguage", "en").Prop[string]("form.body_en")
	if !strings.Contains(withImage, `alt="Guide &#34;image&#34; &amp; dimensions"`) {
		t.Fatalf("riferimento immagine senza testo alternativo preservato: %q", withImage)
	}
	admin.AssertDatabaseCount("store_page_media", 0)
	shop.Get(imagePath).AssertNotFound()

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Redazione senza libreria", "permissions": []string{"pages.write"}}).
		AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Redazione senza libreria")
	writer := admin.NewBrowser().ActingAs(new(admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))))
	writer.Post(editor, form).AssertForbidden()
	form.Del("picker_action")
	form.Set("body_en", withImage)
	form.Set("published", "true")
	writer.Post(editor, form).AssertForbidden()

	admin.WithoutRedirects().Post(editor, form).AssertStatus(http.StatusSeeOther).AssertRedirect(editor + "?language=en")
	shop.Get(original).AssertProp("body", "Consegna e ritiro").AssertProp("rich", false)
	publicEnglish := shop.Get("/en"+original).AssertProp("name", "Native guide").Prop[string]("body")
	if !strings.Contains(publicEnglish, imagePath) || strings.Contains(publicEnglish, "data-media-id") {
		t.Fatalf("immagine pubblica non risolta: %q", publicEnglish)
	}
	shop.Get("/").AssertProp("contentNavigation.0.slug", "guida-nativa").
		AssertProp("contentNavigation.0.header_menu", true).AssertProp("contentNavigation.0.footer_menu", true)
	admin.AssertDatabaseHas("store_page_media", db.Values{"page_id": id, "media_id": picture, "locale": "en"})

	form.Set("name_en", "Unsaved older title")
	admin.Post(editor, form).AssertStatus(http.StatusConflict).AssertProp("form.name_en", "Unsaved older title")
	form.Set("revision", "1")
	form.Set("name_en", "Native guide")
	form.Set("slug", "guida-aggiornata")
	admin.WithoutRedirects().Post(editor, form).AssertStatus(http.StatusSeeOther)
	shop.WithoutRedirects().Get("/en" + original).AssertStatus(http.StatusMovedPermanently).AssertRedirect("/en/pages/guida-aggiornata")
	admin.WithoutRedirects().Post(editor+"/delete", url.Values{"revision": {"2"}, "confirm": {"true"}}).
		AssertStatus(http.StatusSeeOther).AssertRedirect(pages)
	shop.Get("/en/pages/guida-aggiornata").AssertNotFound()
	shop.Get(imagePath).AssertNotFound()
	admin.AssertDatabaseMissing("store_page_media", db.Values{"page_id": id})
}
