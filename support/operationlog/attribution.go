package operationlog

import (
	"context"
	"encoding/json"
	"strconv"

	"go.laravel.com/db"
)

type actorKey struct{}
type supportKey struct{}
type Support struct {
	CentralID int64  `json:"central_id"`
	Shop      string `json:"shop"`
	Session   string `json:"session"`
}

func WithSupport(ctx context.Context, centralID int64, shop, session string) context.Context {
	return context.WithValue(ctx, supportKey{}, Support{centralID, shop, session})
}

func WithActor(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, actorKey{}, id)
}

func Transaction(ctx context.Context, write func(context.Context) error) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		id, _ := ctx.Value(actorKey{}).(int64)
		if id <= 0 {
			return write(tx)
		}
		previous, err := db.SelectOne[string](tx, "SELECT coalesce(current_setting('retepromo.administrator_id', true), '')")
		if err != nil {
			return err
		}
		const setActor = "SELECT set_config('retepromo.administrator_id', ?, true)"
		if _, err := db.Exec(tx, setActor, strconv.FormatInt(id, 10)); err != nil {
			return err
		}
		if support, ok := ctx.Value(supportKey{}).(Support); ok {
			data, err := json.Marshal(support)
			if err != nil {
				return err
			}
			old, err := db.SelectOne[string](tx, "SELECT coalesce(current_setting('retepromo.support', true), '')")
			if err != nil {
				return err
			}
			if _, err = db.Exec(tx, "SELECT set_config('retepromo.support', ?, true)", string(data)); err != nil {
				return err
			}
			if err := write(tx); err != nil {
				return err
			}
			if _, err = db.Exec(tx, "SELECT set_config('retepromo.support', ?, true)", old); err != nil {
				return err
			}
		} else if err := write(tx); err != nil {
			return err
		}
		// Releasing a savepoint preserves local settings in its parent transaction.
		_, err = db.Exec(tx, setActor, previous)
		return err
	})
}

func TransactionValue[T any](ctx context.Context, write func(context.Context) (T, error)) (T, error) {
	var value T
	if err := Transaction(ctx, func(tx context.Context) error {
		var err error
		value, err = write(tx)
		return err
	}); err != nil {
		var zero T
		return zero, err
	}
	return value, nil
}
