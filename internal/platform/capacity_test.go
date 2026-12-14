package platform

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/config"
	"go.laravel.com/crypt"

	"app/internal/sharedcatalog"
)

type capacityShop struct {
	Store
	slug string
}
type capacitySample struct{ Millis, Memory, Anonymous, Connections, RegistryOpen, Resident int64 }
type capacityResult struct {
	CPU, Shops, Requests, Errors, MissingSSR, WrongShop, Background, BackgroundErrors int
	DBBytes                                                                           int64
	P50, P95, P99, HotP95, OtherP95, HotAloneP95, Rate                                float64
	Samples                                                                           []capacitySample
}

func percentile(data []float64, percent int) float64 {
	if len(data) == 0 {
		return 0
	}
	slices.Sort(data)
	return data[(len(data)*percent+99)/100-1]
}

func TestPlatformCapacity(t *testing.T) {
	if os.Getenv("RP_CAPACITY") == "" {
		t.Skip("scripts/bench-platform.sh")
	}
	dsn := os.Getenv("RP_PLATFORM_TEST_URL")
	if dsn != "postgres://postgres:temporary@127.0.0.1:5432/retepromo_platform_test?sslmode=disable" || runtime.GOOS != "linux" {
		t.Fatal("requires the isolated capacity container")
	}
	count, _ := strconv.Atoi(os.Getenv("RP_CAPACITY"))
	seconds, _ := strconv.Atoi(os.Getenv("RP_SECONDS"))
	if !slices.Contains([]int{10, 25, 50, 100}, count) || seconds < 1 || seconds > 300 {
		t.Fatal("invalid capacity settings")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	root := t.TempDir()
	check(os.Chmod(root, 0700))
	vars := map[string]string{"APP_ENV": "local", "PLATFORM_DATABASE_URL": dsn, "PLATFORM_KEY": crypt.GenerateKey(crypt.AES256GCM), "TENANT_STORAGE_ROOT": root, "INERTIA_SSR": "true"}
	r, err := Open(config.NewEnv(vars))
	check(err)
	defer r.Close()
	check(r.Init(ctx))
	prepareCatalog(t, r, dsn)
	writer, err := sharedcatalog.Open(ctx, strings.Replace(dsn, "retepromo_platform_test", "retepromo_catalog_test", 1), true)
	check(err)
	defer writer.Close()
	pw := rand.Text()
	_, err = r.conn.Pool().ExecContext(ctx, "CREATE ROLE platform_http LOGIN PASSWORD '"+pw+"'; GRANT CONNECT ON DATABASE retepromo_platform_test TO platform_http; GRANT SELECT ON platform_stores TO platform_http")
	check(err)
	addr, err := url.Parse(dsn)
	check(err)
	addr.User = url.UserPassword("platform_http", pw)
	vars["PLATFORM_DATABASE_URL"] = addr.String()
	reader, err := Open(config.NewEnv(vars))
	check(err)
	defer reader.Close()
	check(reader.checkReader(ctx, config.NewEnv(vars)))
	reader.catalog = r.catalog
	g := &gateway{registry: reader, limit: 6, stores: map[string]*pair{}}
	defer g.sweep(context.Background(), true)
	srv := httptest.NewServer(g)
	defer srv.Close()
	srv.Client().Timeout = 8 * time.Second
	var shops []capacityShop
	var img bytes.Buffer
	check(png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	for _, n := range []int{10, 25, 50, 100} {
		if n > count {
			break
		}
		for len(shops) < n {
			name := fmt.Sprintf("shop%d.retepromo.test", len(shops)+1)
			s, err := r.Create(ctx, name, dsn)
			check(err)
			s, err = r.change(ctx, s, "active")
			check(err)
			settings, err := r.settings(s)
			check(err)
			conn, err := pgx.Connect(ctx, settings["DATABASE_URL"])
			check(err)
			_, err = conn.Exec(ctx, `INSERT INTO shop_suppliers(supplier,automatic,auto_prices) VALUES('supplier',true,true);
 UPDATE catalog_tax_settings SET price_mode='exclusive';
 INSERT INTO shop_pricing_rules(scope,target,method,steps) VALUES('store','','markup','[{"minimum":1,"amount":"40"}]')`)
			check(err)
			check(r.runStore(ctx, s, "tenant:reconcile"))
			var slug string
			check(conn.QueryRow(ctx, `UPDATE catalog_products SET name=$1,status='published',tax_class_id=(SELECT min(id) FROM catalog_tax_classes WHERE active) WHERE id IN (SELECT product_id FROM shop_offers WHERE original_id=99) RETURNING slug`, name).Scan(&slug))
			check(conn.Close(ctx))
			shops = append(shops, capacityShop{s, slug})
		}
		request := func(index int) (float64, int) {
			s := shops[index]
			start := time.Now()
			req, _ := http.NewRequest("GET", srv.URL+"/products/"+s.slug, nil)
			req.Host = s.Domain
			res, err := srv.Client().Do(req)
			if err != nil {
				return float64(time.Since(start).Microseconds()) / 1000, 1
			}
			raw, err := io.ReadAll(res.Body)
			res.Body.Close()
			elapsed := float64(time.Since(start).Microseconds()) / 1000
			if err != nil || res.StatusCode != 200 {
				return elapsed, 1
			}
			_, title, ok := strings.Cut(string(raw), "<h1")
			title, _, closed := strings.Cut(title, "</h1>")
			if !ok || !closed {
				return elapsed, 2
			}
			if !strings.Contains(title, s.Domain) || bytes.Contains(raw, []byte("10.12340")) || bytes.Contains(raw, []byte("11.50")) {
				return elapsed, 3
			}
			return elapsed, 0
		}
		for i := range n {
			if _, code := request(i); code != 0 {
				t.Fatalf("warm-up %d result %d", i, code)
			}
		}
		result := capacityResult{CPU: runtime.GOMAXPROCS(0), Shops: n}
		var baseline []float64
		for range 40 {
			v, code := request(0)
			if code != 0 {
				t.Fatal("baseline", code)
			}
			baseline = append(baseline, v)
		}
		result.HotAloneP95 = percentile(baseline, 95)
		start := time.Now()
		deadline := start.Add(time.Duration(seconds) * time.Second)
		var wg sync.WaitGroup
		var times [5][]float64
		var failures, missing, wrong [5]int
		for worker := range 5 {
			wg.Go(func() {
				for seq := worker; time.Now().Before(deadline); seq += 4 {
					index := 0
					if worker > 0 {
						index = 1 + (seq-1)%(n-1)
					}
					elapsed, code := request(index)
					if code != 0 {
						failures[worker]++
						if code == 2 {
							missing[worker]++
						}
						if code == 3 {
							wrong[worker]++
						}
						continue
					}
					times[worker] = append(times[worker], elapsed)
				}
			})
		}
		wg.Go(func() {
			for i := 0; time.Now().Before(deadline); i++ {
				shop := shops[1+i%(n-1)]
				_, err := writer.Import(ctx, &testKoala{image: img.Bytes(), retired: true}, sharedcatalog.Feed{Supplier: "supplier", Brands: []int64{7}, Currency: "EUR", Categories: map[int64]string{99: "Sport"}}, fmt.Sprintf("load-%d-%d", n, i))
				if err == nil {
					_, err = r.command(ctx, []string{"tenant:reconcile", shop.ID}, "", "")
				}
				if err == nil {
					err = r.runStore(ctx, shop.Store, "tenant:work")
				}
				if err != nil {
					result.BackgroundErrors++
				} else {
					result.Background++
				}
				time.Sleep(250 * time.Millisecond)
			}
		})
		for time.Now().Before(deadline) {
			raw, err := os.ReadFile("/sys/fs/cgroup/memory.current")
			check(err)
			mem, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
			check(err)
			stats, err := os.ReadFile("/sys/fs/cgroup/memory.stat")
			check(err)
			var anon int64
			for line := range strings.SplitSeq(string(stats), "\n") {
				if v, ok := strings.CutPrefix(line, "anon "); ok {
					anon, err = strconv.ParseInt(v, 10, 64)
					check(err)
				}
			}
			if anon == 0 {
				t.Fatal("missing anonymous memory")
			}
			var connections int64
			check(r.conn.Pool().QueryRowContext(ctx, "SELECT count(*) FROM pg_stat_activity WHERE backend_type='client backend'").Scan(&connections))
			g.mu.Lock()
			resident := len(g.stores)
			g.mu.Unlock()
			result.Samples = append(result.Samples, capacitySample{time.Since(start).Milliseconds(), mem, anon, connections, int64(reader.conn.Pool().Stats().OpenConnections), int64(resident)})
			time.Sleep(500 * time.Millisecond)
		}
		wg.Wait()
		check(r.conn.Pool().QueryRowContext(ctx, `SELECT sum(pg_database_size(datname))::bigint FROM pg_database WHERE datname LIKE 'shop_%' OR datname LIKE 'retepromo_%'`).Scan(&result.DBBytes))
		var all, other []float64
		for i, series := range times {
			all = append(all, series...)
			if i > 0 {
				other = append(other, series...)
			}
			result.Errors += failures[i]
			result.MissingSSR += missing[i]
			result.WrongShop += wrong[i]
		}
		result.Requests = len(all) + result.Errors
		result.Rate = float64(len(all)) / float64(seconds)
		result.P50 = percentile(all, 50)
		result.P95 = percentile(all, 95)
		result.P99 = percentile(all, 99)
		result.HotP95 = percentile(times[0], 95)
		result.OtherP95 = percentile(other, 95)
		raw, err := json.Marshal(result)
		check(err)
		fmt.Printf("MEASURE %s\n", raw)
		if result.WrongShop > 0 || result.Background == 0 || len(other) == 0 {
			t.Fatal("invalid run")
		}
	}
}
