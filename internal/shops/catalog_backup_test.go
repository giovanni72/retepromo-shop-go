package shops

import (
	"app/internal/storagebox"
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStorageBoxLinkedCatalog(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" || os.Getenv("RESTIC_REPOSITORY") != "sftp:node1:data" || !strings.Contains(os.Getenv("RP_LAB_DSN"), "@127.0.0.1:") {
		t.Skip("test-box-postgres.sh")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	n := Network{root: t.TempDir()}
	v := vault{URL: "sftp:node1:catalog/data", Node: "node1", PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Split: true}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(v.Command(ctx, "init").Run())
	var paths []string
	for _, str := range []string{"shared", "only-a", "only-b"} {
		sum := sha256.Sum256([]byte(str))
		digest := hex.EncodeToString(sum[:])
		path := filepath.Join("shared-catalog", "v1", digest[:2], digest)
		must(os.MkdirAll(filepath.Join(n.root, path), 0700))
		must(os.WriteFile(filepath.Join(n.root, path, "original"), []byte(str), 0600))
		paths = append(paths, path)
	}
	var version string
	var ids []string
	for i, name := range []string{storagebox.Bundle, storagebox.Media} {
		lock, e := v.Acquire(ctx)
		must(e)
		catalog, e := n.ensureCatalog(ctx, lock)
		must(e)
		if i > 0 && version != catalog.id {
			t.Fatal("did not reuse catalog snapshot")
		}
		version = catalog.id
		kind := []string{"full", "media"}[i]
		id, _, e := lock.SaveLinked(ctx, "shop_"+strings.Repeat(string(rune('a'+i)), 24), kind, name, version, func(w io.Writer) error {
			tw := tar.NewWriter(w)
			if name == storagebox.Bundle {
				if e := storagebox.AddBytes(tw, "shop.json", []byte("{}")); e != nil {
					return e
				}
			}
			if e := catalog.write(ctx, tw, n.root, []string{paths[0], paths[i+1]}); e != nil {
				return e
			}
			if e := tw.Close(); e != nil {
				return e
			}
			if name == storagebox.Bundle {
				return storagebox.Dump(ctx, os.Getenv("RP_LAB_DSN"), false, w)
			}
			return nil
		})
		must(e)
		must(lock.Close())
		ids = append(ids, id)
		n.catalog.Store(nil)
	}
	policy := DefaultBackupPolicy()
	policy.Rotate = true
	must(rotateRepository(ctx, v, policy))
	for i, id := range ids {
		name := []string{storagebox.Bundle, storagebox.Media}[i]
		found := map[string]bool{}
		must(v.Read(ctx, id, name, func(src io.Reader) error {
			tr := tar.NewReader(src)
			for {
				h, e := tr.Next()
				if e == io.EOF {
					break
				}
				if e != nil {
					return e
				}
				if strings.HasSuffix(h.Name, "/original") {
					data, e := io.ReadAll(tr)
					if e != nil {
						return e
					}
					found[string(data)] = true
				}
			}
			if name == storagebox.Bundle {
				return storagebox.Verify(ctx, storagebox.Database, src)
			}
			_, e := io.Copy(io.Discard, src)
			return e
		}))
		if len(found) != 2 || !found["shared"] || !found[[]string{"only-a", "only-b"}[i]] {
			t.Fatal("wrong grants", found)
		}
	}
	must(v.Command(ctx, "forget", ids[0], ids[1]).Run())
	must(rotateRepository(ctx, v, policy))
	raw, e := v.Command(ctx, "snapshots", "--json").Output()
	must(e)
	if strings.Contains(string(raw), version) {
		t.Fatal("orphaned catalog")
	}
}
