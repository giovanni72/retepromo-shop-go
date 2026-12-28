package storagebox

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestResticConnectionLimits(t *testing.T) {
	v := Repository{URL: "sftp:lab:data", Bandwidth: 1024}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"backup", "--stdin"}, "sftp.connections=1"},
		{[]string{"dump", "latest", "/files.tar"}, "sftp.connections=1"},
		{[]string{"check"}, "sftp.connections=1"},
		{[]string{"forget", "--host", "node1"}, "sftp.connections=1"},
		{[]string{"forget", "--host", "node1", "--prune"}, "sftp.connections=2"},
		{[]string{"prune", "--dry-run"}, "sftp.connections=2"},
	} {
		args := v.Command(t.Context(), tc.args...).Args
		if !slices.Contains(args, tc.want) || !slices.Contains(args, "--limit-upload") {
			t.Errorf("unexpected Restic options for %v: %v", tc.args, args)
		}
	}
}

func TestStorageBoxStream(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" {
		t.Skip("scripts/test-storage-box.sh")
	}
	v := Repository{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "node1"}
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
	link := filepath.Join(t.TempDir(), "root")
	if e := os.Symlink(t.TempDir(), link); e != nil {
		t.Fatal(e)
	}
	if AddTree(t.Context(), tar.NewWriter(io.Discard), link, "media") == nil {
		t.Fatal("root link")
	}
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
	v := Repository{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "node1"}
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

func TestStorageBoxSpace(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" {
		t.Skip("scripts/test-storage-box.sh")
	}
	v := Repository{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "node1"}
	ctx := t.Context()
	cache := t.TempDir()
	t.Setenv("TMPDIR", cache)
	const size = 16 << 20
	payload := make([]byte, size)
	rand.NewChaCha8([32]byte{1}).Read(payload)
	upload := func() {
		_, _, e := v.Save(ctx, "shop_space", "media", Media, func(w io.Writer) error {
			a := tar.NewWriter(w)
			if e := AddBytes(a, "media/random", payload); e != nil {
				return e
			}
			return a.Close()
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	usage := func() int64 {
		raw, e := v.Command(ctx, "stats", "--mode", "raw-data", "--json", "--tag", "shop_space").Output()
		var result struct {
			Size int64 `json:"total_size"`
		}
		if e != nil || json.Unmarshal(raw, &result) != nil || result.Size == 0 {
			t.Fatal("stats", e)
		}
		return result.Size
	}
	upload()
	before := usage()
	payload[size-1] ^= 1
	upload()
	added := usage() - before
	t.Logf("16 MiB iniziali, byte aggiunti al cambio di un byte: %d", added)
	if added < 0 || added >= size {
		t.Fatal("nessun riuso di blocchi")
	}
	if list, e := os.ReadDir(cache); e != nil || len(list) != 0 {
		t.Fatal("temporanei residui", len(list))
	}
}

func TestResticScratchFailsClosed(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	for _, path := range []string{"relative", t.TempDir(), filepath.Join(t.TempDir(), "missing")} {
		v := Repository{Scratch: path}
		cmd := v.Command(t.Context(), "backup", "--stdin")
		if cmd.Err == nil || !slices.Contains(cmd.Env, "TMPDIR="+path) || !slices.Contains(cmd.Args, "--no-cache") || !slices.Contains(cmd.Args, "--pack-size") || !slices.Contains(cmd.Args, "4") {
			t.Fatal("unexpected Restic profile", cmd.Args, cmd.Err)
		}
	}
	cmd := (Repository{}).Command(t.Context(), "check")
	if !slices.Contains(cmd.Env, "TMPDIR="+os.Getenv("TMPDIR")) || slices.Contains(cmd.Args, "--pack-size") {
		t.Fatal("legacy configuration changed")
	}
}
