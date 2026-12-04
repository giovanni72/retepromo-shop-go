package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addOrderReferences(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE TABLE shop_order_reference_counters (
			year integer PRIMARY KEY,
			last_number bigint NOT NULL CHECK (last_number > 0)
		)`,
		`ALTER TABLE shop_orders ADD COLUMN reference varchar(40)`,
		`WITH dated AS (
			SELECT o.id, o.created_at, extract(year FROM timezone(s.time_zone, o.created_at AT TIME ZONE 'UTC'))::integer AS year
			FROM shop_orders o CROSS JOIN store_regional_settings s WHERE s.id = 1
		), numbered AS (
			SELECT id, year, row_number() OVER (PARTITION BY year ORDER BY created_at, id) AS number FROM dated
		), assigned AS (
			UPDATE shop_orders o SET reference = 'ORD-' || n.year || '-' || n.number
			FROM numbered n WHERE o.id = n.id RETURNING n.year, n.number
		)
		INSERT INTO shop_order_reference_counters (year, last_number)
			SELECT year, max(number) FROM assigned GROUP BY year`,
		`ALTER TABLE shop_orders ALTER COLUMN reference SET NOT NULL,
			ADD CONSTRAINT shop_orders_reference_unique UNIQUE (reference),
			ADD CONSTRAINT shop_orders_reference_format CHECK (reference ~ '^ORD-[0-9]{4}-[1-9][0-9]*$')`,
		`CREATE FUNCTION assign_shop_order_reference() RETURNS trigger LANGUAGE plpgsql AS $$
		DECLARE
			shop_zone text;
			order_year integer;
			order_number bigint;
		BEGIN
			SELECT time_zone INTO STRICT shop_zone FROM store_regional_settings WHERE id = 1 FOR SHARE;
			order_year := extract(year FROM timezone(shop_zone, NEW.created_at AT TIME ZONE 'UTC'))::integer;
			INSERT INTO shop_order_reference_counters (year, last_number)
			VALUES (order_year, 1)
			ON CONFLICT (year) DO UPDATE SET last_number = shop_order_reference_counters.last_number + 1
			RETURNING last_number INTO order_number;
			NEW.reference := 'ORD-' || order_year || '-' || order_number;
			RETURN NEW;
		END;
		$$`,
		`CREATE TRIGGER shop_orders_assign_reference BEFORE INSERT ON shop_orders
			FOR EACH ROW EXECUTE FUNCTION assign_shop_order_reference()`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
