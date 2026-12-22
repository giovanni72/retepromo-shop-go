package migrations

import (
	"context"
	"go.laravel.com/db"
)

func dynamicLanguages(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE store_identity
 ADD COLUMN language_order text NOT NULL DEFAULT '',
 ADD COLUMN published_languages text NOT NULL DEFAULT '',
 DROP CONSTRAINT store_identity_primary_locale_enabled,
 ADD CONSTRAINT store_identity_primary_locale_enabled CHECK (
 (primary_locale='it' AND italian_enabled) OR (primary_locale='en' AND english_enabled)
 OR (primary_locale NOT IN ('it','en') AND primary_locale=ANY(string_to_array(language_order,','))));
 UPDATE store_identity SET language_order=concat_ws(',',CASE WHEN italian_enabled THEN 'it' END,CASE WHEN english_enabled THEN 'en' END);`)
	return err
}
