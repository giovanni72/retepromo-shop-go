package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"

	"app/services"
	"app/support/catalogimport"
	"app/support/koalaimport"
)

const koalaQueue = "koala"
const koalaContentBudget = 12 * time.Second
const koalaMediaWorkers = 2

type KoalaImport struct {
	ShopID    string `json:",omitempty"`
	JobID     int64
	MediaSlot int
}

func (job KoalaImport) UniqueID() string {
	return fmt.Sprintf("%s:%d:%d", job.ShopID, job.JobID, job.MediaSlot)
}

func (job KoalaImport) JobOptions() queue.Options {
	timeout := 45 * time.Second
	if job.MediaSlot > 0 {
		timeout = 11 * time.Minute
	}
	// A lost payload must not block scheduler recovery indefinitely.
	return queue.Options{UniqueFor: timeout + time.Minute, Queue: koalaQueue, RetryFor: 24 * time.Hour, Timeout: timeout,
		MaxErrors: 3, Backoff: []time.Duration{5 * time.Second, 15 * time.Second}}
}

func (job KoalaImport) Handle(ctx context.Context) (err error) {
	svc := services.From(ctx)
	if svc.Managed && (!svc.Koala.ModuleEnabled() || job.ShopID != "" && job.ShopID != svc.ManagedShopID) {
		return nil
	}
	// A retry may outlive UniqueFor. Keep the execution lock for overlapping deliveries.
	lock := cache.Lock(fmt.Sprintf("koala:import:%d:%d", job.JobID, job.MediaSlot), job.JobOptions().UniqueFor)
	held, err := lock.Acquire(ctx)
	if err != nil {
		return err
	}
	if !held {
		// A crashed worker's execution lock can outlive its queue reservation.
		return queue.Release(15 * time.Second)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if _, releaseErr := lock.Release(cleanup); err == nil {
			err = releaseErr
		}
	}()

	lot, err := catalogimport.Jobs.Find[catalogimport.Job](db.Writer(ctx), job.JobID)
	if err != nil || !catalogimport.IsKoala(lot) || (lot.State != "queued" && lot.State != "running") {
		return err
	}
	if job.MediaSlot > 0 {
		if _, err := koalaimport.AdvanceMedia(ctx, job.JobID); err != nil {
			return err
		}
		return continueMedia(ctx, job.JobID)
	}

	more, err := koalaimport.RunContent(ctx, lot, koalaContentBudget)
	if err != nil {
		return err
	}
	if lot.ImportsMedia {
		if err := wakeMedia(ctx, job.JobID); err != nil {
			return err
		}
	}
	if more {
		return queue.Release(0)
	}
	return nil
}

func continueMedia(ctx context.Context, jobID int64) error {
	active, err := catalogimport.Jobs.WhereEq("id", jobID).WhereIn("state", []string{"queued", "running"}).Exists(db.Writer(ctx))
	if err != nil || !active {
		return err
	}
	next, err := koalaimport.NextMedia(db.Writer(ctx), jobID)
	if err != nil || next == nil {
		return err
	}
	return queue.Release(max(time.Second, next.Sub(date.Now(ctx))))
}

func wakeMedia(ctx context.Context, jobID int64) error {
	next, err := koalaimport.NextMedia(db.Writer(ctx), jobID)
	if err != nil || next == nil {
		return err
	}
	shopID := services.From(ctx).ManagedShopID
	for slot := 1; slot <= koalaMediaWorkers; slot++ {
		if _, err := queue.DelayUntil(*next).Dispatch(ctx, KoalaImport{ShopID: shopID, JobID: jobID, MediaSlot: slot}); err != nil {
			return err
		}
	}
	return nil
}

func WakeKoala(ctx context.Context, jobID int64) error {
	active, err := catalogimport.Jobs.WhereEq("id", jobID).WhereLike("source", "k:%", true).
		WhereIn("state", []string{"queued", "running"}).Exists(db.Writer(ctx))
	if err != nil || !active {
		return err
	}
	svc := services.From(ctx)
	if svc.Managed && !svc.Koala.ModuleEnabled() {
		return nil
	}
	q := svc.KoalaQueue
	if q == nil {
		q = queue.From(ctx)
	}
	_, err = q.Dispatch(ctx, KoalaImport{ShopID: svc.ManagedShopID, JobID: jobID})
	return err
}

func RecoverKoala(ctx context.Context) error {
	if svc := services.From(ctx); svc.Managed && !svc.Koala.ModuleEnabled() {
		return nil
	}
	ids, err := catalogimport.Jobs.WhereLike("source", "k:%", true).WhereIn("state", []string{"queued", "running"}).
		Where("updated_at", "<", date.Now(ctx).Add(-30*time.Second)).OrderBy("updated_at").Limit(50).Pluck[int64](db.Writer(ctx), "id")
	if err != nil {
		return err
	}
	var dispatchErr error
	for _, id := range ids {
		dispatchErr = errors.Join(dispatchErr, WakeKoala(ctx, id))
	}
	return dispatchErr
}
