package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/support/media"
	"app/tests"
)

func TestHomeBannersPublishManagedMediaAndProtectItsReferences(t *testing.T) {
	shop := tests.New(t, laraveltest.FakeDisk(media.Disk))
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := shop.Context()
	id, err := media.Files.InsertGetID(ctx, db.Values{"folder_id": 1, "name": "home.png", "storage_key": "home-fixture", "content_type": "image/png", "width": 1200, "height": 480, "byte_size": 1, "created_at": date.Now(ctx)})
	if err != nil {
		t.Fatal(err)
	}
	if err := shop.Disk(media.Disk).Put(ctx, "home-fixture/original", []byte("image")); err != nil {
		t.Fatal(err)
	}
	const path = "/admin/content/banners"
	admin.Get(path).AssertInertia("Admin/Content/Banners")
	input := map[string]any{"label": "Demo", "alt": "Novità della settimana", "href": "/products", "media_id": id}
	admin.PostJSON(path, input).AssertRedirect(path)
	banner := catalogID(t, admin, "store_home_banners", "label", "Demo")
	url := fmt.Sprintf("%s/%d", path, banner)
	image := fmt.Sprintf("/catalog-media/%d/original", id)
	library := fmt.Sprintf("/admin/media/files/%d", id)
	shop.Get("/").AssertProp("banners", []any{})
	shop.Get(image).AssertNotFound()
	admin.Get(library).AssertJSONPath("uses.0.admin_url", path)
	admin.DeleteJSON(library, nil).AssertUnprocessable()
	input["revision"], input["active"] = 0, true
	admin.PutJSON(url, input).AssertRedirect(path)
	shop.Get("/").AssertProp("banners.0.image", image).AssertProp("banners.0.alt", "Novità della settimana")
	shop.Get(image).AssertOK().AssertHeader("Content-Type", "image/png")
	admin.DeleteJSON(url, map[string]any{"revision": 1, "confirm": true}).AssertRedirect(path)
	shop.Get(image).AssertNotFound()
	admin.DeleteJSON(library, nil).AssertNoContent()
}

func TestStoreIdentityPublishesBrandingAndProtectsReferencedMedia(t *testing.T) {
	shop := tests.New(t, laraveltest.FakeDisk(media.Disk))
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := shop.Context()
	id, err := media.Files.InsertGetID(ctx, db.Values{"folder_id": 1, "name": "brand.png", "storage_key": "brand-fixture", "content_type": "image/png", "width": 64, "height": 64, "byte_size": 1, "created_at": date.Now(ctx)})
	if err != nil {
		t.Fatal(err)
	}
	for _, rendition := range []string{"original", "thumbnail.png"} {
		if err := shop.Disk(media.Disk).Put(ctx, "brand-fixture/"+rendition, []byte("image")); err != nil {
			t.Fatal(err)
		}
	}
	const path = "/admin/content/identity"
	image := fmt.Sprintf("/catalog-media/%d/original", id)
	icon := fmt.Sprintf("/catalog-media/%d/thumbnail", id)
	library := fmt.Sprintf("/admin/media/files/%d", id)
	admin.Get(path).AssertInertia("Admin/Content/Identity").AssertProp("store.revision", 0)
	shop.Get(image).AssertNotFound()
	input := map[string]any{"revision": 0, "name": "Marchio di prova", "contact_email": "negozio@example.com", "country": "IT", "logo_media_id": id, "favicon_media_id": id}
	admin.PutJSON(path, input).AssertRedirect(path)
	admin.Get("/admin/settings").AssertProp("storeBranding.logo", "/admin/branding/logo").AssertProp("storeBranding.favicon", "/admin/branding/favicon")
	shop.Get("/").AssertProp("name", "Marchio di prova").AssertProp("storeContact.email", "negozio@example.com").
		AssertProp("storeBranding.logo", image).AssertProp("storeBranding.favicon", icon).
		AssertSee(`rel="icon" href="` + icon + `"`).AssertDontSee(`href="/favicon.ico`)
	shop.Get(image).AssertOK().AssertHeader("Content-Type", "image/png")
	shop.Get(icon).AssertOK()
	admin.Get(library).AssertJSONPath("uses.0.admin_url", path).AssertJSONPath("uses.1.admin_url", path)
	admin.DeleteJSON(library, nil).AssertUnprocessable()
	admin.PutJSON(path, map[string]any{"revision": 0}).AssertUnprocessable()
	admin.PutJSON(path, map[string]any{"revision": 1}).AssertRedirect(path)
	shop.Get("/").AssertSee(`rel="icon" href="/favicon.ico?v=b211bbee1553"`)
	admin.Get("/admin/branding/logo").AssertNotFound()
	admin.Get("/admin/branding/favicon").AssertNotFound()
	shop.Get(image).AssertNotFound()
	admin.DeleteJSON(library, nil).AssertNoContent()
}

func TestShopBrandingBeforeAdminLogin(t *testing.T) {
	guest := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	ctx := guest.Context()
	guest.Get("/admin/login").AssertOK().AssertSee(`rel="icon" href="/favicon.ico?v=b211bbee1553"`)
	guest.Get("/admin/branding/logo").AssertNotFound()
	id, err := media.Files.InsertGetID(ctx, db.Values{"folder_id": 1, "name": "brand.png", "storage_key": "brand-fixture", "content_type": "image/png", "width": 120, "height": 120, "byte_size": 5, "created_at": date.Now(ctx)})
	if err != nil {
		t.Fatal(err)
	}
	for _, asset := range []string{"original", "thumbnail.png"} {
		if err := guest.Disk(media.Disk).Put(ctx, "brand-fixture/"+asset, []byte("image")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(ctx, db.Values{"name": "Negozio test", "logo_media_id": id, "favicon_media_id": id, "maintenance_enabled": true}); err != nil {
		t.Fatal(err)
	}
	guest.Get("/admin/login").AssertOK().AssertProp("name", "Negozio test").AssertProp("storeBranding.logo", "/admin/branding/logo").AssertSee(`rel="icon" href="/admin/branding/favicon"`)
	guest.Get("/admin/branding/logo").AssertOK().AssertHeader("Content-Type", "image/png")
	guest.Get("/admin/branding/favicon").AssertOK().AssertHeader("Content-Type", "image/png")
	guest.Get("/admin/branding/other").AssertNotFound()
}
