package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createHomeBanners(ctx context.Context) error {
	return schema.Create(ctx, "store_home_banners", func(t *schema.Blueprint) {
		t.ID()
		t.String("label").Length(120)
		t.String("alt").Length(250)
		t.String("alt_en").Length(250).Default("")
		t.String("href").Length(2048).Default("")
		t.ForeignID("media_id").References("media_files", "id").RestrictOnDelete()
		t.Boolean("active").Default(false)
		t.Integer("sort_order").Default(0)
		t.BigInteger("revision").Default(0)
		t.Index("media_id")
		t.Index("active", "sort_order", "id")
		t.Check("store_home_banners_sort", "sort_order BETWEEN 0 AND 9999")
	})
}
