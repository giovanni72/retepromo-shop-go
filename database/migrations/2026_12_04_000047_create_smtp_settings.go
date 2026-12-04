package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createSMTPSettings(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE store_smtp_settings (
			id bigint PRIMARY KEY CHECK (id = 1),
			revision bigint NOT NULL DEFAULT 0,
			enabled boolean NOT NULL DEFAULT false,
			host varchar(253) NOT NULL DEFAULT '',
			port integer NOT NULL DEFAULT 587 CHECK (port BETWEEN 1 AND 65535),
			security varchar(8) NOT NULL DEFAULT 'starttls' CHECK (security IN ('starttls','tls','local')),
			username varchar(254) NOT NULL DEFAULT '',
			password_ciphertext text NOT NULL DEFAULT '',
			timeout_seconds integer NOT NULL DEFAULT 15 CHECK (timeout_seconds BETWEEN 3 AND 25),
			sender_email varchar(254) NOT NULL DEFAULT '',
			sender_name varchar(120) NOT NULL DEFAULT '',
			reply_to varchar(254) NOT NULL DEFAULT ''
		)`,
		`INSERT INTO store_smtp_settings (id) VALUES (1)`,
		`ALTER TABLE shop_order_receipts DROP CONSTRAINT shop_order_receipts_pkey,
			ALTER COLUMN order_id DROP NOT NULL,
			ADD PRIMARY KEY (id),
			ADD COLUMN test_key text UNIQUE,
			DROP CONSTRAINT shop_order_receipt_kind,
			ADD CONSTRAINT shop_order_receipt_kind CHECK (
				(kind = 'test' AND order_id IS NULL AND test_key IS NOT NULL AND payload IS NOT NULL) OR
				(kind IN ('receipt','cancelled','refunded','staff_order','staff_cancel','payment','shipment','delivery','tracking')
					AND order_id IS NOT NULL AND test_key IS NULL)
			)`,
		`CREATE UNIQUE INDEX shop_order_receipts_order_event ON shop_order_receipts (order_id, revision, kind, sequence, recipient_key)`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
