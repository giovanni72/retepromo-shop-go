package platform

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	laravel "go.laravel.com"

	"app/internal/sharedcatalog"
	"app/support/catalogimport"
)

// One invocation drains the active stores on this node. A timer may fire
// again while a large revision is still being processed.
func (r *Registry) syncStores(ctx context.Context, workers int) error {
	if r.catalog == nil || workers < 1 || workers > 8 {
		return errors.New("configurare il catalogo e da 1 a 8 worker")
	}
	lock, err := pgx.Connect(ctx, r.dsn)
	if err != nil {
		return errors.New("registro non disponibile")
	}
	defer releaseLease(lock)
	var acquired bool
	if err := lock.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1, 736901))", r.node).Scan(&acquired); err != nil || !acquired {
		return err
	}
	stores, err := r.stores(ctx)
	if err != nil {
		return err
	}
	type task struct {
		store                   Store
		started, more, reported bool
		err                     error
	}
	var queue []task
	for _, s := range stores {
		if s.State == "active" && !s.Expired {
			queue = append(queue, task{store: s})
		}
	}
	done := make(chan task, workers)
	var problems []error
	running := 0
	for len(queue) > 0 || running > 0 {
		for len(queue) > 0 && running < workers && ctx.Err() == nil {
			job := queue[0]
			queue = queue[1:]
			running++
			go func() {
				job.more = false
				if !job.started {
					job.err = r.syncEvents(ctx, job.store, false)
					job.started = true
				}
				if job.err == nil {
					job.err = r.withStore(ctx, job.store, func(ctx context.Context, app *laravel.App) error {
						var err error
						job.more, err = catalogimport.RefreshPages(sharedcatalog.WithReader(app.Context(ctx), r.catalog), 10)
						return err
					})
				}
				done <- job
			}()
		}
		if running == 0 {
			break
		}
		job := <-done
		running--
		if job.err != nil && !job.reported {
			job.reported = true
			problems = append(problems, fmt.Errorf("negozio %s: %w", job.store.ID, job.err))
		}
		if job.more {
			job.err = nil
			queue = append(queue, job)
		}
	}
	return errors.Join(ctx.Err(), errors.Join(problems...))
}
