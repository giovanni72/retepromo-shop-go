package migrations

import (
	"context"

	"go.laravel.com/db"
)

func remoContext(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE admin_remo_messages
 ADD COLUMN remaining text NOT NULL DEFAULT '',
 ADD COLUMN ai_products text NOT NULL DEFAULT ''`)
	return err
}
