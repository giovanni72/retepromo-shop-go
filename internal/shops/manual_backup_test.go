package shops

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStorageBoxManualLifecycle(t *testing.T) {
	dsn := os.Getenv("RP_LAB_DSN")
	if os.Getenv("RP_LAB_BOX") == "" || dsn == "" {
		t.Skip("scripts/test-box-postgres.sh")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil || cfg.ConnConfig.Host != "127.0.0.1" {
		t.Fatal("serve PostgreSQL temporaneo")
	}
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	cfg.MaxConns = 1
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	if _, e = pool.Exec(ctx, manualSchema+"; CREATE TABLE managed_activity(domain text, actor bigint, action text, detail text)"); e != nil {
		t.Fatal(e)
	}
	defer pool.Exec(context.Background(), "DROP TABLE managed_manual_backup,managed_activity")
	n := Network{life: ctx, registry: pool}
	release := n.lockDomain("demo.test")
	req, cancel := context.WithCancel(ctx)
	b, e := n.StartBackup(req, 2, "demo.test", "reference", "", false)
	cancel()
	if e != nil {
		release()
		t.Fatal(e)
	}
	if _, e = n.StartBackup(ctx, 2, "demo.test", "reference", "", false); e == nil {
		t.Error("richiesta duplicata")
	}
	if o, e := n.LastBackup(ctx, 3); e != nil || o.ID != "" || n.CancelBackup(3, b.ID) || n.CancelBackup(2, "wrong") {
		t.Error("isolamento")
	}
	if n.manual.cancel == nil || !n.CancelBackup(2, b.ID) {
		t.Error("annullamento")
	}
	release()
	n.tasks.Wait()
	restarted := Network{life: ctx, registry: pool}
	o, e := restarted.LastBackup(ctx, 2)
	if e != nil || o.ID != b.ID || o.State != "interrupted" {
		t.Fatal(o, e)
	}
}
