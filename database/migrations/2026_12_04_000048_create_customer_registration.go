package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createCustomerRegistration(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE customer_registration_settings (
			id bigint PRIMARY KEY CHECK (id = 1),
			revision bigint NOT NULL DEFAULT 0,
			mode varchar(16) NOT NULL DEFAULT 'session' CHECK (mode IN ('session','immediate','confirmation'))
		)`,
		`INSERT INTO customer_registration_settings (id) VALUES (1)`,
		`ALTER TABLE customers ADD COLUMN email_verification_exempt boolean NOT NULL DEFAULT false`,
		`CREATE TABLE customer_email_confirmations (
			customer_id bigint PRIMARY KEY REFERENCES customers(id) ON DELETE CASCADE,
			email varchar(254) NOT NULL,
			digest varchar(64) NOT NULL UNIQUE,
			expires_at timestamp NOT NULL,
			last_sent_at timestamp NOT NULL
		)`,
		`ALTER TABLE shop_order_receipts ADD COLUMN confirmation_customer_id bigint REFERENCES customers(id) ON DELETE CASCADE,
			DROP CONSTRAINT shop_order_receipt_kind,
			ADD CONSTRAINT shop_order_receipt_kind CHECK (
				(kind = 'test' AND order_id IS NULL AND test_key IS NOT NULL AND confirmation_customer_id IS NULL AND payload IS NOT NULL) OR
				(kind = 'confirmation' AND order_id IS NULL AND test_key IS NULL AND confirmation_customer_id IS NOT NULL AND payload IS NOT NULL) OR
				(kind IN ('receipt','cancelled','refunded','staff_order','staff_cancel','payment','shipment','delivery','tracking')
					AND order_id IS NOT NULL AND test_key IS NULL AND confirmation_customer_id IS NULL)
			)`,
		`CREATE INDEX shop_order_receipts_confirmation_customer ON shop_order_receipts (confirmation_customer_id, id)
			WHERE confirmation_customer_id IS NOT NULL`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
