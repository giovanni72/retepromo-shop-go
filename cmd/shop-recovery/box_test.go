package main

import (
	"archive/tar"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"app/internal/storagebox"
	"github.com/jackc/pgx/v5"
)

func TestBoxRecovery(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" || os.Getenv("RP_LAB_DSN") == "" {
		t.Skip("scripts/test-box-postgres.sh")
	}
	v := storagebox.Repository{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "node1"}
	t.Setenv("SHOPS_RESTIC_REPOSITORY", v.URL)
	t.Setenv("SHOPS_RESTIC_PASSWORD_FILE", v.PasswordFile)
	t.Setenv("SHOPS_BACKUP_NODE", v.Node)
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	u, e := url.Parse(os.Getenv("RP_LAB_DSN"))
	check(e)
	if u.Hostname() != "127.0.0.1" {
		t.Fatal("lab")
	}
	db, e := pgx.Connect(ctx, u.String())
	check(e)
	defer db.Close(ctx)
	_, e = db.Exec(ctx, "CREATE DATABASE box_restore")
	check(e)
	id, _, e := v.Save(ctx, "@central", "pre-update", storagebox.Bundle, func(w io.Writer) error {
		a := tar.NewWriter(w)
		if e := storagebox.AddBytes(a, "configuration.env", []byte("APP_KEY=fixture")); e != nil {
			return e
		}
		if e := storagebox.AddBytes(a, "media/example/original", []byte("original")); e != nil {
			return e
		}
		if e := a.Close(); e != nil {
			return e
		}
		return storagebox.Dump(ctx, u.String(), false, w)
	})
	check(e)
	base := []string{"box", "--snapshot", id, "--source", storagebox.Bundle}
	check(run(ctx, append(base, "--verify")))
	d := t.TempDir()
	check(run(ctx, append(base, "--output", d+"/selected", "--file", "media/example/original")))
	if _, e = os.Stat(filepath.Join(d, "selected", "configuration.env")); !os.IsNotExist(e) {
		t.Fatal("estrazione")
	}
	u.Path = "/box_restore"
	check(os.WriteFile(d+"/settings", []byte("APP_KEY=fixture\nDATABASE_URL="+u.String()+"\nCATALOG_MEDIA_ROOT="+d+"/media\n"), 0600))
	check(run(ctx, append(base, "--env", d+"/settings")))
	if run(ctx, append(base, "--env", d+"/settings")) == nil {
		t.Fatal("sovrascrittura")
	}
	raw, e := os.ReadFile(d + "/media/example/original")
	check(e)
	recovered, e := pgx.Connect(ctx, u.String())
	check(e)
	defer recovered.Close(ctx)
	var count int
	check(recovered.QueryRow(ctx, "SELECT count(*) FROM lab").Scan(&count))
	if count != 10000 || string(raw) != "original" {
		t.Fatal(count)
	}
}
