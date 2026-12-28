package shops

import (
	"app/internal/storagebox"
	"archive/tar"
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestStorageBoxCriticalDuringFull(t *testing.T) {
	dsn := os.Getenv("RP_LAB_DSN")
	if os.Getenv("RP_LAB_BOX") == "" || dsn == "" {
		t.Skip("test-box-postgres.sh")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	u, e := url.Parse(dsn)
	must(e)
	v := vault{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "node1", Split: true}
	if u.Hostname() != "127.0.0.1" || v.URL != "sftp:node1:data" {
		t.Fatal("lab only")
	}
	pool, e := pgxpool.New(ctx, dsn)
	must(e)
	defer pool.Close()
	_, e = pool.Exec(ctx, `CREATE TABLE managed_backups(domain text,kind text,started_at timestamptz NOT NULL,finished_at timestamptz,verified_at timestamptz,bytes bigint DEFAULT 0,snapshot text DEFAULT '',PRIMARY KEY(domain,kind));
 CREATE TABLE managed_shops(domain text,id text,assignment_generation bigint,hold text,removal text,modules text[],module_revision bigint,node_id text,contract jsonb);
 CREATE TABLE managed_activity(domain text,actor bigint,action text,detail text)`)
	must(e)
	defer pool.Exec(context.Background(), "DROP TABLE managed_activity,managed_shops,managed_backups")
	n := Network{life: ctx, registry: pool, provision: u, centralDSN: dsn, repository: v, root: t.TempDir()}
	for _, kind := range []string{"database", "registry"} {
		must(v.For(kind).Command(ctx, "init").Run())
	}
	s := Store{ID: "shop_" + strings.Repeat("c", 24), Domain: "example.test", Modules: []string{}, Reference: "abc"}
	n.stores = map[string]Store{s.Domain: s}
	_, e = pool.Exec(ctx, "INSERT INTO managed_shops VALUES($1,$2,0,'','','{}',0,'local','{}')", s.Domain, s.ID)
	must(e)
	// Both exports can hold the tenant lease. A mutation must stay excluded.
	for range 2 {
		release := n.domainAccess(s.Domain, true)
		defer release()
		_, c, e := n.accessManaged(ctx, s.Domain, s.Reference, false, true)
		must(e)
		defer c.Close(ctx)
	}
	if _, c, e := n.managed(ctx, s.Domain, s.Reference); e == nil {
		c.Close(ctx)
		t.Fatal("mutation entered")
	}
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, _, e := v.Save(ctx, s.ID, "full", storagebox.Bundle, func(w io.Writer) error {
			tw := tar.NewWriter(w)
			if e := storagebox.AddBytes(tw, "shop.json", []byte("{}")); e != nil {
				return e
			}
			if e := tw.Close(); e != nil {
				return e
			}
			close(started)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-release:
			}
			return storagebox.Dump(ctx, dsn, false, w)
		})
		done <- e
	}()
	select {
	case <-started:
	case e := <-done:
		t.Fatal(e)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	dbDone := make(chan struct{})
	go func() { n.runCritical("database"); close(dbDone) }()
	n.runCritical("registry")
	<-dbDone
	rows, e := n.backupReports(ctx)
	must(e)
	close(release)
	must(<-done)
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	for _, r := range rows {
		if r.Verified == nil || r.Bytes == 0 {
			t.Fatal(r)
		}
		must(v.For(r.Kind).Read(ctx, r.Snapshot, storagebox.Database, func(r io.Reader) error { return storagebox.Verify(ctx, storagebox.Database, r) }))
	}
}
