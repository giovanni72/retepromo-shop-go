package feature_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/support/media"
	"app/tests"
)

func TestPopupsPublicationAndViews(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	const path = "/admin/content/popups"
	admin.Get(path).AssertRedirect("/admin/login")
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(path).AssertInertia("Admin/Content/Popups")
	input := map[string]any{"kind": "modal", "tone": "light", "body": "Novità", "title": "Estate", "body_en": "News", "targets": "/\n/products/*", "active": true, "starts": "2000-01-01T00:00", "ends": "2099-12-31T23:59"}
	admin.PostJSON(path, input).AssertRedirect(path)
	id := catalogID(t, admin, "store_popups", "title", "Estate")
	endpoint := fmt.Sprintf("%s/%d", path, id)
	shop.Get("/").AssertProp("popups.0.body", "Novità").AssertProp("popups.0.expires_at", time.Date(2099, 12, 31, 22, 59, 0, 0, time.UTC).Unix())
	shop.Get("/en").AssertProp("popups.0.body", "News")
	shop.Get("/products").AssertProp("popups", []any{})
	view := map[string]any{"id": id, "revision": 0, "path": "/"}
	shop.PostJSON("/popup-views", view).AssertForbidden()
	customer := createVerifiedCustomer(t, shop, "popup@example.test", models.PrivateCustomer)
	shop = shop.ActingAs(&customer)
	shop.Get("/").AssertProp("popups.0.id", id)
	shop.PostJSON("/popup-views", view).AssertNoContent()
	shop.PostJSON("/popup-views", view).AssertNoContent()
	shop.AssertDatabaseCount("store_popup_views", 1)
	shop.Get("/").AssertProp("popups", []any{})
	input["revision"], input["kind"] = 0, "fixed"
	admin.PutJSON(endpoint, input).AssertRedirect(path)
	admin.PutJSON(endpoint, input).AssertUnprocessable()
	shop.Get("/").AssertProp("popups.0.kind", "fixed")
	admin.DeleteJSON(endpoint, map[string]any{"revision": 1, "confirm": true}).AssertRedirect(path)
	shop.Get("/").AssertProp("popups", []any{})
	shop.AssertDatabaseCount("store_popup_views", 0)
}

func TestPopupSchedulePriorityAndValidation(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const path = "/admin/content/popups"
	input := map[string]any{"kind": "fixed", "tone": "light", "body": "Avviso", "active": true}
	for key, bad := range map[string]any{"kind": "unknown", "tone": "bad", "href": "javascript:alert(1)", "targets": "//external", "starts": "0000-01-01T10:00", "ends": "yesterday", "delay": -1, "priority": 10000, "body": ""} {
		old, ok := input[key]
		input[key] = bad
		admin.PostJSON(path, input).AssertUnprocessable()
		if ok {
			input[key] = old
		} else {
			delete(input, key)
		}
	}
	for i, title := range []string{"Uno", "Due", "Scaduto", "Futuro", "Bozza"} {
		input["title"], input["priority"] = title, i
		input["starts"], input["ends"] = "", ""
		if i == 2 {
			input["ends"] = "2001-01-01T12:00"
		}
		if i == 3 {
			input["starts"] = "2099-01-01T12:00"
		}
		if i == 4 {
			input["active"] = false
		}
		admin.PostJSON(path, input).AssertRedirect(path)
	}
	shop.Get("/").AssertProp("popups.0.title", "Due")
}

func TestPopupBrowserFixtures(t *testing.T) {
	dir := os.Getenv("POPUP_FIXTURES")
	if dir == "" {
		t.Skip("set POPUP_FIXTURES to export pages for tests/popups.mjs")
	}
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const path = "/admin/content/popups"
	for _, kind := range []string{"modal", "slide", "banner", "fixed"} {
		admin.PostJSON(path, map[string]any{"kind": kind, "title": "Test " + kind, "href": "/promotions", "body": "Novità in negozio", "tone": "ocean", "active": true}).AssertRedirect(path)
	}
	for name, html := range map[string]string{
		"english": shop.Get("/en").AssertOK().Body,
		"shop":    shop.Get("/").AssertOK().Body,
		"admin":   admin.Get(path).AssertOK().Body,
		"banner":  admin.Get("/admin/content/banners/new").AssertOK().Body,
		"brand":   admin.Get("/admin/catalog/brands/new").AssertOK().Body,
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(html), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPopupImageAndReadOnlyAccess(t *testing.T) {
	shop := tests.New(t, laraveltest.FakeDisk(media.Disk))
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const path = "/admin/content/popups"
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettore popup", "permissions": []string{"pages.read"}}).AssertRedirect("/admin/settings/roles")
	roleID := catalogID(t, admin, "admin_roles", "name", "Lettore popup")
	employee := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	reader := admin.NewBrowser().ActingAs(&employee)
	reader.Get(path).AssertProp("canWrite", false)
	reader.PostJSON(path, nil).AssertForbidden()
	ctx := shop.Context()
	id, err := media.Files.InsertGetID(ctx, db.Values{"folder_id": media.RootFolder, "name": "popup.png", "storage_key": "popup-fixture", "content_type": "image/png", "width": 800, "height": 480, "byte_size": 1, "created_at": date.Now(ctx)})
	if err != nil {
		t.Fatal(err)
	}
	if err := shop.Disk(media.Disk).Put(ctx, "popup-fixture/original", []byte("image")); err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"kind": "slide", "tone": "light", "media_id": id, "title": "Foto", "active": true, "starts": "2099-01-01T10:00"}
	admin.PostJSON(path, input).AssertRedirect(path)
	endpoint := fmt.Sprintf("%s/%d", path, catalogID(t, admin, "store_popups", "title", "Foto"))
	image := fmt.Sprintf("/catalog-media/%d/original", id)
	shop.Get(image).AssertNotFound()
	library := fmt.Sprintf("/admin/media/files/%d", id)
	admin.Get(library).AssertJSONPath("uses.0.admin_url", path)
	admin.DeleteJSON(library, nil).AssertUnprocessable()
	input["revision"], input["starts"] = 0, ""
	reader.PutJSON(endpoint, input).AssertForbidden()
	reader.DeleteJSON(endpoint, map[string]any{"revision": 0, "confirm": true}).AssertForbidden()
	admin.PutJSON(endpoint, input).AssertRedirect(path)
	shop.Get(image).AssertOK()
}
