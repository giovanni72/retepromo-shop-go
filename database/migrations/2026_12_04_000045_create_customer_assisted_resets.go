package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCustomerAssistedResets(ctx context.Context) error {
	return schema.Create(ctx, "customer_assisted_resets", func(t *schema.Blueprint) {
		t.ForeignID("customer_id").Primary()
		t.Foreign("customer_id").References("customers", "id").CascadeOnDelete()
		t.String("digest").Length(64).Unique()
		t.BigInteger("access_version")
		t.Timestamp("expires_at")
	})
}
