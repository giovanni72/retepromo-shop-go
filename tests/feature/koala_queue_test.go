package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"

	"app/bootstrap"
	"app/database/factories"
	"app/jobs"
	"app/services"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/fiscal"
	"app/tests"
)

func koalaQueueEnv() laraveltest.Option {
	return laraveltest.Env(map[string]string{"CACHE_STORE": "database", "QUEUE_CONNECTION": "database", "SESSION_DRIVER": "memory", "OTEL_SDK_DISABLED": "true"})
}

func TestKoalaConcurrentWake(t *testing.T) {
	// Use a real connection pool outside the rollback transaction for concurrent dispatch.
	base := tests.New(t)
	pool, err := db.Open(db.Config{URL: config.From(base.Context()).Database.URL}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	testKoalaWake(t, pool, nil)
}

func TestKoalaConcurrentWakeLostReply(t *testing.T) {
	fault := &lostReply{prefix: `insert into "jobs"`}
	testKoalaWake(t, retryPool(t, fault), fault)
}

func testKoalaWake(t *testing.T, pool *db.DB, fault *lostReply) {
	t.Helper()
	options := bootstrap.ShopOptions()
	options.DB = pool
	shop := laraveltest.New(t, options, koalaQueueEnv())
	admin := tests.AdminOnSharedDatabase(t, shop, koalaQueueEnv())
	ctx, panel := shop.Context(), admin.Context()
	bootstrap.BindKoalaQueue(panel, ctx)
	now := shop.Now().Add(-time.Minute)
	id, err := catalogimport.Jobs.InsertGetID(ctx, db.Values{
		"review_key": "koala-concurrent", "source": "k:concurrent", "currency": "EUR",
		"price_mode": "exclusive", "state": "running", "created_at": now, "updated_at": now,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := catalogimport.Jobs.WhereEq("id", id).Delete(ctx); err != nil {
			t.Error(err)
		}
	}()
	const callers = 16
	start := make(chan struct{})
	results := make(chan error, callers)
	for i := range callers {
		go func() {
			<-start
			if i%2 == 0 {
				results <- jobs.WakeKoala(panel, id)
			} else {
				results <- jobs.RecoverKoala(ctx)
			}
		}()
	}
	close(start)
	for range callers {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if fault != nil && fault.calls.Swap(0) != 2 {
		t.Fatal("expected one publication and one SQL retry")
	}
	shop.AssertDatabaseCount("jobs", 1)
	if fault != nil {
		for slot := 1; slot <= 2; slot++ {
			for range 2 {
				if _, err := queue.DelayUntil(shop.Now().Add(time.Minute)).Dispatch(ctx, jobs.KoalaImport{JobID: id, MediaSlot: slot}); err != nil {
					t.Fatal(err)
				}
			}
			if n := fault.calls.Swap(0); n != 2 {
				t.Fatalf("slot %d: %d attempts", slot, n)
			}
			shop.AssertDatabaseCount("jobs", slot+1)
		}
	}
	if _, err := catalogimport.Jobs.WhereEq("id", id).Update(ctx, db.Values{"state": "paused"}); err != nil {
		t.Fatal(err)
	}
	if fault != nil {
		shop.Command("queue:work --queue=koala --stop-when-empty").AssertSuccessful()
		shop.AssertDatabaseCount("jobs", 2)
		shop.Travel(2 * time.Minute)
	}
	shop.Command("queue:work --queue=koala --stop-when-empty").AssertSuccessful()
	shop.AssertDatabaseCount("jobs", 0)
	shop.AssertDatabaseCount("failed_jobs", 0)
}

func TestKoalaQueuePauseAndRecovery(t *testing.T) {
	shop := tests.New(t, koalaQueueEnv()).FreezeSecond()
	admin := tests.AdminOnSharedDatabase(t, shop, koalaQueueEnv()).TravelTo(shop.Now())
	ctx := shop.Context()
	bootstrap.BindKoalaQueue(admin.Context(), ctx)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	settings, err := fiscal.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	id, err := catalogimport.CreateExternal(ctx, "k:queue", "Koala", owner.ID, settings, tax, 2200, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("koala_import_requests").Insert(ctx, db.Values{
		"job_id": id, "brand_id": 1, "target_brand_id": 1, "language_id": 1, "source_price_mode": "exclusive",
	}); err != nil {
		t.Fatal(err)
	}
	var items []catalogimport.ExternalItem
	for _, sku := range []string{"koala-one", "koala-two"} {
		items = append(items, catalogimport.ExternalItem{Product: catalogimport.Product{
			SourceID: sku, Translation: catalog.Translation{Name: sku}, Model: strings.ToUpper(sku),
			Slug: sku, Price: "10.00", MinimumQuantity: 1, Packs: 1, TaxClassID: &tax,
		}})
	}
	if err := catalogimport.AppendExternal(ctx, catalogimport.Job{ID: id, Source: "k:queue"}, items, false); err != nil {
		t.Fatal(err)
	}
	svc := services.From(ctx)
	svc.Managed = true
	if err := jobs.WakeKoala(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := (jobs.KoalaImport{JobID: id}).Handle(ctx); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseCount("jobs", 0).AssertDatabaseCount("catalog_products", 0)
	svc.Managed = false
	if worked, err := catalogimport.Advance(ctx, id); err != nil || !worked {
		t.Fatalf("first item: %v, %v", worked, err)
	}
	if err := jobs.WakeKoala(admin.Context(), id); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseCount("jobs", 1)
	path := fmt.Sprintf("%s/%d", koalaHistory, id)
	admin.PutJSON(path, map[string]any{"generation": 0, "paused": true}).AssertRedirect(path)
	options := bootstrap.QueueWorkerOptions()
	options.DB = db.From(ctx)
	worker := laraveltest.New(t, options, koalaQueueEnv())
	drain := func() {
		worker.TravelTo(shop.Now()).Command("queue:work --queue=koala --stop-when-empty").AssertSuccessful()
		shop.AssertDatabaseCount("failed_jobs", 0)
		shop.AssertDatabaseCount("jobs", 0)
	}
	drain()
	admin.Get(path).AssertProp("job.state", "paused").AssertProp("totals.imported", 1).AssertProp("totals.pending", 1)
	adminSvc := services.From(admin.Context())
	adminSvc.Managed = true
	admin.Get(path).AssertProp("resumeBlocked", true)
	admin.PutJSON(path, map[string]any{"generation": 1, "paused": false}).AssertUnprocessable()
	admin.Get(path).AssertProp("job.state", "paused")
	adminSvc.Managed = false
	admin.PutJSON(path, map[string]any{"generation": 1, "paused": false}).AssertRedirect(path)
	shop.AssertDatabaseCount("jobs", 1)
	// Simulate a missing payload with its dispatch lock still held.
	if _, err := db.Table("jobs").WhereEq("queue", "koala").Delete(ctx); err != nil {
		t.Fatal(err)
	}
	shop.Travel(time.Minute)
	if err := jobs.RecoverKoala(ctx); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseCount("jobs", 0)
	shop.Travel(time.Minute)
	if err := jobs.RecoverKoala(ctx); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseCount("jobs", 1)
	// Leave a reserved delivery and its execution lock behind, as after a hard stop.
	driver := queue.NewDatabaseDriver(db.From(ctx), "jobs")
	reserved, err := driver.Reserve(ctx, []string{"koala"})
	if err != nil || reserved == nil {
		t.Fatalf("reservation: %v, %v", reserved, err)
	}
	lock := cache.Lock(fmt.Sprintf("koala:import:%d:0", id), (jobs.KoalaImport{}).JobOptions().UniqueFor)
	if held, err := lock.Acquire(ctx); err != nil || !held {
		t.Fatalf("worker lock: %v, %v", held, err)
	}
	shop.Travel(queue.Lease + time.Second)
	worker.TravelTo(shop.Now()).Command("queue:work --queue=koala --stop-when-empty").AssertSuccessful()
	shop.AssertDatabaseCount("jobs", 1)
	shop.AssertDatabaseCount("catalog_import_receipts", 1)
	if err := jobs.RecoverKoala(ctx); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseCount("jobs", 1)
	shop.Travel(time.Minute)
	drain()
	admin.Get(path).AssertProp("job.state", "completed").AssertProp("totals.imported", 2).AssertProp("totals.pending", 0)
	shop.AssertDatabaseCount("catalog_import_receipts", 2)
	shop.AssertDatabaseCount("catalog_products", 2)
}

func TestKoalaQueueSeparatesLotsStoresAndMediaSlots(t *testing.T) {
	shop := tests.New(t, koalaQueueEnv())
	for range 2 {
		for _, job := range []jobs.KoalaImport{{JobID: 1}, {JobID: 2}, {JobID: 1, MediaSlot: 1}, {JobID: 1, MediaSlot: 2}, {JobID: 1, ShopID: "other"}} {
			if _, err := queue.Dispatch(shop.Context(), job); err != nil {
				t.Fatal(err)
			}
		}
	}
	shop.AssertDatabaseCount("jobs", 5)
}
