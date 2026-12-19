package feature_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/internal/mediaquota"
	"app/models"
	"app/support/media"
	"app/tests"
)

func quotaShop(t *testing.T) (string, laraveltest.Option) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "media")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := mediaquota.Init(t.Context(), root, 1); err != nil {
		t.Fatal(err)
	}
	return root, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant", "CATALOG_MEDIA_ROOT": root})
}

func TestMediaQuotaUploadTrashAndPurge(t *testing.T) {
	root, env := quotaShop(t)
	admin := tests.NewAdmin(t, env)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	upload := func(size int) *webtest.Response {
		data := make([]byte, size)
		copy(data, "%PDF-1.6")
		return admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil, webtest.File{Field: "file", Name: "guida.pdf", Content: data})
	}
	created := upload(1 << 20).AssertStatus(201).JSON[media.File]()
	url := fmt.Sprintf("%s/%d", mediaFilesPath, created.ID)
	upload(100).AssertUnprocessable().AssertInvalid("file")
	admin.PostJSON(url+"/copies", map[string]any{"name": "copia.pdf", "folder_id": 1}).AssertUnprocessable().AssertInvalid("file")
	admin.DeleteJSON(url, nil).AssertNoContent()
	upload(100).AssertUnprocessable()
	admin.PostJSON(url+"/purge", map[string]bool{"confirm": true}).AssertNoContent()
	upload(100).AssertStatus(201)
	if err := os.Remove(filepath.Join(mediaquota.Directory(root), "limit")); err != nil {
		t.Fatal(err)
	}
	upload(100).AssertUnprocessable()
	admin.AssertDatabaseCount("media_files", 1)
}

func TestMediaQuotaConcurrentWriters(t *testing.T) {
	root, env := quotaShop(t)
	first, second := tests.NewAdmin(t, env), tests.NewAdmin(t, env)
	done := make(chan error, 2)
	start := make(chan struct{})
	for i, client := range []*laraveltest.Client{first, second} {
		go func() {
			data := make([]byte, 600<<10)
			f := media.File{FolderID: 1, Name: "test.pdf", StorageKey: fmt.Sprintf("%026d", i+1), ContentType: "application/pdf", ByteSize: int64(len(data)), CreatedAt: time.Now()}
			<-start
			done <- f.Register(client.Context(), bytes.NewReader(data), media.Copies{})
		}()
	}
	close(start)
	a, b := <-done, <-done
	if !(a == nil && errors.Is(b, mediaquota.ErrFull) || b == nil && errors.Is(a, mediaquota.ErrFull)) {
		t.Fatal(a, b)
	}
	if size, err := mediaquota.Usage(t.Context(), root); err != nil || size != 600<<10 {
		t.Fatal(size, err)
	}
}

func TestMediaQuotaPreflightsRenditionsAndAcquisition(t *testing.T) {
	root, env := quotaShop(t)
	client := tests.NewAdmin(t, env)
	ctx := client.Context()
	img := webtest.FakeImage("image", "foto.png", 720, 480)
	f, c, err := media.InspectImage(ctx, bytes.NewReader(img.Content), int64(len(img.Content)))
	if err != nil {
		t.Fatal(err)
	}
	f.FolderID = 1
	f.Name = img.Name
	f.StorageKey = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	f.CreatedAt = time.Now()
	pad := filepath.Join(root, "pad")
	if err = os.WriteFile(pad, make([]byte, (1<<20)-len(img.Content)), 0600); err != nil {
		t.Fatal(err)
	}
	if err = f.Register(ctx, bytes.NewReader(img.Content), c); !errors.Is(err, mediaquota.ErrFull) {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, f.StorageKey)); !os.IsNotExist(err) {
		t.Fatal("scrittura parziale")
	}
	if err = os.Remove(pad); err != nil {
		t.Fatal(err)
	}
	if err = f.Register(ctx, bytes.NewReader(img.Content), c); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(pad, make([]byte, 1<<20), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = media.BackfillResponsive(ctx, f.ID); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(root, f.Thumbnail())); err != nil {
		t.Fatal(err)
	}
	if _, err = media.BackfillResponsive(ctx, f.ID); !errors.Is(err, mediaquota.ErrFull) {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(root, "library", "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "library", "docs", "guida.pdf"), []byte("%PDF-1.7\n%%EOF"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = media.Acquire(ctx, "docs", false); !errors.Is(err, mediaquota.ErrFull) {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("media_files", 1)
}

func TestMediaQuotaRegenerationAndPurgeMatchPhysicalBytes(t *testing.T) {
	root, env := quotaShop(t)
	admin := tests.NewAdmin(t, env)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner).WithHeader("Accept", "application/json")
	ctx := admin.Context()
	img := webtest.FakeImage("image", "foto.png", 720, 480)
	photo := admin.Upload(mediaFilesPath, nil, img).AssertStatus(201).JSON[media.File]()
	used, err := mediaquota.Usage(ctx, root)
	if err != nil || used <= int64(len(img.Content)) || used >= mediaquota.MiB-100 {
		t.Fatal(used, err)
	}
	for range 2 {
		if _, err := media.BackfillResponsive(ctx, photo.ID); err != nil {
			t.Fatal(err)
		}
	}
	upload := func(size int64) *webtest.Response {
		data := make([]byte, size)
		copy(data, "%PDF-1.6")
		return admin.Upload(mediaFilesPath, nil, webtest.File{Field: "file", Name: "manuale.pdf", Content: data})
	}
	upload(mediaquota.MiB - used + 1).AssertUnprocessable().AssertInvalid("file")
	upload(mediaquota.MiB - used).AssertStatus(201)
	url := fmt.Sprintf("%s/%d", mediaFilesPath, photo.ID)
	admin.DeleteJSON(url, nil).AssertNoContent()
	admin.PostJSON(url+"/purge", map[string]bool{"confirm": true}).AssertNoContent()
	upload(used + 1).AssertUnprocessable().AssertInvalid("file")
	upload(used).AssertStatus(201)
	if size, err := mediaquota.Usage(ctx, root); err != nil || size != mediaquota.MiB {
		t.Fatal(size, err)
	}
}

func TestDashboardMediaSpace(t *testing.T) {
	root, env := quotaShop(t)
	admin := tests.NewAdmin(t, env)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	check := func(used, limit int64) {
		t.Helper()
		page := admin.Get("/admin").AssertInertia("Admin/Dashboard").AssertProp("managedShop", true).AssertDeferred("mediaSpace").AssertPropMissing("mediaSpace")
		page.LoadDeferredProps().AssertProp("mediaSpace.used", used).AssertProp("mediaSpace.limit", limit)
	}
	check(0, mediaquota.MiB)
	upload := func() {
		data := make([]byte, 600<<10)
		copy(data, "%PDF-1.6")
		admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil, webtest.File{Field: "file", Name: "scheda.pdf", Content: data}).AssertStatus(201)
	}
	upload()
	check(600<<10, mediaquota.MiB)
	if err := mediaquota.Init(t.Context(), root, 0); err != nil {
		t.Fatal(err)
	}
	check(600<<10, 0)
	upload()
	check(1200<<10, 0)
	if err := mediaquota.Init(t.Context(), root, 1); err != nil {
		t.Fatal(err)
	}
	check(1200<<10, mediaquota.MiB)
	if err := os.Remove(filepath.Join(mediaquota.Directory(root), "limit")); err != nil {
		t.Fatal(err)
	}
	admin.Get("/admin").AssertDeferred("mediaSpace").LoadDeferredProps().AssertProp("mediaSpace", nil)
}

func TestDashboardMediaSpacePermissions(t *testing.T) {
	_, env := quotaShop(t)
	admin := tests.NewAdmin(t, env)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const roles = "/admin/settings/roles"
	for _, permission := range []string{"overview.read", "media.read", "brands.read"} {
		admin.PostJSON(roles, map[string]any{"name": permission, "permissions": []string{permission}}).AssertRedirect(roles)
		id := catalogID(t, admin, "admin_roles", "name", permission)
		user := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
			user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &id
		}))
		page := admin.NewBrowser().ActingAs(&user).Get("/admin").AssertInertia("Admin/Dashboard")
		if permission == "brands.read" {
			page.ReloadOnly("mediaSpace").AssertPropMissing("mediaSpace")
			continue
		}
		page.AssertDeferred("mediaSpace").LoadDeferredProps().AssertProp("mediaSpace.limit", mediaquota.MiB)
	}
}
