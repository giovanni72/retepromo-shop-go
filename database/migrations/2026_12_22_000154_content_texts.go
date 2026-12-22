package migrations

import (
	"context"
	"go.laravel.com/db"
)

func contentTexts(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE store_identity ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');
ALTER TABLE store_pages ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');
ALTER TABLE store_home_banners ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');
ALTER TABLE store_popups ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_text)='object');
ALTER TABLE store_page_media DROP CONSTRAINT store_page_media_locale,ALTER COLUMN locale TYPE varchar(12),ADD CONSTRAINT store_page_media_locale CHECK(locale ~ '^[a-z]{2}(-[a-z]{2})?$');`)
	return err
}
