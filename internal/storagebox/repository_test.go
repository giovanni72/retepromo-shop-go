package storagebox

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestStorageBoxStream(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" {
		t.Skip("scripts/test-storage-box.sh")
	}
	v := Repository{os.Getenv("RESTIC_REPOSITORY"), os.Getenv("RESTIC_PASSWORD_FILE"), "node1", 0}
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "image"), make([]byte, 1024*1024), 0600); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	id, n, e := v.Save(ctx, "shop_test", "media", Media, func(w io.Writer) error {
		a := tar.NewWriter(w)
		if e := AddTree(ctx, a, dir, "media"); e != nil {
			return e
		}
		return a.Close()
	})
	if e != nil || n < 1024*1024 || !ID.MatchString(id) {
		t.Fatal(id, n, e)
	}
	if e = v.Read(ctx, id, Media, func(r io.Reader) error { return Verify(ctx, Media, r) }); e != nil {
		t.Fatal(e)
	}
	fail := errors.New("source failed")
	if id, _, e = v.Save(ctx, "shop_test", "broken", Database, func(w io.Writer) error { w.Write([]byte("partial")); return fail }); !errors.Is(e, fail) || id != "" {
		t.Fatal(e)
	}
}
func TestRejectStorageLink(t *testing.T) {
	d := t.TempDir()
	if e := os.Symlink("/etc/hosts", filepath.Join(d, "link")); e != nil {
		t.Fatal(e)
	}
	if AddTree(context.Background(), tar.NewWriter(io.Discard), d, "media") == nil {
		t.Fatal("symlink")
	}
}

func TestStorageBoxBundle(t *testing.T) {
	if os.Getenv("RP_LAB_DSN") == "" {
		t.Skip("scripts/test-box-postgres.sh")
	}
	v := Repository{os.Getenv("RESTIC_REPOSITORY"), os.Getenv("RESTIC_PASSWORD_FILE"), "node1", 0}
	ctx := t.Context()
	id, n, e := v.Save(ctx, "shop_test", "full", Bundle, func(w io.Writer) error {
		a := tar.NewWriter(w)
		if e := AddBytes(a, "shop.json", []byte("{}")); e != nil {
			return e
		}
		if e := a.Close(); e != nil {
			return e
		}
		return Dump(ctx, os.Getenv("RP_LAB_DSN"), false, w)
	})
	if e != nil || n < 10000 || !ID.MatchString(id) {
		t.Fatal(id, n, e)
	}
	if id, _, e = v.Save(ctx, "shop_test", "bad", Database, func(w io.Writer) error { _, e := w.Write([]byte("truncated")); return e }); e == nil || id != "" {
		t.Fatal("dump non valido promosso")
	}
}
func TestStorageLock(t *testing.T) {
	v := Repository{URL: "sftp:test:data", Node: "lab", PasswordFile: filepath.Join(t.TempDir(), "file")}
	if e := os.WriteFile(v.PasswordFile, []byte("fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	f, e := v.Lock(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = v.Lock(ctx); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestSafeExtraction(t *testing.T) {
	root, e := os.OpenRoot(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	for _, name := range []string{"../outside", "/tmp/file", "media/../../file", "."} {
		if Extract(root, &tar.Header{Name: name, Typeflag: tar.TypeReg}, nil) == nil {
			t.Fatal(name)
		}
	}
	if Extract(root, &tar.Header{Name: "media/link", Typeflag: tar.TypeSymlink}, nil) == nil {
		t.Fatal("link")
	}
}
