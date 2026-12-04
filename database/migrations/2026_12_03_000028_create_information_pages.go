package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createInformationPages(ctx context.Context) error {
	if err := schema.Create(ctx, "store_pages", func(t *schema.Blueprint) {
		t.ID()
		t.String("slug").Length(160).Unique()
		t.String("name").Length(120)
		t.Text("body").Default("")
		t.Boolean("rich").Default(false)
		t.String("seo_title").Length(120).Default("")
		t.String("seo_description").Length(320).Default("")
		t.String("name_en").Length(120).Default("")
		t.Text("body_en").Default("")
		t.Boolean("rich_en").Default(false)
		t.String("seo_title_en").Length(120).Default("")
		t.String("seo_description_en").Length(320).Default("")
		t.Boolean("published").Default(false)
		t.Boolean("header_menu").Default(false)
		t.Boolean("footer_menu").Default(false)
		t.Integer("sort_order").Default(0)
		t.BigInteger("revision").Default(0)
		t.Timestamps()
		t.Index("published", "sort_order", "id")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "store_page_slugs", func(t *schema.Blueprint) {
		t.String("slug").Length(160).Primary()
		t.ForeignID("page_id").References("store_pages", "id").CascadeOnDelete()
		t.Index("page_id")
	})
}
