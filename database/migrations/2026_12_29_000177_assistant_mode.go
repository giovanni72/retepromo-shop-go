package migrations

import (
	"context"

	"go.laravel.com/db"
)

func assistantMode(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE store_identity ADD COLUMN assistant_mode text NOT NULL DEFAULT 'full'
 CHECK (assistant_mode IN ('full','search'))`)
	return err
}
