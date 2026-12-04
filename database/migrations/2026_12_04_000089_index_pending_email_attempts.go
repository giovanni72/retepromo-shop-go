package migrations

import (
	"context"

	"go.laravel.com/db"
)

func indexPendingEmailAttempts(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE INDEX shop_order_notification_attempts_sending
		ON shop_order_notification_attempts (started_at, token) WHERE outcome = 'sending'`)
	return err
}
