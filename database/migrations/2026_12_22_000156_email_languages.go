package migrations

import (
	"context"
	"go.laravel.com/db"
)

func emailLanguages(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE shop_checkout_settings DROP CONSTRAINT shop_checkout_settings_notification_locale_check,
 ALTER COLUMN notification_locale TYPE varchar(5),
 ADD CHECK(notification_locale ~ '^[a-z]{2}(-[a-z]{2})?$')`)
	return err
}
