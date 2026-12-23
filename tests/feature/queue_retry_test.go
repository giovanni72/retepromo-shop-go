package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"

	"app/bootstrap"
)

func TestQueueRetryPublication(t *testing.T) {
	fault := &lostReply{prefix: `insert into "jobs"`}
	options := bootstrap.ShopOptions()
	options.DB = retryPool(t, fault)
	shop := laraveltest.New(t, options, koalaQueueEnv()).FreezeSecond()
	ctx := shop.Context()
	driver := queue.NewDatabaseDriver(options.DB, "jobs")
	payload := []byte(`{"id":"` + queue.NewID() + `","job":"probe"}`)
	push := func() {
		t.Helper()
		if err := driver.Push(ctx, "probe", payload, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		if _, err := db.Table("queue_publications").WhereEq("queue", "probe").Delete(ctx); err != nil {
			t.Error(err)
		}
		if _, err := driver.Clear(ctx, "probe"); err != nil {
			t.Error(err)
		}
	}()
	push()
	if fault.calls.Load() != 2 {
		t.Fatalf("calls=%d", fault.calls.Load())
	}
	shop.AssertDatabaseCount("jobs", 1)
	shop.AssertDatabaseHas("jobs", db.Values{"queue": "probe", "attempts": 0, "available_at": shop.Now().Add(time.Minute)})
	if _, err := driver.Clear(ctx, "probe"); err != nil {
		t.Fatal(err)
	}
	push()
	shop.AssertDatabaseCount("jobs", 0)
	shop.TravelTo(shop.Now().Add(time.Second))
	push()
	shop.AssertDatabaseCount("jobs", 1)

	other := []byte(`{"id":"` + queue.NewID() + `","job":"probe"}`)
	if err := driver.PushBulk(ctx, "probe", [][]byte{payload, other, other}); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseCount("jobs", 2)
}
