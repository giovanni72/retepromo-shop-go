package shops

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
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
	v := vault{filepath.Join(root, "repo"), filepath.Join(root, "password"), "node"}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(os.WriteFile(v.passwordFile, []byte("only-test-fixture"), 0600))
	ctx := context.Background()
	check(v.command(ctx, root, "init").Run())
	dir := filepath.Join(root, "input")
	check(os.Mkdir(dir, 0700))
	check(os.WriteFile(filepath.Join(dir, "fixture"), []byte("test"), 0600))
	id, size, err := v.store(ctx, dir, "shop.test", "full")
	check(err)
	if len(id) != 64 || size != 4 {
		t.Fatal(id, size)
	}
	check(os.Chmod(v.passwordFile, 0644))
	if v.valid() {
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
	v := vault{filepath.Join(root, "repo"), filepath.Join(root, "password"), "node"}
	check(os.WriteFile(v.passwordFile, []byte("only-test-fixture"), 0600))
	check(v.command(ctx, root, "init").Run())
	for range 2 {
		check(n.vaultJob(v, Store{Domain: "@registry"}, "registry", time.Hour))
	}
	rows, err := n.backupReports(ctx)
	check(err)
	if len(rows) != 1 || rows[0].Verified == nil || rows[0].Bytes <= 0 {
		t.Fatal(rows)
	}
	if !n.missingFull("solo.test") {
		t.Fatal("primo completo assente")
	}
	_, err = pool.Exec(ctx, "INSERT INTO managed_backups(domain,kind,started_at) VALUES('solo.test','full',now())")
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
