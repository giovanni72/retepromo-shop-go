package shops

import (
	"archive/tar"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"app/internal/storagebox"
	"github.com/jackc/pgx/v5"
)

func TestStorageBoxSelective(t *testing.T) {
	source, target := os.Getenv("RP_LAB_DSN"), os.Getenv("RP_RECOVERY_DSN")
	if os.Getenv("RP_LAB_BOX") == "" || target == "" || source == "" {
		t.Skip("test-streams.sh")
	}
	a, e := url.Parse(source)
	b, err := url.Parse(target)
	if e != nil || err != nil || a.Hostname() != "127.0.0.1" || b.Hostname() != "127.0.0.1" || a.Host == b.Host {
		t.Fatal("isolated lab required")
	}
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	db, e := pgx.Connect(ctx, target)
	must(e)
	defer db.Close(ctx)
	password, _ := b.User.Password()
	_, e = db.Exec(ctx, "CREATE ROLE recovery_lab LOGIN PASSWORD "+quoteLabPassword(password))
	must(e)
	_, e = db.Exec(ctx, "CREATE DATABASE rp_recovery_lab OWNER recovery_lab TEMPLATE template0")
	must(e)
	b.Path = "/rp_recovery_lab"
	b.User = url.UserPassword("recovery_lab", password)
	v := vault{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "node1"}
	n := Network{centralDSN: source, recoveryDSN: b.String()}
	id, _, e := v.Save(ctx, "@central", "database", storagebox.Database, func(w io.Writer) error { return storagebox.Dump(ctx, source, false, w) })
	must(e)
	lock, e := v.Acquire(ctx)
	must(e)
	must(verifySelection(ctx, lock, id, "@central", "database", storagebox.Database))
	if verifySelection(ctx, lock, id, "another", "database", storagebox.Database) == nil {
		t.Fatal("wrong scope")
	}
	must(n.recoverDatabase(ctx, lock, id))
	if !errors.Is(n.recoverDatabase(ctx, lock, id), errTarget) {
		t.Fatal("non-empty target")
	}
	restored, e := pgx.Connect(ctx, b.String())
	must(e)
	var rows int
	must(restored.QueryRow(ctx, "SELECT count(*) FROM lab").Scan(&rows))
	must(restored.Close(ctx))
	if rows != 10000 {
		t.Fatal(rows)
	}
	must(lock.Close())
	id, _, e = v.Save(ctx, "@central", "media", storagebox.Media, func(w io.Writer) error {
		t := tar.NewWriter(w)
		if e := storagebox.AddBytes(t, "media/photo", []byte("original")); e != nil {
			return e
		}
		return t.Close()
	})
	must(e)
	dir := t.TempDir()
	if separateVolume(dir, dir) {
		t.Fatal("same disk")
	}
	lock, e = v.Acquire(ctx)
	must(e)
	defer lock.Close()
	must(recoverMedia(ctx, lock, id, dir))
	if recoverMedia(ctx, lock, id, dir) == nil {
		t.Fatal("overwrite")
	}
	raw, e := os.ReadFile(filepath.Join(dir, id, "media/photo"))
	must(e)
	if string(raw) != "original" {
		t.Fatal("media")
	}
}
func quoteLabPassword(password string) string {
	if len(password) != 48 {
		return "NULL"
	}
	for _, c := range password {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return "NULL"
		}
	}
	return "'" + password + "'"
}
