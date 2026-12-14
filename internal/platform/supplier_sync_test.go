package platform

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/config"
	"go.laravel.com/crypt"

	k "app/internal/koalaprotocol"
	"app/internal/sharedcatalog"
)

type syncFeed struct {
	testKoala
	count  int64
	cost   string
	remove bool
	spike  bool
}

func (f *syncFeed) Page(_ context.Context, _ k.Database, _, cursor int64, _ bool) (k.ProductPage, error) {
	page := k.ProductPage{NextCursor: cursor}
	for id := cursor + 1; id <= f.count; id++ {
		if f.remove && id == 2 {
			continue
		}
		if len(page.Rows) == k.PageSize {
			page.HasMore = true
			break
		}
		model := fmt.Sprintf("SYNC-%06d", id)
		p := k.Product{ID: id, Model: model, Kind: "configurable", Price: f.cost, Minimum: 1, Packs: 1, Italian: k.Translation{Name: model, Description: strings.Repeat("Cotone ", 100)}}
		for n, size := range []string{"S", "M", "L", "XL"} {
			if f.remove && id == 1 && n == 1 {
				continue
			}
			price := f.cost
			if f.spike && id == 1 && n == 1 {
				price = "30"
			}
			p.Variants = append(p.Variants, k.Variant{ID: int64(n + 1), SKU: model + "-" + size, Color: "Blu", Size: size, Stock: 100, Price: price, Active: true})
		}
		page.Rows = append(page.Rows, p)
		page.NextCursor = id
	}
	return page, nil
}

// scripts/test-supplier-sync.sh provisions a disposable PostgreSQL cluster.
func TestSupplierSync(t *testing.T) {
	if os.Getenv("RP_SYNC_COUNT") == "" {
		t.Skip("run scripts/test-supplier-sync.sh")
	}
	count, err := strconv.ParseInt(os.Getenv("RP_SYNC_COUNT"), 10, 64)
	if err != nil || count < 0 || count > 10000 || runtime.GOOS != "linux" {
		t.Fatal("invalid sync settings")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const dsn = "postgres://postgres:temporary@127.0.0.1:5432/retepromo_platform_test?sslmode=disable"
	root := t.TempDir()
	check(os.Chmod(root, 0700))
	r, err := Open(config.NewEnv(map[string]string{"APP_ENV": "local", "PLATFORM_DATABASE_URL": dsn, "PLATFORM_KEY": crypt.GenerateKey(crypt.AES256GCM), "TENANT_STORAGE_ROOT": root}))
	check(err)
	defer r.Close()
	check(r.Init(ctx))
	prepareCatalog(t, r, dsn)
	writer, err := sharedcatalog.Open(ctx, strings.Replace(dsn, "retepromo_platform_test", "retepromo_catalog_test", 1), true)
	check(err)
	defer writer.Close()
	var stores []Store
	var tenants []*pgx.Conn
	for i := 1; i <= 3; i++ {
		s, err := r.Create(ctx, fmt.Sprintf("sync%d.retepromo.test", i), dsn)
		check(err)
		s, err = r.change(ctx, s, "active")
		check(err)
		settings, err := r.settings(s)
		check(err)
		conn, err := pgx.Connect(ctx, settings["DATABASE_URL"])
		check(err)
		defer conn.Close(ctx)
		stores = append(stores, s)
		tenants = append(tenants, conn)
		_, err = conn.Exec(ctx, `INSERT INTO shop_suppliers(supplier,automatic,auto_prices) VALUES('pilot',true,true);
 UPDATE catalog_tax_settings SET price_mode='exclusive';
 INSERT INTO shop_pricing_rules(scope,target,method,steps) VALUES('store','','markup','[{"minimum":1,"amount":"50"},{"minimum":10,"amount":"40"}]')`)
		check(err)
	}
	sizes := func() (int64, int64) {
		var central, shops int64
		check(r.conn.Pool().QueryRowContext(ctx, "SELECT pg_database_size('retepromo_catalog_test')").Scan(&central))
		for _, conn := range tenants {
			var size int64
			check(conn.QueryRow(ctx, "SELECT pg_database_size(current_database())").Scan(&size))
			shops += size
		}
		return central, shops
	}
	publish := func(source *syncFeed, supplier, key string) {
		t.Helper()
		n := source.count
		if source.remove {
			n--
		}
		start := time.Now()
		rev, err := writer.Import(ctx, source, sharedcatalog.Feed{Supplier: supplier, Brands: []int64{7}, Currency: "EUR", ExpectedProducts: int(n)}, key)
		check(err)
		imported := time.Since(start)
		for i, s := range stores {
			for page := int64(0); page <= n/100; page++ {
				check(r.runStore(ctx, s, "tenant:reconcile"))
			}
			var synced int64
			check(tenants[i].QueryRow(ctx, "SELECT synced FROM shop_suppliers WHERE supplier=$1", supplier).Scan(&synced))
			if synced != rev {
				t.Fatalf("%s revision %d want %d", s.Domain, synced, rev)
			}
		}
		t.Logf("%s products=%d central=%v sync_3=%v", key, n, imported, time.Since(start)-imported)
	}
	feed := &syncFeed{count: 3, cost: "10"}
	publish(feed, "pilot", "initial")
	for i, conn := range tenants {
		_, err = conn.Exec(ctx, `UPDATE shop_suppliers SET auto_prices=false WHERE supplier='pilot';
 UPDATE catalog_products SET status='published', tax_class_id=(SELECT min(id) FROM catalog_tax_classes WHERE active), name='Local' WHERE id IN (SELECT product_id FROM shop_offers WHERE supplier='pilot')`)
		check(err)
		if i == 2 {
			_, err = conn.Exec(ctx, `UPDATE shop_pricing_rules SET method='fixed',steps='[{"minimum":1,"amount":"15"},{"minimum":10,"amount":"14"}]'`)
			check(err)
		}
	}
	assertPrice := func(conn *pgx.Conn, state, status string, blocked bool) {
		t.Helper()
		var n int
		check(conn.QueryRow(ctx, `SELECT count(*) FROM shop_selling_prices s JOIN shop_offers o USING(product_id) JOIN catalog_products p ON p.id=o.product_id JOIN catalog_variants v ON v.id=s.variant_id WHERE o.supplier='pilot' AND s.state=$1 AND p.status=$2 AND s.blocked=$3 AND v.price_cents=1500 AND p.name='Local' AND s.tiers='[{"minimum":1,"cents":1500},{"minimum":10,"cents":1400}]'`, state, status, blocked).Scan(&n))
		if n != 12 {
			t.Fatalf("expected 12 %s %s blocked=%t, got %d", state, status, blocked, n)
		}
	}
	feed.cost = "11"
	publish(feed, "pilot", "review")
	for _, conn := range tenants[:2] {
		assertPrice(conn, "review", "published", false)
	}
	feed.cost = "10"
	publish(feed, "pilot", "revert")
	for _, conn := range tenants {
		assertPrice(conn, "applied", "published", false)
	}
	for _, cost := range []string{"14.50", "30"} {
		feed.cost = cost
		publish(feed, "pilot", "increase-"+cost)
		for i, conn := range tenants {
			state := "review"
			if i == 2 {
				state = "below"
			}
			assertPrice(conn, state, "draft", true)
		}
	}
	feed.cost = "10"
	publish(feed, "pilot", "safe")
	for _, conn := range tenants {
		assertPrice(conn, "applied", "draft", false)
		_, err = conn.Exec(ctx, "UPDATE catalog_products SET status='published' WHERE name='Local'")
		check(err)
	}
	_, err = tenants[2].Exec(ctx, `UPDATE shop_offers SET excluded='[2]' WHERE supplier='pilot' AND original_id=1;
 UPDATE catalog_variants SET active=false WHERE id IN (SELECT l.variant_id FROM shop_offer_variants l JOIN shop_offers o USING(product_id) WHERE o.original_id=1 AND l.original_id=2 AND o.supplier='pilot')`)
	check(err)
	feed.remove = true
	publish(feed, "pilot", "retire")
	for _, conn := range tenants {
		var retired, active, remaining int
		check(conn.QueryRow(ctx, `SELECT count(*) FILTER(WHERE o.original_id=2 AND o.retired AND p.status='draft'),count(*) FILTER(WHERE o.original_id=1 AND v.active AND p.status='published'),count(*) FILTER(WHERE o.original_id=3 AND v.active AND p.status='published') FROM shop_offers o JOIN catalog_products p ON p.id=o.product_id JOIN catalog_variants v ON v.product_id=p.id WHERE o.supplier='pilot'`).Scan(&retired, &active, &remaining))
		if retired != 4 || active != 3 || remaining != 4 {
			t.Fatalf("retirement %d/%d/%d", retired, active, remaining)
		}
	}
	feed.remove = false
	publish(feed, "pilot", "return")
	for i, conn := range tenants {
		var total, restored int
		var active bool
		check(conn.QueryRow(ctx, `SELECT count(*), count(*) FILTER(WHERE o.original_id=2 AND NOT o.retired AND p.status='draft'),
 bool_or(v.active) FILTER(WHERE o.original_id=1 AND l.original_id=2)
 FROM shop_offers o JOIN catalog_products p ON p.id=o.product_id JOIN shop_offer_variants l USING(product_id)
 JOIN catalog_variants v ON v.id=l.variant_id WHERE o.supplier='pilot' AND p.name='Local'`).Scan(&total, &restored, &active))
		if total != 12 || restored != 4 || active != (i != 2) {
			t.Fatalf("shop %d return total=%d restored=%d active=%t", i+1, total, restored, active)
		}
	}
	feed.spike = true
	publish(feed, "pilot", "excluded-cost")
	for i, conn := range tenants {
		var status string
		var blocked bool
		check(conn.QueryRow(ctx, `SELECT p.status,s.blocked FROM shop_offers o JOIN catalog_products p ON p.id=o.product_id
 JOIN shop_offer_variants l USING(product_id) JOIN shop_selling_prices s USING(product_id,variant_id)
 WHERE o.supplier='pilot' AND o.original_id=1 AND l.original_id=2`).Scan(&status, &blocked))
		expected := "draft"
		if i == 2 {
			expected = "published"
		}
		if !blocked || status != expected {
			t.Fatalf("shop %d blocked=%t status=%s", i+1, blocked, status)
		}
	}
	if count == 0 {
		return
	}
	for _, conn := range tenants {
		_, err = conn.Exec(ctx, "INSERT INTO shop_suppliers(supplier,automatic,auto_prices) VALUES('mass',true,true)")
		check(err)
	}
	initial, local := sizes()
	bulk := &syncFeed{count: count, cost: "8"}
	for i, key := range []string{"bulk", "refresh"} {
		if i == 1 {
			bulk.cost = "9"
		}
		publish(bulk, "mass", key)
		for store, conn := range tenants {
			expected := 1200 + 150*i
			if store == 2 {
				expected = 1500
			}
			var products, variants int64
			check(conn.QueryRow(ctx, `SELECT count(distinct o.product_id),count(*) FROM shop_offers o JOIN catalog_variants v USING(product_id) JOIN shop_selling_prices s ON s.variant_id=v.id WHERE supplier='mass' AND o.enabled AND NOT o.retired AND v.active AND s.state='applied' AND s.revision=o.revision AND v.price_cents=$1`, expected).Scan(&products, &variants))
			if products != count || variants != 4*count {
				t.Fatalf("incomplete sync: %d / %d", products, variants)
			}
		}
		central, shops := sizes()
		t.Logf("%s cumulative growth bytes: central=%d shops=%d", key, central-initial, shops-local)
	}
}
