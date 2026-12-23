package cart

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// Mutate commits the locked cart and its lines together. The callback calls
// change once after a successful edit, and skips it for an unchanged replay.
func Mutate[T any](ctx context.Context, work func(context.Context, func(Cart) error) (T, error)) (T, error) {
	var expected T
	var proof *db.Query
	var observer *db.TransactionObserver
	result, err := db.TransactionValue(ctx, func(tx context.Context) (T, error) {
		change := func(c Cart) error {
			// xmin identifies this exact PostgreSQL row version, even if a concurrent
			// request would have advanced the same revision after a rollback.
			xid, err := Carts.WhereEq("id", c.ID).WhereEq("revision", c.Revision).SelectRaw("xmin::text").
				UpdateReturning[string](tx, db.Values{"revision": c.Revision + 1, "updated_at": date.Now(tx)})
			if err != nil {
				return err
			}
			proof = Carts.WhereEq("id", c.ID).WhereEq("revision", c.Revision+1).WhereRaw("xmin::text = ?", xid)
			if c.CustomerID != nil {
				proof = proof.WhereEq("customer_id", *c.CustomerID)
			} else if c.GuestToken != nil {
				proof = proof.WhereNull("customer_id").WhereEq("guest_token", *c.GuestToken).Where("expires_at", ">", date.Now(tx))
			} else {
				proof = nil
			}
			return nil
		}
		value, err := work(tx, change)
		if err == nil && proof != nil && !db.From(ctx).InTransaction() {
			observer, _ = db.ObserveTransaction(tx)
			expected = value
		}
		return value, err
	})
	if err != nil && observer != nil && ctx.Err() == nil {
		if outcome, ready := observer.Outcome(); ready && outcome == db.TransactionUnknown {
			if found, readErr := proof.Exists(db.Writer(ctx)); readErr == nil && found {
				return expected, nil
			}
		}
	}
	return result, err
}

func Edit(ctx context.Context, work func(context.Context, func(Cart) error) error) error {
	_, err := Mutate(ctx, func(tx context.Context, change func(Cart) error) (struct{}, error) {
		return struct{}{}, work(tx, change)
	})
	return err
}
