package migrations

import (
	"context"

	"go.laravel.com/db"
)

func identifyFulfillmentRequests(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE shop_order_events DROP CONSTRAINT shop_order_events_note,
		ADD CONSTRAINT shop_order_events_request CHECK (
			(action <> 'note' OR (request_key IS NOT NULL AND char_length(btrim(note)) BETWEEN 1 AND 2000))
			AND (request_key IS NULL OR (request_key ~ '^[0-9a-f]{32}$' AND administrator_id IS NOT NULL
				AND action IN ('note', 'preparation', 'shipment', 'tracking', 'delivery')))
		)`)
	return err
}
