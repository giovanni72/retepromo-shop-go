package shops

import (
	"archive/tar"
	"context"
	"io"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"app/internal/storagebox"
	"github.com/jackc/pgx/v5/pgxpool"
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
	busy := Store{ID: "shop_" + strings.Repeat("b", 24), Domain: "busy.test", Modules: []string{}, Reference: "busy"}
	n.stores = map[string]Store{s.Domain: s, busy.Domain: busy}
	n.sites = make(map[string]*Instance)
	for _, shop := range n.stores {
		n.sites[shop.Domain] = &Instance{Completed: func() bool { return true }}
		_, e = pool.Exec(ctx, "INSERT INTO managed_shops VALUES($1,$2,0,'','','{}',0,'local','{}')", shop.Domain, shop.ID)
		must(e)
		_, e = pool.Exec(ctx, "CREATE ROLE "+shop.ID+" LOGIN PASSWORD '"+roleVerifier(n.secret(shop.ID, "postgres"))+"'")
		must(e)
		defer pool.Exec(context.Background(), "DROP ROLE "+shop.ID)
		_, e = pool.Exec(ctx, "CREATE DATABASE "+shop.ID+" OWNER "+shop.ID+" TEMPLATE template0")
		must(e)
		defer pool.Exec(context.Background(), "DROP DATABASE "+shop.ID)
	}
	var mutations sync.WaitGroup
	defer mutations.Wait()
	// Both exports can hold the tenant lease. A mutation must stay excluded.
	for range 2 {
		defer n.domainAccess(s.Domain, true)()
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
			return storagebox.Dump(ctx, n.environment(s).String("DATABASE_URL"), false, w)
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
	// An administrative change queued behind the full copy must not hold the dumps.
	mutations.Go(func() { n.lockDomain(s.Domain)() })
	for {
		n.mu.RLock()
		lock := n.locks[s.Domain]
		n.mu.RUnlock()
		lock.mu.Lock()
		queued := lock.waitingWriters > 0
		lock.mu.Unlock()
		if queued {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Millisecond):
		}
	}
	// The first shop is in maintenance. It must not delay the second one.
	unlock := n.lockDomain(busy.Domain)
	dbDone := make(chan struct{})
	go func() { n.runCritical("database"); close(dbDone) }()
	n.runCritical("registry")
	select {
	case <-dbDone:
		unlock()
	case <-ctx.Done():
		unlock()
		<-dbDone
		t.Fatal(ctx.Err())
	}
	rows, e := n.backupReports(ctx)
	must(e)
	close(release)
	must(<-done)
	want := map[string]string{"@central": "database", "@registry": "registry", s.Domain: "database"}
	if len(rows) != len(want) {
		t.Fatal(rows)
	}
	for _, r := range rows {
		if want[r.Domain] != r.Kind || r.Verified == nil || r.Bytes == 0 {
			t.Fatal(r)
		}
		must(v.For(r.Kind).Read(ctx, r.Snapshot, storagebox.Database, func(r io.Reader) error { return storagebox.Verify(ctx, storagebox.Database, r) }))
	}

	n.runCritical("database")
	rows, e = n.backupReports(ctx)
	must(e)
	if len(rows) != len(want)+1 {
		t.Fatal(rows)
	}
	for _, r := range rows {
		if r.Domain == busy.Domain && r.Kind == "database" && r.Verified != nil && r.Bytes > 0 {
			return
		}
	}
	t.Fatal("shop was not retried after maintenance", rows)
}
