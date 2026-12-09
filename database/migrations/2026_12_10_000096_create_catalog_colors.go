package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createCatalogColors(ctx context.Context) error {
	if err := schema.Alter(ctx, "catalog_options", func(table *schema.Blueprint) {
		table.String("kind").Length(16).Default("list")
		table.Check("catalog_options_kind", "kind IN ('list', 'color')")
	}); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, "UPDATE catalog_options SET kind = 'color' WHERE lower(name) IN ('colore', 'colori', 'color', 'colour')"); err != nil {
		return err
	}
	// A row without brand is the value's general look; a brand row overrides it for that brand's products.
	if err := schema.Create(ctx, "catalog_brand_colors", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("value_id").References("catalog_option_values", "id").CascadeOnDelete()
		table.ForeignID("brand_id").Nullable().References("catalog_brands", "id").CascadeOnDelete()
		table.String("code").Length(40).Default("")
		table.JSONB("hex_codes").Default("[]")
		table.String("image_key").Length(2048).Nullable()
		table.Boolean("active").Default(true)
		table.Timestamps()
		table.Index("brand_id")
		table.Check("catalog_brand_colors_hex_codes", `jsonb_typeof(hex_codes) = 'array' AND jsonb_array_length(hex_codes) <= 3
			AND NOT jsonb_path_exists(hex_codes, '$[*] ? (!(@ like_regex "^#[0-9a-f]{6}$"))')`)
		table.Check("catalog_brand_colors_look", "jsonb_array_length(hex_codes) > 0 OR image_key IS NOT NULL")
	}); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, "CREATE UNIQUE INDEX catalog_brand_colors_brand_value ON catalog_brand_colors (value_id, brand_id) WHERE brand_id IS NOT NULL"); err != nil {
		return err
	}
	_, err := db.Exec(ctx, "CREATE UNIQUE INDEX catalog_brand_colors_general_value ON catalog_brand_colors (value_id) WHERE brand_id IS NULL")
	return err
}
