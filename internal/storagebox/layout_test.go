package storagebox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSplitLayout(t *testing.T) {
	v := Repository{URL: "sftp:rp-vault:node/data", Node: "node", PasswordFile: filepath.Join(t.TempDir(), "password")}
	if err := os.WriteFile(v.PasswordFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if v.For("database") != v || len(v.Repositories()) != 1 {
		t.Fatal("legacy routing")
	}
	v.Split = true
	for _, part := range v.Repositories() {
		lock, err := part.Lock(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
	}
	for _, kind := range []string{"database", "registry"} {
		repo := v.For(kind)
		if repo.URL != "sftp:rp-vault:node/"+kind || repo.PasswordFile != v.PasswordFile {
			t.Fatal(repo.URL)
		}
		short, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		if f, e := repo.Lock(short); !errors.Is(e, context.DeadlineExceeded) {
			if f != nil {
				f.Close()
			}
			t.Fatal(e)
		}
		cancel()
	}
}

func TestStorageBoxSplitIdentity(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" || os.Getenv("RESTIC_REPOSITORY") != "sftp:node1:data" {
		t.Skip("scripts/test-storage-box.sh")
	}
	v := Repository{URL: "sftp:node1:identity/data", Node: "node1", PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Split: true}
	ctx := t.Context()
	seen := map[string]bool{}
	for _, repo := range v.Repositories() {
		id, e := repo.openRepository(ctx, "")
		if e != nil || seen[id] {
			t.Fatal(e)
		}
		seen[id] = true
		if _, e = repo.openRepository(ctx, strings.Repeat("a", 64)); !errors.Is(e, ErrBackup) {
			t.Fatal("wrong repository accepted", e)
		}
		if _, e = repo.openRepository(ctx, id); e != nil {
			t.Fatal(e)
		}
	}
}
