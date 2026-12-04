package migrations

import (
	"context"

	"go.laravel.com/db"
)

func recordManualOrderPayments(ctx context.Context) error {
	if _, err := db.Exec(ctx, `CREATE TABLE shop_order_manual_payments (
		order_id bigint PRIMARY KEY REFERENCES shop_orders(id) ON DELETE RESTRICT,
		amount_cents bigint NOT NULL CHECK (amount_cents >= 0),
		currency varchar(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
		method_code varchar(20) NOT NULL CHECK (method_code IN ('bank_transfer', 'cash_on_delivery')),
		reference varchar(160) NOT NULL CHECK (char_length(btrim(reference)) > 0),
		administrator_id bigint NOT NULL,
		administrator_name text NOT NULL,
		recorded_at timestamp NOT NULL
	)`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE TRIGGER shop_order_manual_payments_immutable
		BEFORE UPDATE OR DELETE OR TRUNCATE ON shop_order_manual_payments
		FOR EACH STATEMENT EXECUTE FUNCTION protect_operation_events()`)
	return err
}
