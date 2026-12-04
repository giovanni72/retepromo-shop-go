package feature_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/support/media"
	"app/tests"
)

func TestMediaAcquisitionPreservesFoldersOriginalsAndPurgeReceipts(t *testing.T) {
	root := t.TempDir()
	settings := laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": root})
	admin := tests.NewAdmin(t, settings)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	source := filepath.Join(root, "library", "Catalogo", "Schede")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(source, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 720, 480))); err != nil {
		t.Fatal(err)
	}
	guide := []byte("%PDF-1.7\nScheda tecnica\n%%EOF")
	write("foto.png", imageBytes.Bytes())
	write("scheda.pdf", guide)
	write("falso.pdf", []byte("solo testo"))
	write("foto.tmp", imageBytes.Bytes())
	external := filepath.Join(t.TempDir(), "esterna.pdf")
	if err := os.WriteFile(external, guide, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(source, "esterna.pdf")); err != nil {
		t.Fatal(err)
	}
	admin.Command("media:acquire --directory ../").AssertFailed()
	admin.Command("media:acquire --dry-run --directory Catalogo").AssertSuccessful().
		AssertOutputContains("Da acquisire: 2").AssertOutputContains("Scartati: 2")
	admin.AssertDatabaseCount("media_folders", 1)
	admin.AssertDatabaseCount("media_files", 0)
	admin.AssertDatabaseCount("media_acquired_sources", 0)
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "library" {
		t.Fatalf("l’anteprima ha scritto nello storage: %v, %v", entries, err)
	}

	admin.Command("media:acquire").AssertSuccessful().AssertOutputContains("Acquisiti: 2")
	parent := catalogID(t, admin, "media_folders", "name", "Catalogo")
	child := catalogID(t, admin, "media_folders", "name", "Schede")
	admin.AssertDatabaseHas("media_folders", db.Values{"id": child, "parent_id": parent})
	id := catalogID(t, admin, "media_files", "name", "scheda.pdf")
	ctx := admin.Context()
	doc, err := media.Files.Find[media.File](ctx, id)
	if err != nil || doc.IsImage() || doc.FolderID != child {
		t.Fatalf("documento non registrato nella cartella: %+v, %v", doc, err)
	}
	if original, err := os.ReadFile(filepath.Join(root, doc.Original())); err != nil || !bytes.Equal(original, guide) {
		t.Fatalf("copia dell’originale non valida: %q, %v", original, err)
	}
	admin.Command("media:acquire --directory Catalogo/Schede").AssertSuccessful().
		AssertOutputContains("Acquisiti: 0").AssertOutputContains("Già acquisiti: 2")
	if _, err := os.Stat(filepath.Join(root, "library", "catalogo")); err == nil {
		admin.Command("media:acquire --directory catalogo/schede").AssertSuccessful().
			AssertOutputContains("Acquisiti: 0").AssertOutputContains("Già acquisiti: 2")
	}
	admin.AssertDatabaseCount("media_files", 2)

	write("scheda.pdf", []byte("%PDF-1.7\nNuova scheda\n%%EOF"))
	admin.Command("media:acquire").AssertSuccessful().AssertOutputContains("Acquisiti: 1")
	admin.AssertDatabaseHas("media_files", db.Values{"name": "scheda-2.pdf", "folder_id": child})
	url := fmt.Sprintf("%s/%d", mediaFilesPath, id)
	admin.DeleteJSON(url, nil).AssertNoContent()
	admin.PostJSON(url+"/purge", map[string]bool{"confirm": true}).AssertNoContent()
	admin.AssertDatabaseHas("media_acquired_sources", db.Values{"source_path": "Catalogo/Schede/scheda.pdf", "media_id": nil})
	write("scheda.pdf", guide)
	admin.Command("media:acquire").AssertSuccessful().
		AssertOutputContains("Acquisiti: 0").AssertOutputContains("Già acquisiti: 2")
	admin.AssertDatabaseCount("media_files", 2)
	if original, err := os.ReadFile(filepath.Join(source, "foto.png")); err != nil || !bytes.Equal(original, imageBytes.Bytes()) {
		t.Fatalf("sorgente dell’immagine alterata: %v", err)
	}
}
