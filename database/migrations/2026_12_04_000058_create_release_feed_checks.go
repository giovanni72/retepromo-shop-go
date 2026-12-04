package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createReleaseFeedChecks(ctx context.Context) error {
	return schema.Create(ctx, "application_release_feed_checks", func(table *schema.Blueprint) {
		table.String("source_key").Length(64).Primary()
		table.BigInteger("sequence")
		table.String("digest").Length(64)
		table.Text("feed")
		table.Timestamp("checked_at")
		table.Check("application_release_feed_positive_sequence", "sequence > 0")
	})
}
