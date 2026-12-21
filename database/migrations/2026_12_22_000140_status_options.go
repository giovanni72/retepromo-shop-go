package migrations

import (
	"context"
	"go.laravel.com/db"
)

func statusOptions(ctx context.Context) error {
	_, err := db.Exec(ctx, `
ALTER TABLE shop_order_statuses ADD COLUMN description text NOT NULL DEFAULT '',
ADD COLUMN disabled boolean NOT NULL DEFAULT false,
ADD COLUMN hidden boolean NOT NULL DEFAULT false,
ADD COLUMN is_default boolean NOT NULL DEFAULT false,
ADD COLUMN notify boolean NOT NULL DEFAULT false,
ADD COLUMN subject_it text NOT NULL DEFAULT '',
ADD COLUMN subject_en text NOT NULL DEFAULT '',
ADD COLUMN body_it text NOT NULL DEFAULT '',
ADD COLUMN body_en text NOT NULL DEFAULT '',
ADD COLUMN icon text NOT NULL DEFAULT '',
ADD COLUMN show_summary boolean NOT NULL DEFAULT false,
ADD COLUMN show_tracking boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX shop_one_default_status ON shop_order_statuses(is_default) WHERE is_default;
INSERT INTO shop_order_statuses(name_it,name_en,role,color,sort_order) VALUES ('Completato','Completed','custom','#15803d',45) ON CONFLICT DO NOTHING;
ALTER TABLE shop_order_status_history ADD COLUMN comment text NOT NULL DEFAULT '',ADD COLUMN notified boolean NOT NULL DEFAULT false;
ALTER TABLE shop_order_receipts DROP CONSTRAINT shop_order_receipt_kind,
ADD CONSTRAINT shop_order_receipt_kind CHECK (
(kind='test' AND order_id IS NULL AND test_key IS NOT NULL AND confirmation_customer_id IS NULL AND payload IS NOT NULL) OR
(kind='confirmation' AND order_id IS NULL AND test_key IS NULL AND confirmation_customer_id IS NOT NULL AND payload IS NOT NULL) OR
(kind IN ('receipt','cancelled','refunded','staff_order','staff_cancel','payment','shipment','delivery','tracking','status')
 AND order_id IS NOT NULL AND test_key IS NULL AND confirmation_customer_id IS NULL));`)
	return err
}
