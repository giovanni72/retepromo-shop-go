package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSeparateAuthStores(ctx context.Context) error {
	// The initial framework migrations create the configured tables of whichever
	// app runs them. Ensure both sets exist regardless of which app ran first.
	for _, name := range []string{"sessions", "shop_sessions"} {
		if err := createIfMissing(ctx, name, func(table *schema.Blueprint) {
			table.String("id").Primary()
			table.BigInteger("user_id").Nullable().Index()
			table.String("ip_address").Length(45).Nullable()
			table.Text("user_agent").Nullable()
			table.LongText("payload")
			table.Timestamp("last_activity").Index()
		}); err != nil {
			return err
		}
	}
	for _, name := range []string{"cache", "shop_cache"} {
		if err := createIfMissing(ctx, name, func(table *schema.Blueprint) {
			table.String("key").Primary()
			table.MediumText("value")
			table.Timestamp("expiration").Index()
		}); err != nil {
			return err
		}
	}
	for _, name := range []string{"cache_locks", "shop_cache_locks"} {
		if err := createIfMissing(ctx, name, func(table *schema.Blueprint) {
			table.String("key").Primary()
			table.String("owner")
			table.Timestamp("expiration").Index()
		}); err != nil {
			return err
		}
	}
	return nil
}

func createIfMissing(ctx context.Context, name string, build func(*schema.Blueprint)) error {
	exists, err := schema.HasTable(ctx, name)
	if err != nil || exists {
		return err
	}
	return schema.Create(ctx, name, build)
}
