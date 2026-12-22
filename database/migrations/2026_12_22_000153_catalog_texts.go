package migrations

import (
	"context"
	"go.laravel.com/db"
)

func catalogTexts(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE catalog_brands ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');
ALTER TABLE catalog_categories ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');
ALTER TABLE catalog_options ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');
ALTER TABLE catalog_option_values ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');
ALTER TABLE catalog_attributes ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');
ALTER TABLE catalog_attribute_groups ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');
ALTER TABLE catalog_product_attributes ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');`)
	return err
}
