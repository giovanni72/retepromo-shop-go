package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/support/media"
	"app/tests"
)

func TestHomeBannerEditorKeepsDraftAcrossPickerAndPublishesLocalizedDestinations(t *testing.T) {
	shop := tests.New(t, laraveltest.FakeDisk(media.Disk))
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const banners = "/admin/content/banners"
	const newBanner = banners + "/new"
	ctx := shop.Context()
	folder, err := media.Folders.InsertGetID(ctx, db.Values{"name": "Campagne", "parent_id": media.RootFolder})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 13; i++ {
		_, err := media.Files.InsertGetID(ctx, db.Values{
			"name": fmt.Sprintf("campagna-%02d.png", i), "folder_id": folder, "storage_key": fmt.Sprintf("campaign-%d", i),
			"content_type": "image/png", "width": 1200, "height": 400, "byte_size": 5, "created_at": date.Now(ctx),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	picture := catalogID(t, admin, "media_files", "name", "campagna-01.png")
	if err := shop.Disk(media.Disk).Put(ctx, "campaign-1/original", []byte("image")); err != nil {
		t.Fatal(err)
	}

	admin.NewBrowser().Get(newBanner).AssertRedirect("/admin/login")
	admin.Get(newBanner).AssertInertia("Admin/Content/BannerEditor")
	form := url.Values{
		"label": {"Campagna localizzata"}, "alt": {"Novità"}, "alt_en": {"New arrivals"},
		"href": {"/products?kind=novita"}, "href_en": {"/products?kind=new"},
		"sort_order": {"11"}, "active": {"true"}, "promotion": {"true"},
		"image_search": {"campagna"}, "image_folder": {strconv.FormatInt(folder, 10)},
		"editor_action": {"image-search"},
	}
	admin.Post(newBanner, form).AssertOK().AssertProp("imageCandidates.total", 13).
		AssertProp("form.href_en", "/products?kind=new")
	form.Set("editor_action", "image-page:2")
	admin.Post(newBanner, form).AssertProp("imageCandidates.current_page", 2).
		AssertProp("imageCandidates.data.0.id", picture).AssertProp("form.alt_en", "New arrivals")
	form.Set("editor_action", fmt.Sprintf("image-choose:%d", picture))
	admin.Post(newBanner, form).AssertProp("form.media_id", picture).
		AssertProp("selectedImage.name", "campagna-01.png").AssertProp("pickerOpen", false)
	admin.AssertDatabaseCount("store_home_banners", 0)

	form.Del("editor_action")
	form.Set("media_id", strconv.FormatInt(picture, 10))
	form.Set("href_en", "ftp://fixture.test/page")
	admin.Post(newBanner, form).AssertUnprocessable().AssertProp("issues.href_en.0", "Inserisci un percorso del negozio o un indirizzo HTTP(S).").
		AssertProp("form.label", "Campagna localizzata")
	form.Set("href_en", "/products?kind=new")
	admin.WithoutRedirects().Post(newBanner, form).AssertStatus(http.StatusSeeOther)
	banner := catalogID(t, admin, "store_home_banners", "label", "Campagna localizzata")
	editor := fmt.Sprintf("%s/%d", banners, banner)
	admin.Get(editor).AssertProp("form.href_en", "/products?kind=new")
	shop.Get("/").AssertProp("banners.0.href", "/products?kind=novita")
	shop.Get("/en").AssertProp("banners.0.href", "/products?kind=new").AssertProp("banners.0.alt", "New arrivals")
	shop.Get("/en/promotions").AssertProp("promotions.0.href", "/products?kind=new")
	shop.Get(fmt.Sprintf("/catalog-media/%d/original", picture)).AssertOK()

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Modifica contenuti senza libreria", "permissions": []string{"pages.read", "pages.write"}}).
		AssertRedirect("/admin/settings/roles")
	roleID := catalogID(t, admin, "admin_roles", "name", "Modifica contenuti senza libreria")
	employee := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	writer := admin.NewBrowser().ActingAs(&employee)
	writer.Get(editor).AssertProp("canReadMedia", false).AssertPropMissing("selectedImage")
	form.Set("revision", "0")
	form.Set("editor_action", "image-search")
	writer.Post(editor, form).AssertForbidden()
	form.Del("editor_action")
	otherPicture := catalogID(t, admin, "media_files", "name", "campagna-02.png")
	writer.PutJSON(editor, map[string]any{"label": "Campagna localizzata", "alt": "Novità", "media_id": otherPicture, "revision": 0}).
		AssertForbidden()
	writer.PutJSON(editor, map[string]any{
		"label": "Campagna localizzata", "alt": "Novità", "alt_en": "New arrivals", "href": "/products?kind=novita",
		"media_id": picture, "revision": 0, "active": true,
	}).AssertRedirect(banners)
	shop.Get("/en").AssertProp("banners.0.href", "/products?kind=new")

	form.Set("label", "Bozza obsoleta")
	admin.Post(editor, form).AssertStatus(http.StatusConflict).AssertProp("form.label", "Bozza obsoleta")
	form.Set("label", "Campagna localizzata")
	form.Set("revision", "1")
	form.Set("href_en", "")
	form.Del("promotion")
	admin.WithoutRedirects().Post(editor, form).AssertStatus(http.StatusSeeOther).AssertRedirect(editor)
	shop.Get("/en").AssertProp("banners.0.href", "/products?kind=novita")
	shop.Get("/en/promotions").AssertProp("promotions", []any{})

	admin.WithoutRedirects().Post(editor+"/delete", url.Values{"revision": {"2"}, "confirm": {"true"}}).
		AssertStatus(http.StatusSeeOther).AssertRedirect(banners)
	admin.Get(editor).AssertNotFound()
	shop.Get(fmt.Sprintf("/catalog-media/%d/original", picture)).AssertNotFound()
}
