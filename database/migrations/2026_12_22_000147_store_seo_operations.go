package migrations

import (
	"context"

	"go.laravel.com/db"
)

func storeSEOOperations(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE store_seo ADD COLUMN operation_key text
 GENERATED ALWAYS AS (kind || '/' || locale || '/' || target::text) STORED;
 CREATE TRIGGER operation_event AFTER INSERT OR UPDATE OR DELETE ON store_seo
 FOR EACH ROW EXECUTE FUNCTION record_operation_event('pages','operation_key')`)
	return err
}
