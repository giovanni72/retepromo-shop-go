package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createStorePageMedia(ctx context.Context) error {
	return schema.Create(ctx, "store_page_media", func(t *schema.Blueprint) {
		t.ForeignID("page_id").References("store_pages", "id").CascadeOnDelete()
		t.ForeignID("media_id").References("media_files", "id").RestrictOnDelete()
		t.String("locale").Length(2)
		t.Check("store_page_media_locale", "locale IN ('it', 'en')")
		t.Primary("page_id", "locale", "media_id")
		t.Index("media_id")
	})
}
