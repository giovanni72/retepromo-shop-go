package jobs

import (
	"app/services"
	"app/support/suppliers"
	"context"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"strconv"
	"time"
)

type SupplierRun struct{ ID int64 }

func (j SupplierRun) UniqueID() string { return strconv.FormatInt(j.ID, 10) }
func (j SupplierRun) JobOptions() queue.Options {
	return queue.Options{UniqueFor: 12 * time.Minute, Timeout: 11 * time.Minute, Queue: "suppliers", MaxErrors: 3, RetryFor: 24 * time.Hour, Backoff: []time.Duration{time.Minute}}
}
func (j SupplierRun) Handle(ctx context.Context) error {
	if !suppliers.Enabled(ctx) {
		return nil
	}
	supplier, err := suppliers.Runs.WhereEq("id", j.ID).Value[string](db.Writer(ctx), "supplier")
	if err != nil {
		return err
	}
	lock := cache.Lock("supplier:"+supplier, 12*time.Minute)
	held, err := lock.Acquire(ctx)
	if err != nil {
		return err
	}
	if !held {
		return queue.Release(10 * time.Second)
	}
	defer lock.Release(context.WithoutCancel(ctx))
	deadline := time.Now().Add(25 * time.Second)
	for {
		more, err := suppliers.Step(ctx, j.ID)
		if err != nil || !more {
			return err
		}
		if time.Now().After(deadline) {
			return queue.Release(time.Second)
		}
	}
}
func WakeSupplier(ctx context.Context, id int64) error {
	q := services.From(ctx).KoalaQueue
	if q == nil {
		q = queue.From(ctx)
	}
	_, err := q.Dispatch(ctx, SupplierRun{ID: id})
	return err
}
func RecoverSuppliers(ctx context.Context) error {
	if !suppliers.Enabled(ctx) {
		return nil
	}
	err := suppliers.Schedule(ctx)
	ids, e := suppliers.Runs.WhereIn("state", suppliers.Pending).WhereRaw("(retry_at IS NULL OR retry_at<=now())").OrderBy("id").Select("id").Limit(20).Get[int64](db.Writer(ctx))
	if e != nil {
		return e
	}
	for _, id := range ids {
		if e = WakeSupplier(ctx, id); e != nil {
			return e
		}
	}
	return err
}
