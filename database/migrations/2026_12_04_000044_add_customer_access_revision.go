package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addCustomerAccessRevision(ctx context.Context) error {
	return schema.Alter(ctx, "customers", func(t *schema.Blueprint) {
		t.BigInteger("access_version").Default(0)
		t.BigInteger("billing_revision_floor").Default(0)
	})
}
