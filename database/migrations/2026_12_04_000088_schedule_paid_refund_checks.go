package migrations

import (
	"context"

	"go.laravel.com/db"
)

func schedulePaidRefundChecks(ctx context.Context) error {
	for _, statement := range []string{
		`DROP TRIGGER operation_event ON shop_payment_attempts`,
		`CREATE TRIGGER operation_event AFTER INSERT OR DELETE ON shop_payment_attempts
			FOR EACH ROW EXECUTE FUNCTION record_operation_event('orders', 'order_id')`,
		`CREATE TRIGGER record_payment_attempt_update AFTER UPDATE ON shop_payment_attempts FOR EACH ROW
			WHEN (OLD.state <> 'paid' OR NEW.state <> 'paid' OR
				(to_jsonb(OLD) - ARRAY['next_check_at', 'lease_token', 'lease_until', 'failures'])
				IS DISTINCT FROM (to_jsonb(NEW) - ARRAY['next_check_at', 'lease_token', 'lease_until', 'failures']))
			EXECUTE FUNCTION record_operation_event('orders', 'order_id')`,
		`UPDATE shop_payment_attempts AS a
			SET next_check_at = GREATEST(CURRENT_TIMESTAMP, COALESCE(o.paid_at, a.created_at) + INTERVAL '24 hours')
			FROM shop_orders AS o
			WHERE o.id = a.order_id AND o.payment_status = 'paid' AND a.state = 'paid'
			AND a.intent_id IS NOT NULL AND a.next_check_at IS NULL`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
