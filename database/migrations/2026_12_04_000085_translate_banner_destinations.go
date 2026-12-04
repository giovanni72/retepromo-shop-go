package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func translateBannerDestinations(ctx context.Context) error {
	return schema.Alter(ctx, "store_home_banners", func(t *schema.Blueprint) {
		t.String("href_en").Length(2048).Default("")
	})
}
