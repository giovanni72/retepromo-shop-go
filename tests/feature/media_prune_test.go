package feature_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/support/media"
	"app/tests"
)

func TestMediaPruneKeepsRegisteredFilesAndRemovesOnlyOldTechnicalBytes(t *testing.T) {
	root := t.TempDir()
	admin := tests.NewAdmin(t, laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": root}))
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	created := admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.FakeImage("image", "copertina.png", 640, 480)).AssertStatus(201).JSON[media.File]()
	file, err := media.Files.Find[media.File](admin.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	older := time.Now().Add(-25 * time.Hour)
	for _, path := range []string{file.Original(), file.Thumbnail()} {
		if err := os.Chtimes(filepath.Join(root, path), older, older); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, file.StorageKey, "responsive-v1")); err != nil {
		t.Fatal(err)
	}
	orphan := strings.Repeat("A", 26)
	mixed := strings.Repeat("B", 26)
	fresh := strings.Repeat("C", 26)
	temporary := ".laravel-storage-" + strings.Repeat("D", 26)
	known := []string{
		file.Original(), file.Thumbnail(), mixed + "/manuale.pdf",
		fresh + "/original", "library/" + orphan + "/original",
		"backup/original", strings.Repeat("E", 26) + "/original",
	}
	debris := []string{
		orphan + "/original", orphan + "/responsive-v1/card.jpeg", mixed + "/thumbnail.png",
		orphan + "/" + temporary, file.StorageKey + "/responsive-v1/" + temporary,
	}
	for _, path := range debris {
		writePruneFixture(t, root, path, older)
	}
	for _, path := range known[2:6] {
		stamp := older
		if strings.HasPrefix(path, fresh) {
			stamp = time.Now().Add(-time.Hour)
		}
		writePruneFixture(t, root, path, stamp)
	}
	external := t.TempDir()
	writePruneFixture(t, external, "original", older)
	if err := os.Symlink(external, filepath.Join(root, strings.Repeat("E", 26))); err != nil {
		t.Fatal(err)
	}
	mediaFile := fmt.Sprintf("%s/%d", mediaFilesPath, file.ID)
	admin.DeleteJSON(mediaFile, nil).AssertNoContent()

	admin.Command("media:prune --dry-run").AssertSuccessful().AssertOutputContains("File da eliminare: 5")
	for _, path := range debris {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			t.Fatalf("l’anteprima ha cambiato %q: %v", path, err)
		}
	}
	admin.Command("media:prune").AssertSuccessful().AssertOutputContains("File eliminati: 5")
	for _, path := range append(debris, orphan) {
		if _, err := os.Lstat(filepath.Join(root, path)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("il residuo %q risulta ancora presente: %v", path, err)
		}
	}
	for _, path := range known {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			t.Fatalf("file %q modificato dalla pulizia: %v", path, err)
		}
	}
	admin.AssertDatabaseCount("media_files", 1)
	admin.PostJSON(mediaFile+"/restore", map[string]bool{}).AssertNoContent()
	admin.Get(mediaFile + "/preview").AssertOK()
	admin.Command("media:prune").AssertSuccessful().AssertOutputContains("File eliminati: 0")
}

func TestMediaPruneSkipsAStorageKeyDuringPublication(t *testing.T) {
	root := t.TempDir()
	settings := laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": root})
	client := tests.NewAdmin(t, settings)
	collector := tests.NewAdmin(t, settings)
	ctx, cancel := context.WithTimeout(client.Context(), 15*time.Second)
	defer cancel()
	pdf := []byte("%PDF-1.6\nDocumento di prova\n%%EOF")
	file := media.File{
		FolderID: media.RootFolder, Name: "scheda.pdf", StorageKey: strings.Repeat("F", 26),
		ContentType: "application/pdf", ByteSize: int64(len(pdf)), CreatedAt: time.Now(),
	}
	source := &pauseBeforeMediaWrite{reader: bytes.NewReader(pdf), started: make(chan struct{}), resume: make(chan struct{})}
	unblock := sync.OnceFunc(func() { close(source.resume) })
	defer unblock()
	done := make(chan error, 1)
	go func() { done <- file.Register(ctx, source, media.Copies{}) }()
	select {
	case <-source.started:
	case err := <-done:
		t.Fatalf("scrittura terminata prima della sospensione: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	directory := filepath.Join(root, file.StorageKey)
	staged, err := os.ReadDir(directory)
	if err != nil || len(staged) != 1 {
		t.Fatalf("file temporaneo atteso: %v, %v", staged, err)
	}
	older := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(filepath.Join(directory, staged[0].Name()), older, older); err != nil {
		t.Fatal(err)
	}
	pruneCtx, stop := context.WithTimeout(collector.Context(), 5*time.Second)
	defer stop()
	report, err := media.Prune(pruneCtx, false)
	if err != nil || report.Busy != 1 || report.Files != 0 {
		t.Fatalf("la pulizia non ha rispettato la pubblicazione: %+v, %v", report, err)
	}
	unblock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	client.AssertDatabaseHas("media_files", db.Values{"id": file.ID, "storage_key": file.StorageKey})
	duplicate := file
	if err := duplicate.Register(ctx, strings.NewReader("contenuto diverso"), media.Copies{}); err == nil {
		t.Fatal("riuso di una chiave già registrata")
	}
	saved, err := os.ReadFile(filepath.Join(root, file.Original()))
	if err != nil || !bytes.Equal(saved, pdf) {
		t.Fatalf("originale alterato dopo la pubblicazione: %q, %v", saved, err)
	}
}

func writePruneFixture(t *testing.T, root, name string, modified time.Time) {
	t.Helper()
	filename := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filename, modified, modified); err != nil {
		t.Fatal(err)
	}
}

type pauseBeforeMediaWrite struct {
	reader  *bytes.Reader
	started chan struct{}
	resume  chan struct{}
	once    sync.Once
}

func (source *pauseBeforeMediaWrite) Read(buf []byte) (int, error) {
	source.once.Do(func() {
		close(source.started)
		<-source.resume
	})
	return source.reader.Read(buf)
}

func TestMediaCommandsSkipOverlappingRuns(t *testing.T) {
	shop := tests.New(t, laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": t.TempDir(), "CACHE_STORE": "database"}))
	ctx := shop.Context()
	for _, name := range []string{"media:prune", "media:acquire", "media:build-responsive"} {
		// Simulate a first CLI process holding the Laravel 0.4 command lock.
		lock := cache.Lock(fmt.Sprintf("framework/command:%d:%s", len(name), name), time.Hour)
		if held, err := lock.Acquire(ctx); err != nil || !held {
			t.Fatalf("%s: %v, %v", name, held, err)
		}
		shop.Command(name).AssertSuccessful().AssertOutputContains("[" + name + "] command is already running")
		shop.Command(name + " --isolated=12").AssertExitCode(12)
		if released, err := lock.Release(ctx); err != nil || !released {
			t.Fatalf("%s release: %v, %v", name, released, err)
		}
	}
	shop.Command("media:prune --dry-run").AssertSuccessful().AssertOutputContains("File da eliminare: 0")
	shop.Command("media:build-responsive").AssertSuccessful().AssertOutputContains("Immagini elaborate: 0")
}
