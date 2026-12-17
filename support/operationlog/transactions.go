package operationlog

import (
	"context"
	"fmt"
	"log/slog"

	laravel "go.laravel.com"
	"go.laravel.com/db"
)

// Observe records the final database outcome, including an enclosing rollback.
// Never wait inside the transaction or interpret a pending commit as a failure.
func Observe(ctx context.Context, operation string, id int64) {
	observer, ok := db.ObserveTransaction(ctx)
	if !ok {
		return
	}
	laravel.OnFinish(ctx, func(ctx context.Context) error {
		outcome, ready := observer.Outcome()
		if !ready {
			return nil
		}
		message := "Database transaction"
		level := slog.LevelDebug
		switch outcome {
		case db.TransactionRolledBack:
			level = slog.LevelWarn
		case db.TransactionUnknown:
			level = slog.LevelError
			// The error journal retains the message but drops custom fields.
			message = fmt.Sprintf("Esito del commit incerto per %s, riferimento %d", operation, id)
		}
		slog.Log(ctx, level, message, "operation", operation, "resource_id", id, "outcome", outcome.String())
		return nil
	})
}
