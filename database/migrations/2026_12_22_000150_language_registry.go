package migrations

import (
	"context"
	"go.laravel.com/db"
)

func languageRegistry(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE store_identity ALTER COLUMN primary_locale TYPE varchar(12),
 ADD COLUMN language_registry text NOT NULL DEFAULT '{}';
 ALTER TABLE translation_revisions ALTER COLUMN locale TYPE varchar(12);`)
	return err
}
