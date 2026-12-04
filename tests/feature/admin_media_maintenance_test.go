package feature_test

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/support/media"
	"app/tests"
)

const mediaMaintenancePath = "/admin/media/maintenance"

func TestMediaTrashPurgeChecksConfirmationAndImageAssignments(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	admin.Get(mediaMaintenancePath).AssertRedirect("/admin/login")
	readerRole := catalogID(t, admin, "admin_roles", "name", "Lettore")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &readerRole
	}))
	viewer := admin.NewBrowser().ActingAs(&reader)
	viewer.Get(mediaMaintenancePath).AssertForbidden()
	viewer.PostJSON(mediaMaintenancePath, map[string]any{"kind": "purge", "confirm": true}).AssertForbidden()
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	upload := func(name string) media.File {
		t.Helper()
		id := admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
			webtest.FakeImage("image", name, 32, 32)).AssertStatus(201).JSON[media.File]().ID
		file, err := media.Files.Find[media.File](admin.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return file
	}
	path := func(file media.File) string { return fmt.Sprintf("%s/%d", mediaFilesPath, file.ID) }
	trashed := upload("cestino.png")
	assigned := upload("assegnata.png")
	later := upload("successiva.png")
	product := catalogProductData("media-manutenzione", "media-manutenzione")
	product["image_key"] = fmt.Sprintf("media:%d", assigned.ID)
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	admin.DeleteJSON(path(trashed), nil).AssertNoContent()
	// Simulate data older than the rule that blocks trashing an assigned image.
	if _, err := media.Files.WhereEq("id", assigned.ID).Update(admin.Context(), db.Values{"trashed_at": date.Now(admin.Context())}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(mediaMaintenancePath, map[string]any{"kind": "purge", "confirm": false}).AssertUnprocessable()
	admin.PostJSON(mediaMaintenancePath, map[string]any{"kind": "invalida", "confirm": true}).AssertUnprocessable()
	request := map[string]any{"kind": "purge", "confirm": true}
	run := admin.PostJSON(mediaMaintenancePath, request).AssertStatus(202).AssertJSONPath("state", "queued").JSON[media.MaintenanceRun]()
	admin.PostJSON(mediaMaintenancePath, request).AssertStatus(202).AssertJSONPath("id", run.ID)
	admin.PostJSON(mediaMaintenancePath, map[string]any{"kind": "repair", "confirm": true}).AssertUnprocessable()
	admin.Disk(media.Disk).AssertExists(trashed.Original())
	admin.Travel(time.Second)
	admin.DeleteJSON(path(later), nil).AssertNoContent()
	if err := media.RunMaintenance(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(mediaMaintenancePath).AssertOK().AssertJSONPath("state", "completed").
		AssertJSONPath("changed", 1).AssertJSONPath("skipped", 1).AssertJSONPath("failed", 0)
	admin.Get(path(trashed)).AssertNotFound()
	admin.Get(path(assigned)).AssertOK().AssertJSONPath("in_use", true)
	admin.Get(path(later)).AssertOK()
	admin.Disk(media.Disk).AssertMissing(trashed.Original()).AssertExists(assigned.Original()).AssertExists(later.Original())
}

func TestMediaCacheRepairRebuildAndClearKeepOriginals(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	upload := func(name string) media.File {
		t.Helper()
		id := admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
			webtest.FakeImage("image", name, 590, 295)).AssertStatus(201).JSON[media.File]().ID
		file, err := media.Files.Find[media.File](admin.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return file
	}
	ctx := admin.Context()
	disk := storage.Use(media.Disk)
	target, healthy, broken := upload("ripara.png"), upload("integra.png"), upload("originale-mancante.png")
	card := target.StorageKey + "/responsive-v1/card." + target.ResponsiveFormat
	small := target.StorageKey + "/responsive-v1/small." + target.ResponsiveFormat
	before, err := disk.Stat(ctx, small)
	if err != nil {
		t.Fatal(err)
	}
	source, err := disk.Get(ctx, target.Original())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{card, broken.Thumbnail(), broken.Original()} {
		if err := disk.Delete(ctx, path); err != nil {
			t.Fatal(err)
		}
	}
	if err := disk.Put(ctx, target.Thumbnail(), []byte("immagine danneggiata")); err != nil {
		t.Fatal(err)
	}
	execute := func(kind string, changed, skipped, failed int) {
		t.Helper()
		admin.PostJSON(mediaMaintenancePath, map[string]any{"kind": kind, "confirm": true}).AssertStatus(202).AssertJSONPath("state", "queued")
		if err := media.RunMaintenance(ctx); err != nil {
			t.Fatal(err)
		}
		result := admin.Get(mediaMaintenancePath).AssertOK().AssertJSONPath("state", "completed").
			AssertJSONPath("changed", changed).AssertJSONPath("skipped", skipped).AssertJSONPath("failed", failed)
		if failed > 0 {
			result.AssertJSONPath("last_failed_file_id", broken.ID)
		}
	}
	execute("repair", 1, 1, 1)
	admin.Disk(media.Disk).AssertExists(card).AssertExists(healthy.Thumbnail())
	preview := admin.Get(fmt.Sprintf("%s/%d/preview", mediaFilesPath, target.ID)).AssertOK()
	cfg, _, err := image.DecodeConfig(strings.NewReader(preview.Body))
	if err != nil || cfg.Width != 320 || cfg.Height != 160 {
		t.Fatalf("miniatura riparata non valida: %+v, %v", cfg, err)
	}
	after, err := disk.Stat(ctx, small)
	if err != nil || !before.LastModified.Equal(after.LastModified) {
		t.Fatalf("copia integra riscritta: %v, %v, %v", before.LastModified, after.LastModified, err)
	}
	execute("rebuild", 2, 0, 1)
	obsolete := target.StorageKey + "/responsive-v1/superata.png"
	if err := disk.Put(ctx, obsolete, []byte("vecchia copia")); err != nil {
		t.Fatal(err)
	}
	execute("clear", 2, 0, 1)
	admin.Disk(media.Disk).AssertMissing(obsolete).AssertExists(card).AssertExists(healthy.Original())
	admin.Disk(media.Disk).AssertContents(target.Original(), string(source))
}
