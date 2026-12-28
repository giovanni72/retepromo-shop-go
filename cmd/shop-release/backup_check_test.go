package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBackupPreflightChecksActivationLogBeforeDowntime(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "backups")
	if err := checkBackupDirectory(root); err == nil {
		t.Fatal("missing backups accepted")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := checkBackupDirectory(root); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected probe remnants: %v, %v", entries, err)
	}
	for _, mode := range []os.FileMode{0500, 0755} {
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
		if err := checkBackupDirectory(root); err == nil {
			t.Fatalf("accepted unsafe mode %o", mode)
		}
	}
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir+".old", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir+".old", dir); err != nil {
		t.Fatal(err)
	}
	if err := checkBackupDirectory(root); err == nil {
		t.Fatal("symlink accepted")
	}
}
