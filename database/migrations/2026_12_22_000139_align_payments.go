package migrations

import (
	"context"
	"go.laravel.com/db"
)

func alignPayments(ctx context.Context) error {
	_, err := db.Exec(ctx, `
UPDATE shop_checkout_methods SET initial_status_id=NULL WHERE initial_status_id IN
 (SELECT id FROM shop_order_statuses WHERE lower(trim(name_it))='pagato' OR lower(trim(name_en))='paid');
WITH changed AS (
 UPDATE shop_orders o SET display_status_id=t.id,status_revision=o.status_revision+1,
 fulfillment_status=CASE WHEN t.role='preparing' THEN 'preparing' ELSE o.fulfillment_status END
 FROM shop_order_statuses s, shop_order_statuses t
 WHERE s.id=o.display_status_id AND o.status='placed' AND o.fulfillment_status IN ('pending','preparing')
 AND ((s.role='awaiting' AND o.payment_status='paid') OR (s.role='custom' AND (lower(trim(s.name_it))='pagato' OR lower(trim(s.name_en))='paid')))
 AND t.role=CASE WHEN o.payment_status='paid' THEN 'preparing' ELSE 'awaiting' END
 RETURNING o.id,o.status_revision,t.id AS target,t.name_it,t.name_en,t.color)
INSERT INTO shop_order_status_history(order_id,revision,status_id,name_it,name_en,color,created_at)
 SELECT id,status_revision,target,name_it,name_en,color,now() FROM changed;
DELETE FROM shop_order_statuses s WHERE role='custom' AND name_it='Pagato' AND name_en='Paid'
 AND NOT EXISTS(SELECT 1 FROM shop_order_status_history WHERE status_id=s.id)
 AND NOT EXISTS(SELECT 1 FROM shop_orders WHERE display_status_id=s.id);`)
	return err
}
