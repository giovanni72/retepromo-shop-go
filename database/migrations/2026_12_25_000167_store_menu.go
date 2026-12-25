package migrations

import (
	"context"
	"go.laravel.com/db"
)

func storeMenu(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE catalog_menu (
 id integer PRIMARY KEY CHECK(id=1),
 revision bigint NOT NULL DEFAULT 0,
 items jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(items)='array')
 );
 INSERT INTO catalog_menu(id) VALUES(1);
 CREATE TRIGGER operation_event AFTER UPDATE ON catalog_menu
 FOR EACH ROW EXECUTE FUNCTION record_operation_event('catalog','id');`)
	return err
}
