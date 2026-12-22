package shops

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveShopFiles(t *testing.T) {
	for _, tc := range []struct {
		name    string
		archive bool
	}{
		{"empty backups", false},
		{"migration archive", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "shop_0123456789abcdef01234567")
			for _, name := range []string{"backups", "error-journal/2026", "media", "media-quota", "tmp"} {
				if err := os.MkdirAll(filepath.Join(dir, name), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write := func(path string) {
				t.Helper()
				if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(filepath.Join(dir, "error-journal/2026/errors.log"))
			write(filepath.Join(dir, "media-usage"))
			write(filepath.Join(dir, "tmp/partial"))
			external := filepath.Join(root, "shared")
			write(external)
			if err := os.Symlink(external, filepath.Join(dir, "error-journal/link")); err != nil {
				t.Fatal(err)
			}
			archive := filepath.Join(dir, "backups/before.dump")
			if tc.archive {
				write(archive)
			}
			for range 2 {
				if err := removeShopFiles(dir, true); err != nil {
					t.Fatal(err)
				}
			}
			if data, err := os.ReadFile(external); err != nil || string(data) != "fixture" {
				t.Fatal("file esterno modificato")
			}
			if !tc.archive {
				if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("directory residua: %v", err)
				}
				return
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || entries[0].Name() != "backups" {
				t.Fatalf("contenuto residuo: %v, %v", entries, err)
			}
			if data, err := os.ReadFile(archive); err != nil || string(data) != "fixture" {
				t.Fatal("backup di migrazione modificato")
			}
		})
	}
}

func TestRemoveShopFilesRejectsLinkedDirectory(t *testing.T) {
	root := t.TempDir()
	target := t.TempDir()
	dir := filepath.Join(root, "shop_0123456789abcdef01234567")
	if err := os.Symlink(target, dir); err != nil {
		t.Fatal(err)
	}
	if err := removeShopFiles(dir, true); !errors.Is(err, ErrDomain) {
		t.Fatalf("directory collegata accettata: %v", err)
	}
}

func TestEraseArchivesIsolatedByShopID(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	const id = "shop_0123456789abcdef01234567"
	other := filepath.Join(root, "shop_0123456789abcdef01234568-full-other")
	for _, path := range []string{other, filepath.Join(root, id+"-full-archive"), filepath.Join(root, id+"-database-archive")} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := shopArchives(root, id, false); !errors.Is(err, ErrNode) {
		t.Fatal("copie non rilevate", err)
	}
	if err := shopArchives(root, id, true); err != nil {
		t.Fatal(err)
	}
	if err := shopArchives(root, id, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("archivio estraneo rimosso", err)
	}
	link := filepath.Join(t.TempDir(), "deleted-backups")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if err := shopArchives(link, id, true); !errors.Is(err, ErrDomain) {
		t.Fatal("radice collegata accettata", err)
	}
}
