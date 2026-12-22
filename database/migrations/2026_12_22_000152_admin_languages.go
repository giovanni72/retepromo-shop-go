package migrations

import (
	"context"
	"go.laravel.com/db"
)

func adminLanguages(ctx context.Context) error {
	_, err := db.Exec(ctx, `DO $profile$
DECLARE saved text;
BEGIN
 SELECT pg_get_triggerdef(oid) INTO STRICT saved FROM pg_trigger WHERE tgrelid='users'::regclass AND tgname='operation_event_update';
 DROP TRIGGER operation_event_update ON users;
 ALTER TABLE users DROP CONSTRAINT users_admin_locale_valid, ALTER COLUMN admin_locale TYPE varchar(12),
 ADD CONSTRAINT users_admin_locale_valid CHECK(admin_locale ~ '^[a-z]{2}(-[a-z]{2})?$');
 EXECUTE saved;
END; $profile$`)
	return err
}
