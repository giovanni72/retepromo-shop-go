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
	"app/models"
	"app/support/media"
	"app/tests"
)

const personalMedia = "/admin/account/media"

func TestPersonalMediaIsIsolatedFromOtherAdministratorsAndTheCatalog(t *testing.T) {
	disk := laraveltest.FakeDisk(media.Disk)
	shop := tests.New(t, disk)
	client := tests.AdminOnSharedDatabase(t, shop, disk, laraveltest.Env(map[string]string{"SESSION_DRIVER": "database"}))
	superuser := client.Create(factories.User.State(factories.Admin))
	other := client.NewBrowser()
	other.Post("/admin/login", credentials(superuser.Email, "password")).AssertRedirect("/admin")
	other.PostJSON("/admin/settings/roles", map[string]any{
		"name": "Catalogo senza media", "permissions": []string{"products.read"},
	}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, client, "admin_roles", "name", "Catalogo senza media")
	operator := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	owner := client.NewBrowser()
	owner.Post("/admin/login", credentials(operator.Email, "password")).AssertRedirect("/admin")
	client.Get(personalMedia).AssertRedirect("/admin/login")
	owner.Get(personalMedia).AssertInertia("Admin/Media/Index").AssertProp("personal", true)
	owner.Get(personalMedia+"/files").AssertOK().AssertJSONPath("root_id", 0).AssertJSONPath("files.total", 0)
	folder := owner.PostJSON(personalMedia+"/folders", map[string]any{"name": "Bozze"}).
		AssertStatus(201).JSON[media.Folder]()
	otherFolder := other.PostJSON(personalMedia+"/folders", map[string]any{"name": "Bozze"}).
		AssertStatus(201).JSON[media.Folder]()
	file := uploadLibraryImage(owner, personalMedia, folder.ID, "privata.png").AssertStatus(201).JSON[media.File]()
	otherFile := uploadLibraryImage(other, personalMedia, otherFolder.ID, "altra.png").AssertStatus(201).JSON[media.File]()
	shared := uploadLibraryImage(other, "/admin/media", 0, "pubblicabile.png").AssertStatus(201).JSON[media.File]()
	filePath := fmt.Sprintf("%s/files/%d", personalMedia, file.ID)
	owner.Get(personalMedia+"/files?all=true").AssertJSONPath("files.total", 1).
		AssertJSONPath("files.data.0.id", file.ID).AssertJSONPath("root_id", *folder.ParentID)
	other.Get(personalMedia+"/files?all=true").AssertJSONPath("files.total", 1).
		AssertJSONPath("files.data.0.id", otherFile.ID)
	owner.Get(filePath+"/preview").AssertOK().AssertHeader("Cache-Control", "no-store")
	owner.Get(filePath + "/download").AssertDownload("privata.png")
	for _, suffix := range []string{"", "/preview", "/download"} {
		other.Get(filePath + suffix).AssertNotFound()
	}
	other.PutJSON(filePath, map[string]any{"name": "intruso.png", "folder_id": otherFolder.ID}).AssertNotFound()
	other.PostJSON(filePath+"/copies", map[string]any{"name": "intruso.png", "folder_id": otherFolder.ID}).AssertNotFound()
	other.DeleteJSON(filePath, nil).AssertNotFound()
	other.PostJSON(filePath+"/restore", map[string]any{}).AssertNotFound()
	other.PostJSON(filePath+"/purge", map[string]any{"confirm": true}).AssertNotFound()
	other.DeleteJSON(fmt.Sprintf("%s/folders/%d", personalMedia, folder.ID), nil).AssertNotFound()
	uploadLibraryImage(owner, personalMedia, otherFolder.ID, "intruso.png").AssertUnprocessable()
	owner.PutJSON(filePath, map[string]any{"name": "privata.png", "folder_id": media.RootFolder}).AssertUnprocessable()
	owner.PostJSON(filePath+"/copies", map[string]any{"name": "intruso.png", "folder_id": otherFolder.ID}).AssertUnprocessable()
	owner.Get(mediaFilesPath).AssertForbidden()
	other.Get(mediaFilesPath+"?all=true").AssertJSONPath("files.total", 1).AssertJSONPath("files.data.0.id", shared.ID)
	other.Get(fmt.Sprintf("%s/%d/preview", mediaFilesPath, file.ID)).AssertNotFound()

	product := catalogProductData("media-privata", "media-privata")
	product["image_key"] = fmt.Sprintf("media:%d", file.ID)
	other.PostJSON(productsPath, product).AssertUnprocessable()
	shop.Get(fmt.Sprintf("/catalog-media/%d/original", file.ID)).AssertNotFound()

	avatar := adminAccount + "/avatar/media"
	owner.PostJSON(avatar, map[string]any{"media_id": shared.ID, "personal": false}).AssertForbidden()
	other.PostJSON(avatar, map[string]any{"media_id": file.ID, "personal": true}).AssertUnprocessable()
	other.PostJSON(avatar, map[string]any{"media_id": file.ID, "personal": false}).AssertUnprocessable()
	other.PostJSON(avatar, map[string]any{"media_id": shared.ID, "personal": false}).AssertRedirect(adminAccount)
	owner.PostJSON(avatar, map[string]any{"media_id": file.ID, "personal": true}).AssertRedirect(adminAccount)
	version, err := db.Table("users").WhereEq("id", operator.ID).Value[string](owner.Context(), "admin_avatar_version")
	if err != nil || version == "" {
		t.Fatalf("private image did not produce an avatar: %v", err)
	}
	profile := adminAccount + "/avatar?v=" + version
	owner.Get(profile).AssertOK().AssertHeader("Content-Type", "image/png")
	owner.DeleteJSON(filePath, nil).AssertNoContent()
	owner.PostJSON(avatar, map[string]any{"media_id": file.ID, "personal": true}).AssertUnprocessable()
	owner.Get(profile).AssertOK()
	owner.PostJSON(filePath+"/restore", map[string]any{}).AssertNoContent()
	owner.PutJSON(filePath, map[string]any{"name": "spostata.png", "folder_id": *folder.ParentID}).AssertNoContent()
	owner.PostJSON(filePath+"/copies", map[string]any{"name": "copia.png", "folder_id": folder.ID}).
		AssertStatus(201).AssertJSONPath("folder_id", folder.ID)
	owner.PutJSON(adminAccount+"/language", map[string]string{"locale": "en"}).AssertRedirect(adminAccount)
	owner.PostJSON(personalMedia+"/folders", map[string]any{"name": "Bozze"}).
		AssertUnprocessable().AssertJSONPath("errors.name.0", "A folder with this name already exists.")
	owner.PostJSON(filePath+"/copies", map[string]any{"name": "wrong-extension.txt", "folder_id": folder.ID}).
		AssertUnprocessable().AssertJSONPath("errors.name.0", "Keep the original file extension.")
	owner.PostJSON(personalMedia+"/maintenance", map[string]any{"kind": "repair", "confirm": true}).
		AssertUnprocessable().AssertJSONPath("errors.kind.0", "Choose a maintenance operation.")
}

func TestPersonalMediaTrashMaintenanceUsesOnlyTheRequestingLibrary(t *testing.T) {
	client := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	user := client.Create(factories.User.State(factories.Admin))
	another := client.Create(factories.User.State(factories.Admin))
	owner := client.NewBrowser().ActingAs(&user)
	other := client.NewBrowser().ActingAs(&another)
	privateFile := uploadLibraryImage(owner, personalMedia, 0, "mia.png").AssertStatus(201).JSON[media.File]()
	otherFile := uploadLibraryImage(other, personalMedia, 0, "altra.png").AssertStatus(201).JSON[media.File]()
	sharedFile := uploadLibraryImage(owner, "/admin/media", 0, "condivisa.png").AssertStatus(201).JSON[media.File]()
	privatePath := fmt.Sprintf("%s/files/%d", personalMedia, privateFile.ID)
	otherPath := fmt.Sprintf("%s/files/%d", personalMedia, otherFile.ID)
	sharedPath := fmt.Sprintf("%s/%d", mediaFilesPath, sharedFile.ID)
	owner.DeleteJSON(privatePath, nil).AssertNoContent()
	other.DeleteJSON(otherPath, nil).AssertNoContent()
	owner.DeleteJSON(sharedPath, nil).AssertNoContent()
	maintenance := personalMedia + "/maintenance"
	owner.PostJSON(maintenance, map[string]any{"kind": "repair", "confirm": true}).AssertUnprocessable()
	purge := map[string]any{"kind": "purge", "confirm": true}
	owner.PostJSON(maintenance, purge).AssertStatus(202)
	owner.PostJSON(mediaMaintenancePath, purge).AssertStatus(202)
	for range 2 {
		if err := media.RunMaintenance(client.Context()); err != nil {
			t.Fatal(err)
		}
	}
	owner.Get(maintenance).AssertJSONPath("state", "completed").AssertJSONPath("changed", 1)
	owner.Get(mediaMaintenancePath).AssertJSONPath("state", "completed").AssertJSONPath("changed", 1)
	owner.Get(privatePath).AssertNotFound()
	owner.Get(sharedPath).AssertNotFound()
	other.Get(personalMedia+"/files?trash=true").AssertJSONPath("files.data.0.id", otherFile.ID)
	if body := other.Get(maintenance).AssertOK().Body; body != "null" {
		t.Fatalf("maintenance status leaked across libraries: %s", body)
	}
}

func uploadLibraryImage(client *laraveltest.Client, library string, folder int64, name string) *webtest.Response {
	return client.WithHeader("Accept", "application/json").Upload(library+"/files",
		url.Values{"folder_id": {fmt.Sprint(folder)}}, webtest.FakeImage("image", name, 80, 60))
}
