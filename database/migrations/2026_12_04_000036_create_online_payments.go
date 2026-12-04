package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createOnlinePayments(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_checkout_methods", func(t *schema.Blueprint) {
		t.String("provider_id").Length(40).Nullable().Unique()
	}); err != nil {
		return err
	}
	for _, statement := range []string{
		`ALTER TABLE shop_checkout_methods DROP CONSTRAINT shop_checkout_methods_kind,
			ADD CONSTRAINT shop_checkout_methods_kind CHECK (kind IN ('courier','pickup','bank_transfer','cash_on_delivery','online_checkout')),
			DROP CONSTRAINT shop_method_initial_status_uses_payment,
			ADD CONSTRAINT shop_method_initial_status_uses_payment CHECK (initial_status_id IS NULL OR kind IN ('bank_transfer','cash_on_delivery','online_checkout')),
			ADD CONSTRAINT shop_checkout_provider_kind CHECK ((provider_id IS NOT NULL) = (kind = 'online_checkout'))`,
		`INSERT INTO shop_checkout_methods (name,kind,provider_id,fee_kind,sort_order) VALUES ('Carta con Stripe','online_checkout','stripe','fixed',50)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	if err := schema.Create(ctx, "shop_payment_attempts", func(t *schema.Blueprint) {
		t.ID()
		t.ForeignID("order_id").References("shop_orders", "id").RestrictOnDelete()
		t.String("provider_id").Length(40)
		t.String("provider_scope").Length(120)
		t.String("reference").Length(80).Unique()
		t.String("session_id").Length(180).Nullable()
		t.String("intent_id").Length(180).Nullable()
		t.Text("hosted_url").Default("")
		t.Text("return_url")
		t.String("label").Length(120)
		t.String("currency").Length(3)
		t.BigInteger("amount_cents")
		t.String("state").Length(12).Default("creating")
		t.String("lease_token").Length(40).Nullable()
		t.Timestamp("lease_until").Nullable()
		t.Timestamp("next_check_at").Nullable()
		t.Timestamp("expires_at")
		t.Timestamp("created_at")
		t.Integer("failures").Default(0)
		t.String("issue").Length(64).Default("")
		t.Check("shop_online_payment_state", "state IN ('creating','open','processing','paid','expired','review')")
		t.Check("shop_online_payment_amount", "amount_cents>0")
		t.Check("shop_online_payment_lease", "(lease_token IS NULL) = (lease_until IS NULL)")
		t.Unique("order_id")
		t.Unique("provider_id", "provider_scope", "session_id")
		t.Unique("provider_id", "provider_scope", "intent_id")
		t.Index("next_check_at", "id")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "shop_payment_events", func(t *schema.Blueprint) {
		t.ID()
		t.ForeignID("attempt_id").References("shop_payment_attempts", "id").RestrictOnDelete()
		t.String("provider_id").Length(40)
		t.String("provider_scope").Length(120)
		t.String("event_id").Length(180)
		t.Timestamp("created_at")
		t.Unique("provider_id", "provider_scope", "event_id")
	})
}
