package migrations

import (
	"context"
	"go.laravel.com/db"
)

func printArtwork(ctx context.Context) error {
	for _, sql := range []string{
		`ALTER TABLE shop_checkout_settings ADD COLUMN artwork_required boolean NOT NULL DEFAULT false`,
		`CREATE TABLE print_artworks(id bigserial PRIMARY KEY, cart_id bigint REFERENCES shop_carts ON DELETE CASCADE, order_id bigint REFERENCES shop_orders ON DELETE CASCADE, configuration_id varchar(64) NOT NULL, combination_id bigint NOT NULL, label text NOT NULL, filename text NOT NULL, content bytea NOT NULL, UNIQUE(configuration_id,combination_id), CHECK(num_nonnulls(cart_id,order_id)=1))`,
		`CREATE INDEX print_artworks_order ON print_artworks(order_id)`,
		`CREATE INDEX print_artworks_cart ON print_artworks(cart_id)`,
		`CREATE FUNCTION clean_configuration_artwork() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF OLD.configuration_id <> '' AND NOT EXISTS(SELECT 1 FROM shop_cart_items WHERE cart_id=OLD.cart_id AND configuration_id=OLD.configuration_id) THEN DELETE FROM print_artworks WHERE cart_id=OLD.cart_id AND configuration_id=OLD.configuration_id; END IF; RETURN NULL; END $$`,
		`CREATE TRIGGER clean_configuration_artwork AFTER DELETE ON shop_cart_items FOR EACH ROW EXECUTE FUNCTION clean_configuration_artwork()`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}
