package migrations

import (
	"context"

	"go.laravel.com/db"
)

// Swatches can show a texture from the media library, for camouflage or prints a hex code cannot draw.
func addSwatchMedia(ctx context.Context) error {
	for _, statement := range []string{
		`ALTER TABLE catalog_brand_colors ADD COLUMN media_id bigint REFERENCES media_files (id) ON DELETE RESTRICT`,
		`CREATE INDEX catalog_brand_colors_media ON catalog_brand_colors (media_id) WHERE media_id IS NOT NULL`,
		`ALTER TABLE catalog_brand_colors DROP CONSTRAINT catalog_brand_colors_look`,
		`ALTER TABLE catalog_brand_colors ADD CONSTRAINT catalog_brand_colors_look
			CHECK (jsonb_array_length(hex_codes) > 0 OR image_key IS NOT NULL OR media_id IS NOT NULL)`,
		`ALTER TABLE catalog_brand_colors ADD CONSTRAINT catalog_brand_colors_image_source CHECK (num_nonnulls(image_key, media_id) <= 1)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
