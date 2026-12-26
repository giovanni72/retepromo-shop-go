package migrations

import (
	"context"
	"go.laravel.com/db"
)

func afterSales(ctx context.Context) error {
	_, err := db.Exec(ctx, `
CREATE TABLE shop_return_settings (
 id smallint PRIMARY KEY CHECK(id=1), revision bigint NOT NULL DEFAULT 1,
 preferences jsonb NOT NULL DEFAULT '{}'
);
INSERT INTO shop_return_settings(id) VALUES(1);
CREATE TABLE shop_returns (
 id bigserial PRIMARY KEY, order_id bigint NOT NULL REFERENCES shop_orders(id),
 revision bigint NOT NULL, version bigint NOT NULL DEFAULT 1,
 kind text NOT NULL CHECK(kind IN ('return','cancel','damaged','missing','support','refund')),
 stage text NOT NULL DEFAULT 'new' CHECK(stage IN ('new','waiting','approved','receiving','refund','pending','review','closed','rejected','withdrawn')),
 items jsonb NOT NULL, physical boolean NOT NULL DEFAULT false,
 reason text NOT NULL, request_key text NOT NULL, admin_id bigint REFERENCES users(id) ON DELETE SET NULL,
 created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL,
 UNIQUE(order_id,request_key)
);
CREATE INDEX shop_returns_stage ON shop_returns(stage,updated_at,id);
CREATE TABLE shop_return_events (
 id bigserial PRIMARY KEY, return_id bigint NOT NULL REFERENCES shop_returns(id),
 action text NOT NULL, body text NOT NULL, internal boolean NOT NULL, actor text NOT NULL,
 admin_id bigint REFERENCES users(id) ON DELETE SET NULL, created_at timestamptz NOT NULL,
 photo bytea, CHECK(octet_length(photo)<=3145728)
);
CREATE INDEX shop_return_events_history ON shop_return_events(return_id,id);
CREATE TABLE shop_return_refunds (
 id bigserial PRIMARY KEY, return_id bigint NOT NULL REFERENCES shop_returns(id),
 order_id bigint NOT NULL REFERENCES shop_orders(id), admin_id bigint REFERENCES users(id) ON DELETE SET NULL,
 cents bigint NOT NULL CHECK(cents>0), shipping bigint NOT NULL CHECK(shipping BETWEEN 0 AND cents),
 state text NOT NULL CHECK(state IN ('pending','review','succeeded','failed')),
 method text NOT NULL, reference text NOT NULL, reason text NOT NULL, paid_on text NOT NULL,
 created_at timestamptz NOT NULL, confirmed_at timestamptz,
 UNIQUE(order_id,reference)
);
CREATE INDEX shop_return_refunds_case ON shop_return_refunds(return_id);
ALTER TABLE shop_payment_refunds DROP CONSTRAINT shop_payment_refunds_attempt_id_unique,
 ADD COLUMN return_refund_id bigint UNIQUE REFERENCES shop_return_refunds(id),
 ADD COLUMN inspection_id varchar(180) CHECK (inspection_id IS NULL OR (return_refund_id IS NOT NULL AND provider_refund_id IS NULL AND inspection_id <> '')),
 ADD COLUMN amount_cents bigint NOT NULL DEFAULT 0,
 ADD CONSTRAINT return_amount CHECK ((return_refund_id IS NULL AND amount_cents=0) OR (return_refund_id IS NOT NULL AND amount_cents>0));
CREATE UNIQUE INDEX shop_payment_refunds_original ON shop_payment_refunds(attempt_id) WHERE return_refund_id IS NULL;
CREATE UNIQUE INDEX shop_payment_refunds_external ON shop_payment_refunds(attempt_id,provider_refund_id) WHERE provider_refund_id IS NOT NULL;
DO $$
DECLARE keyname text;
BEGIN
 SELECT conname INTO STRICT keyname FROM pg_constraint WHERE conrelid='shop_order_stock_movements'::regclass
 AND contype='u' AND pg_get_constraintdef(oid)='UNIQUE (order_id, revision, product_id, variant_id, kind)';
 EXECUTE format('ALTER TABLE shop_order_stock_movements DROP CONSTRAINT %I',keyname);
END $$;
ALTER TABLE shop_order_stock_movements ADD COLUMN return_event_id bigint REFERENCES shop_return_events(id),
 ADD CONSTRAINT return_credit CHECK(return_event_id IS NULL OR (kind='credit' AND source='refund')),
 ADD CONSTRAINT unique_stock_event UNIQUE NULLS NOT DISTINCT(order_id,revision,product_id,variant_id,kind,return_event_id);
ALTER TABLE shop_order_receipts DROP CONSTRAINT shop_order_receipt_kind,
ADD CONSTRAINT shop_order_receipt_kind CHECK (
(kind='test' AND order_id IS NULL AND test_key IS NOT NULL AND confirmation_customer_id IS NULL AND payload IS NOT NULL) OR
(kind='confirmation' AND order_id IS NULL AND test_key IS NULL AND confirmation_customer_id IS NOT NULL AND payload IS NOT NULL) OR
(kind IN ('receipt','cancelled','refunded','staff_order','staff_cancel','payment','shipment','delivery','tracking','status','returns')
 AND order_id IS NOT NULL AND test_key IS NULL AND confirmation_customer_id IS NULL));`)
	return err
}
