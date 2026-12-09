package migrations

import (
	"context"

	"go.laravel.com/db"
)

func recordBrandColorOperations(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TRIGGER operation_event AFTER INSERT OR UPDATE OR DELETE ON catalog_brand_colors
		FOR EACH ROW EXECUTE FUNCTION record_operation_event('catalog', 'id')`)
	return err
}
