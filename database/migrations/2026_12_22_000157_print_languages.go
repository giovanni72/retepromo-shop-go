package migrations

import (
	"context"
	"go.laravel.com/db"
)

func printLanguages(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE print_types ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}';
ALTER TABLE print_positions ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}';
ALTER TABLE print_codes ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}';
ALTER TABLE print_lists ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}';`)
	return err
}
