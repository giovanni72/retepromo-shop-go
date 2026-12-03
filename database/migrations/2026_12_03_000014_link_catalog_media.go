package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func linkCatalogMedia(ctx context.Context) error {
	for _, name := range []string{"catalog_products", "catalog_product_images", "catalog_variants"} {
		if err := schema.Alter(ctx, name, func(table *schema.Blueprint) {
			table.ForeignID("media_id").Nullable().References("media_files", "id").RestrictOnDelete()
			table.Index("media_id")
			if name == "catalog_product_images" {
				table.String("image_key").Length(2048).Nullable().Change()
				table.Check("catalog_product_images_source", "num_nonnulls(image_key, media_id) = 1")
			} else {
				table.Check(name+"_image_source", "num_nonnulls(image_key, media_id) <= 1")
			}
		}); err != nil {
			return err
		}
	}
	return nil
}
