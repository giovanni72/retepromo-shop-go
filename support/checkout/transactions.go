package checkout

import (
	"context"
	"errors"
	"log/slog"

	"go.laravel.com/db"

	"app/support/operationlog"
)

func retryCommercialTransaction[T any](
	ctx context.Context,
	transaction func(context.Context, func(context.Context) (T, error)) (T, error),
	work func(context.Context) (T, error),
) (T, error) {
	// A savepoint cannot restart its parent transaction's snapshot.
	attempts := 3
	if db.From(ctx).InTransaction() {
		attempts = 1
	}
	for attempt := 1; ; attempt++ {
		result, err := transaction(ctx, work)
		if attempt == attempts || ctx.Err() != nil {
			return result, err
		}
		conflict, ok := errors.AsType[*db.QueryError](err)
		if !ok || (conflict.Code != "40001" && conflict.Code != "40P01") {
			return result, err
		}
		slog.WarnContext(ctx, "Retrying a commercial transaction", "sqlstate", conflict.Code, "next_attempt", attempt+1)
	}
}

func retryOrderWrite(ctx context.Context, write func(context.Context) error) error {
	_, err := retryCommercialTransaction(ctx, operationlog.TransactionValue, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, write(ctx)
	})
	return err
}
