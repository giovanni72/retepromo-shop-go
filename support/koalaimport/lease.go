package koalaimport

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
)

type importLease struct {
	table  *db.Query
	column string
	id     int64
}

// The claim commits before the remote read. If the final transaction rolls
// back or the job panics, release only this attempt's token outside that transaction.
func (lease importLease) run(ctx context.Context, token string, work func() error) error {
	completed := false
	laravel.OnFinishFor(ctx, lease, func(ctx context.Context) error {
		if completed {
			return nil
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_, err := lease.table.WhereEq(lease.column, lease.id).WhereEq("lease_token", token).
			Update(cleanup, db.Values{"lease_token": nil, "lease_until": nil})
		return err
	})
	err := work()
	completed = err == nil
	return err
}
