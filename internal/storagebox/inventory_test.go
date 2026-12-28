package storagebox

import (
	"archive/tar"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestInventoryChanges(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "one")
	if e := os.WriteFile(file, []byte("one"), 0600); e != nil {
		t.Fatal(e)
	}
	inv, e := Capture(t.Context(), dir)
	if e != nil {
		t.Fatal(e)
	}
	defer inv.Close()
	if e = os.WriteFile(filepath.Join(dir, "two"), []byte("two"), 0600); e != nil {
		t.Fatal(e)
	}
	if len(inv.files) != 2 || inv.Write(t.Context(), tar.NewWriter(io.Discard), "media") != nil {
		t.Fatal("inventory changed")
	}
	if e = os.WriteFile(file, []byte("edited"), 0600); e != nil {
		t.Fatal(e)
	}
	if inv.Write(t.Context(), tar.NewWriter(io.Discard), "media") == nil {
		t.Fatal("unsafe copy")
	}
}
