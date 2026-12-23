package operationlog

import (
	"context"
	"errors"
	"log/slog"

	"go.laravel.com/db"
)

type writeReceipt struct {
	Xid     string
	Started string
}

func UpdateOne(ctx context.Context, q *db.Query, values db.Values) (int, error) {
	return conditionalWrite(ctx, func(tx context.Context) ([]writeReceipt, error) {
		return q.SelectRaw(receiptColumns).UpdateReturning[[]writeReceipt](tx, values)
	})
}

func DeleteOne(ctx context.Context, q *db.Query) (int, error) {
	return conditionalWrite(ctx, func(tx context.Context) ([]writeReceipt, error) {
		return q.SelectRaw(receiptColumns).DeleteReturning[[]writeReceipt](tx)
	})
}

const receiptColumns = "pg_current_xact_id()::text AS xid, extract(epoch from pg_postmaster_start_time())::text AS started"

// The row count belongs to one transaction. Repeating the statement could
// turn a successful compare-and-set or deletion into a false conflict.
func conditionalWrite(ctx context.Context, write func(context.Context) ([]writeReceipt, error)) (int, error) {
	var observer *db.TransactionObserver
	var rows []writeReceipt
	err := db.Transaction(ctx, func(tx context.Context) error {
		var err error
		rows, err = write(tx)
		if err != nil {
			return err
		}
		if len(rows) > 1 {
			return errors.New("conditional write matched multiple rows")
		}
		if !db.From(ctx).InTransaction() {
			observer, _ = db.ObserveTransaction(tx)
		}
		return nil
	})
	if err == nil {
		return len(rows), nil
	}
	if observer != nil && ctx.Err() == nil {
		if outcome, ready := observer.Outcome(); ready && outcome == db.TransactionUnknown {
			// A completed statement matching no rows cannot have changed a target.
			if len(rows) == 0 {
				return 0, nil
			}
			ok, checkErr := db.SelectOne[bool](db.Writer(ctx), `SELECT NOT pg_is_in_recovery() AND extract(epoch from pg_postmaster_start_time())::text = ?
 AND pg_xact_status(?::text::xid8) = 'committed'`, rows[0].Started, rows[0].Xid)
			if checkErr == nil && ok {
				return 1, nil
			}
			slog.WarnContext(ctx, "Conditional write commit unconfirmed")
		}
	}
	return 0, err
}
