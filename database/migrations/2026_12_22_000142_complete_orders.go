package migrations

import (
	"context"
	"go.laravel.com/db"
)

func completeOrders(ctx context.Context) error {
	_, err := db.Exec(ctx, `
ALTER TABLE shop_order_statuses DROP CONSTRAINT shop_order_status_catalog_role,
 ADD CONSTRAINT shop_order_status_catalog_role CHECK (role IN ('custom','awaiting','preparing','shipped','delivered','cancelled','refunded','completed'));
UPDATE shop_order_statuses s SET role='completed',lock_edits=true,revision=revision+1
 WHERE role='custom' AND name_it='Completato' AND name_en='Completed' AND NOT (disabled OR hidden OR production OR is_default)
 AND NOT EXISTS(SELECT 1 FROM shop_orders WHERE display_status_id=s.id)
 AND NOT EXISTS(SELECT 1 FROM shop_checkout_methods WHERE initial_status_id=s.id);
DO $$
DECLARE suffix text := ''; i integer := 0;
BEGIN
 IF NOT EXISTS(SELECT 1 FROM shop_order_statuses WHERE role='completed') THEN
  WHILE EXISTS(SELECT 1 FROM shop_order_statuses WHERE lower(name_it)='completato'||suffix OR lower(name_en)='completed'||suffix) LOOP
   i:=i+1; suffix:=' ('||i||')';
  END LOOP;
  INSERT INTO shop_order_statuses(name_it,name_en,role,color,sort_order,lock_edits)
   VALUES ('Completato'||suffix,'Completed'||suffix,'completed','#15803d',45,true);
 END IF;
END; $$;
CREATE OR REPLACE FUNCTION shop_guard_order_status() RETURNS trigger LANGUAGE plpgsql AS $$
		DECLARE selected_role text;
		BEGIN
			SELECT role INTO STRICT selected_role FROM shop_order_statuses WHERE id = NEW.display_status_id;
			IF TG_OP = 'UPDATE' THEN
				IF NEW.display_status_id <> OLD.display_status_id AND EXISTS (SELECT 1 FROM shop_order_statuses WHERE id=OLD.display_status_id AND role='completed')
				THEN RAISE EXCEPTION 'Order already closed' USING ERRCODE='23514',CONSTRAINT='shop_order_status_transition'; END IF;
				IF NEW.status_revision <>
					OLD.status_revision + (CASE WHEN NEW.display_status_id <> OLD.display_status_id THEN 1 ELSE 0 END)
				THEN RAISE EXCEPTION 'Stale order status' USING ERRCODE='23514',CONSTRAINT='shop_order_status_transition'; END IF;
			END IF;
			IF (NEW.status = 'cancelled' AND selected_role <> (CASE WHEN NEW.payment_status='refunded' THEN 'refunded' ELSE 'cancelled' END))
				OR (NEW.status = 'placed' AND NEW.fulfillment_status = 'shipped' AND selected_role <> 'shipped')
				OR (NEW.status='placed' AND NEW.fulfillment_status='delivered' AND selected_role NOT IN ('delivered','completed'))
				OR (selected_role='completed' AND NEW.gross_cents>0 AND NEW.payment_status<>'paid')
				OR (NEW.status = 'placed' AND NEW.fulfillment_status IN ('pending','preparing')
					AND (selected_role NOT IN ('awaiting','custom','preparing') OR NEW.payment_status='refunded'))
				OR (NEW.fulfillment_status = 'pending' AND selected_role = 'preparing')
			THEN RAISE EXCEPTION 'Use the protected order operation' USING ERRCODE='23514',CONSTRAINT='shop_order_status_transition'; END IF;
			RETURN NEW;
		END; $$;`)
	return err
}
