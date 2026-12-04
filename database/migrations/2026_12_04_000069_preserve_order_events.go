package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func preserveOrderEvents(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_order_events", func(table *schema.Blueprint) {
		table.BigInteger("administrator_id").Nullable()
		table.Text("administrator_name").Default("")
		table.JSONB("fulfillment_tracking").Nullable()
		table.String("request_key").Length(32).Nullable()
		table.Index("order_id", "id")
		table.Unique("order_id", "request_key")
		table.Check("shop_order_events_note", `(action = 'note') = (request_key IS NOT NULL)
			AND (action <> 'note' OR (char_length(btrim(note)) BETWEEN 1 AND 2000
				AND request_key ~ '^[0-9a-f]{32}$' AND administrator_id IS NOT NULL))`)
	}); err != nil {
		return err
	}
	// The administrator foreign key can still be cleared when an account is deleted.
	_, err := db.Exec(ctx, `CREATE TRIGGER order_events_immutable
		BEFORE UPDATE OF id, order_id, action, sequence, note, administrator_id, administrator_name, fulfillment_tracking, request_key, created_at
		OR DELETE OR TRUNCATE ON shop_order_events
		FOR EACH STATEMENT EXECUTE FUNCTION protect_operation_events()`)
	return err
}
