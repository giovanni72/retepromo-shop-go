package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNetworkCopyIntegrity(t *testing.T) {
	src := layout(t.TempDir())
	for _, path := range src {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(src["modules"], "binary")
	if err := os.WriteFile(file, []byte("module"), 0700); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	digest, err := scan(src, dest)
	if err != nil {
		t.Fatal(err)
	}
	copy := layout(dest)
	if err := verify(copy, digest); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(copy["modules"], "binary"), 0600); err != nil {
		t.Fatal(err)
	}
	if verify(copy, digest) == nil {
		t.Fatal("permessi alterati")
	}
	if err := os.Symlink(file, filepath.Join(src["media"], "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := scan(src, ""); err == nil {
		t.Fatal("link seguito")
	}
}
