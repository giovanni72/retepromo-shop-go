package shops

import (
	"app/internal/deploymentdb"
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestVaultRestore(t *testing.T) {
	if _, err := exec.LookPath("restic"); err != nil {
		t.Skip("restic assente")
	}
	root := t.TempDir()
	v := vault{URL: filepath.Join(root, "repo"), PasswordFile: filepath.Join(root, "password"), Node: "node"}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(os.WriteFile(v.PasswordFile, []byte("only-test-fixture"), 0600))
	ctx := context.Background()
	check(v.Command(ctx, "init").Run())
	dir := filepath.Join(root, "input")
	check(os.Mkdir(dir, 0700))
	check(os.WriteFile(filepath.Join(dir, "fixture"), []byte("test"), 0600))
	id, size, err := v.Save(ctx, "shop.test", "full", "fixture", func(w io.Writer) error { _, e := io.WriteString(w, "test"); return e })
	check(err)
	if len(id) != 64 || size != 4 {
		t.Fatal(id, size)
	}
	check(os.Chmod(v.PasswordFile, 0644))
	if v.Valid() {
		t.Fatal("password leggibile")
	}
}

func TestRegistryVault(t *testing.T) {
	dsn := os.Getenv("NETWORK_SOURCE_URL")
	if dsn == "" {
		t.Skip("scripts/test-transfer.sh")
	}
	if _, err := exec.LookPath("restic"); err != nil {
		t.Skip("restic assente")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/shop_network_test" {
		t.Fatal("cluster temporaneo richiesto")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	ctx := t.Context()
	password, _ := u.User.Password()
	u.User = url.UserPassword("move_provision", password)
	pool, err := pgxpool.New(ctx, u.String())
	check(err)
	defer pool.Close()
	root := t.TempDir()
	n := Network{life: ctx, registry: pool, provision: u, root: root}
	v := vault{URL: filepath.Join(root, "repo"), PasswordFile: filepath.Join(root, "password"), Node: "node"}
	check(os.WriteFile(v.PasswordFile, []byte("only-test-fixture"), 0600))
	check(v.Command(ctx, "init").Run())
	for range 2 {
		check(n.vaultJob(v, Store{Domain: "@registry"}, "registry", time.Hour))
	}
	rows, err := n.backupReports(ctx)
	check(err)
	if len(rows) != 1 || rows[0].Verified == nil || rows[0].Bytes <= 0 {
		t.Fatal(rows)
	}
	restoreDir := t.TempDir()
	check(v.Command(ctx, "restore", rows[0].Snapshot, "--target", restoreDir, "--verify").Run())
	dumps, err := filepath.Glob(filepath.Join(restoreDir, "*.dump"))
	check(err)
	if len(dumps) != 1 {
		t.Fatal(dumps)
	}
	file, err := os.Open(dumps[0])
	check(err)
	defer file.Close()
	admin, err := pgx.Connect(ctx, dsn)
	check(err)
	defer admin.Close(ctx)
	_, err = admin.Exec(ctx, "CREATE DATABASE registry_check")
	check(err)
	defer admin.Exec(ctx, "DROP DATABASE registry_check")
	dest, err := url.Parse(dsn)
	check(err)
	dest.Path = "/registry_check"
	check(deploymentdb.PostgresCommand(ctx, dest, file, nil, "pg_restore", "--dbname=registry_check", "--no-owner", "--exit-on-error"))
	restored, err := pgx.Connect(ctx, dest.String())
	check(err)
	defer restored.Close(ctx)
	var valid bool
	check(restored.QueryRow(ctx, `SELECT EXISTS(SELECT FROM managed_plans p JOIN managed_plan_revisions r ON r.plan_id=p.id AND p.published=r.revision WHERE p.code='pro') AND EXISTS(SELECT FROM managed_contract_history WHERE contract#>>'{subscription,quote,totalCents}'='9500')`).Scan(&valid))
	if !valid {
		t.Fatal("listino o storico assente dal registro ripristinato")
	}
	if !n.missingFull("solo.test") {
		t.Fatal("primo completo assente")
	}
	_, err = pool.Exec(ctx, "INSERT INTO managed_backups(domain,kind,started_at) VALUES('solo.test','full',now())")
	check(err)
	if !n.missingFull("solo.test") {
		t.Fatal("primo tentativo interrotto")
	}
	_, err = pool.Exec(ctx, "UPDATE managed_backups SET verified_at=now() WHERE domain='solo.test'")
	check(err)
	if n.missingFull("solo.test") {
		t.Fatal("secondo completo non richiesto")
	}
	var count int
	check(pool.QueryRow(ctx, "SELECT count(*) FROM managed_activity WHERE action='Backup verificato' AND domain='@registry'").Scan(&count))
	if count != 1 {
		t.Fatal(count)
	}
}

func TestFullBackupPriority(t *testing.T) {
	stores := []Store{{Domain: "a.test"}, {Domain: "b.test"}, {Domain: "c.test"}, {Domain: "z.test"}}
	now := time.Now()
	old := now.Add(-48 * time.Hour)
	orderFullBackups(stores, []BackupReport{
		{Domain: "a.test", Kind: "full", Verified: &now},
		{Domain: "b.test", Kind: "full", Verified: &old},
		{Domain: "c.test", Kind: "full", Started: now},
		{Domain: "z.test", Kind: "database", Verified: &now},
	})
	for i, d := range []string{"z.test", "c.test", "b.test", "a.test"} {
		if stores[i].Domain != d {
			t.Fatal("precedenza backup non rispettata", i, stores[i].Domain)
		}
	}
}
