package shops

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestCapacityAlerts(t *testing.T) {
	limits := thresholds{85, 85, 85, 90}
	cpu := 85.0
	n := Node{Online: true, MaxShops: 10, Shops: 9, FreeMiB: 0, Resources: NodeResources{CPU: &cpu, DiskMiB: 100, TotalRAM: 100, AvailableRAM: 15}}
	n.Alerts = limits.alerts(n)
	if len(n.Alerts) != 4 {
		t.Fatal(n.Alerts)
	}
	cpu = 81
	n.FreeMiB = 19
	n.Resources.AvailableRAM = 19
	if len(limits.alerts(n)) != 4 {
		t.Fatal("oscillazione")
	}
	n.Resources.CPU = nil
	n.FreeMiB = 20
	n.Resources.AvailableRAM = 20
	n.MaxShops = 0
	if len(limits.alerts(n)) != 1 {
		t.Fatal("misura mancante o capacità illimitata")
	}
	cpu = 80
	n.Resources.CPU = &cpu
	if len(limits.alerts(n)) != 0 {
		t.Fatal("rientro")
	}
	n.Online = false
	if len(limits.alerts(n)) != 1 {
		t.Fatal("sonda scaduta")
	}
}

func TestAlertTransitions(t *testing.T) {
	dsn := os.Getenv("NETWORK_SOURCE_URL")
	if dsn == "" {
		t.Skip("scripts/test-transfer.sh")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/shop_network_test" {
		t.Fatal("registro temporaneo richiesto")
	}
	ctx := t.Context()
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(context.Background())
	tx, err := c.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	_, err = tx.Exec(ctx, "insert into managed_nodes(id,name,status) values('alert-test','Test','active')")
	if err != nil {
		t.Fatal(err)
	}
	limits := thresholds{85, 85, 85, 90}
	for _, free := range []int64{10, 10, 16, 25} {
		n := Node{ID: "alert-test", Online: true, FreeMiB: free, Resources: NodeResources{DiskMiB: 100}}
		if err = tx.QueryRow(ctx, "select alerts from managed_nodes where id='alert-test'").Scan(&n.Alerts); err != nil {
			t.Fatal(err)
		}
		if err = limits.record(ctx, tx, n); err != nil {
			t.Fatal(err)
		}
	}
	var total int
	if err = tx.QueryRow(ctx, "select count(*) from managed_activity where domain='alert-test'").Scan(&total); err != nil || total != 2 {
		t.Fatal(total, err)
	}
}
