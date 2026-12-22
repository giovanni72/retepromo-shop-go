package migrations

import (
	"context"
	"go.laravel.com/db"
)

func orderRules(ctx context.Context) error {
	_, err := db.Exec(ctx, `
ALTER TABLE shop_checkout_settings ADD COLUMN order_rules jsonb NOT NULL DEFAULT '{"revision":0,"mockup_production":true,"mockup_shipping":true,"manual_approval":true,"bank_shipping":true,"online_production":true}';
ALTER TABLE shop_order_statuses ADD COLUMN production boolean NOT NULL DEFAULT false, ADD COLUMN lock_edits boolean NOT NULL DEFAULT false;
INSERT INTO shop_order_statuses(name_it,name_en,role,color,sort_order,production,lock_edits)
 VALUES ('In produzione','In production','custom','#9333ea',25,true,true) ON CONFLICT DO NOTHING;`)
	return err
}
