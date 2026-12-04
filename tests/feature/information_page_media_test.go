package feature_test

import (
	"fmt"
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

func TestInformationPageImagesFollowPublicationAndLocale(t *testing.T) {
	storage := laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": t.TempDir()})
	shop := tests.New(t, storage)
	admin := tests.AdminOnSharedDatabase(t, shop, storage)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	upload := func(name string) int64 {
		t.Helper()
		admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
			webtest.FakeImage("image", name, 880, 440)).AssertStatus(201)
		return catalogID(t, admin, "media_files", "name", name)
	}
	italian, english := upload("pagina-it.png"), upload("pagina-en.png")
	const pages = "/admin/content/pages"
	const path = "/pages/guida-con-immagini"
	pathEN := "/en" + path
	itImage := fmt.Sprintf("/catalog-media/%d/card", italian)
	enImage := fmt.Sprintf("/catalog-media/%d/card", english)
	itFile := fmt.Sprintf("%s/%d", mediaFilesPath, italian)
	enFile := fmt.Sprintf("%s/%d", mediaFilesPath, english)
	itBody := fmt.Sprintf(`<p>Prima</p><img data-media-id="%d" alt="Misure &amp; dettagli" src="/ignored.jpg" srcset="/ignored.jpg 1w" onclick="ignored()"><p>Dopo</p>`, italian)
	enBody := fmt.Sprintf(`<img alt="English photo" data-media-id="%d">`, english)
	input := map[string]any{"slug": "guida-con-immagini", "name": "Guida con immagini", "name_en": "Guide with images",
		"body": itBody, "rich": true, "published": false}
	admin.WithoutRedirects().PostJSON(pages, input).AssertStatus(302)
	id := catalogID(t, admin, "store_pages", "slug", "guida-con-immagini")
	edit := fmt.Sprintf("%s/%d", pages, id)
	admin.Get(edit).AssertProp("entry.body", fmt.Sprintf(`<p>Prima</p><img data-media-id="%d" alt="Misure &amp; dettagli"/><p>Dopo</p>`, italian))
	admin.Get(itFile).AssertJSONPath("in_use", true).AssertJSONPath("uses.0.admin_url", edit).
		AssertJSONPath("uses.0.role", "Pagina informativa (italiano)")
	admin.DeleteJSON(itFile, nil).AssertUnprocessable()
	shop.Get(path).AssertNotFound()
	shop.Get(itImage).AssertNotFound()

	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Redazione pagine", "permissions": []string{"pages.write"}}).AssertRedirect(roles)
	role := catalogID(t, admin, "admin_roles", "name", "Redazione pagine")
	editor := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	pageEditor := admin.NewBrowser().ActingAs(&editor)
	pageEditor.Get(itFile).AssertForbidden()
	input["revision"], input["published"] = 0, true
	pageEditor.PutJSON(edit, input).AssertRedirect(edit)
	for _, localizedPath := range []string{path, pathEN} {
		rendered := shop.Get(localizedPath).AssertInertia("Shop/Content/Page").Prop[string]("body")
		if !strings.Contains(rendered, itImage+" 512w") || !strings.Contains(rendered, `width="880" height="440"`) ||
			!strings.Contains(rendered, `alt="Misure &amp; dettagli"`) || strings.Contains(rendered, "/ignored.jpg") ||
			strings.Contains(rendered, "onclick") || strings.Contains(rendered, "data-media-id") {
			t.Fatalf("contenuto pubblico inatteso (%s): %q", localizedPath, rendered)
		}
	}
	tag := shop.Get(itImage).AssertOK().Header.Get("ETag")
	if tag == "" {
		t.Fatal("immagine senza ETag")
	}
	shop.WithHeader("If-None-Match", tag).Head(itImage).AssertStatus(304)

	input["revision"], input["body_en"], input["rich_en"] = 1, enBody, true
	pageEditor.PutJSON(edit, input).AssertForbidden()
	shop.Get(enImage).AssertNotFound()
	input["body_en"] = `<img data-media-id="0042" alt="">`
	admin.PutJSON(edit, input).AssertUnprocessable().AssertJSONPath("errors.body_en.0", "Seleziona un’immagine valida dalla libreria.")
	input["body_en"] = enBody + enBody
	admin.PutJSON(edit, input).AssertRedirect(edit)
	admin.AssertDatabaseCount("store_page_media", 2)
	shop.Get(enImage).AssertOK()
	rendered := shop.Get(pathEN).Prop[string]("body")
	if strings.Contains(rendered, itImage) || strings.Count(rendered, enImage+" 512w") != 2 {
		t.Fatalf("immagini inglesi inattese: %q", rendered)
	}

	input["revision"], input["published"] = 2, false
	admin.PutJSON(edit, input).AssertRedirect(edit)
	shop.WithHeader("If-None-Match", tag).Get(itImage).AssertNotFound()
	shop.Get(enImage).AssertNotFound()
	admin.DeleteJSON(enFile, nil).AssertUnprocessable()
	admin.DeleteJSON(edit, map[string]any{"revision": 3, "confirm": true}).AssertRedirect(pages)
	admin.AssertDatabaseMissing("store_page_media", db.Values{"page_id": id})
	admin.DeleteJSON(itFile, nil).AssertNoContent()
	admin.DeleteJSON(enFile, nil).AssertNoContent()
}
