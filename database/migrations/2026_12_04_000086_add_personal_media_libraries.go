package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addPersonalMediaLibraries(ctx context.Context) error {
	if err := schema.Alter(ctx, "media_folders", func(t *schema.Blueprint) {
		t.ForeignID("owner_id").Nullable().References("users", "id").RestrictOnDelete()
		t.Index("owner_id", "parent_id")
	}); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "media_maintenance_runs", func(t *schema.Blueprint) {
		t.ForeignID("owner_id").Nullable().References("users", "id").RestrictOnDelete()
		t.Index("owner_id", "id")
		t.Check("media_maintenance_personal_purge", "owner_id IS NULL OR kind = 'purge'")
	}); err != nil {
		return err
	}
	for _, statement := range []string{
		`CREATE UNIQUE INDEX media_personal_root ON media_folders(owner_id) WHERE owner_id IS NOT NULL AND parent_id IS NULL`,
		`DROP INDEX media_maintenance_one_active`,
		`CREATE UNIQUE INDEX media_maintenance_one_active ON media_maintenance_runs (coalesce(owner_id, 0))
			WHERE state IN ('queued','running')`,
		`CREATE FUNCTION enforce_media_folder_owner() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF TG_OP = 'UPDATE' THEN
				IF NEW.owner_id IS DISTINCT FROM OLD.owner_id
					OR (OLD.parent_id IS NULL AND NEW.parent_id IS NOT NULL) THEN
					RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'media folder ownership is immutable';
				END IF;
			END IF;
			IF NEW.parent_id IS NOT NULL AND NEW.owner_id IS DISTINCT FROM
				(SELECT owner_id FROM media_folders WHERE id = NEW.parent_id) THEN
				RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'media folders must use the same library';
			END IF;
			RETURN NEW;
		END; $$`,
		`CREATE TRIGGER enforce_media_folder_owner BEFORE INSERT OR UPDATE OF parent_id, owner_id ON media_folders
			FOR EACH ROW EXECUTE FUNCTION enforce_media_folder_owner()`,
		`CREATE FUNCTION enforce_media_file_owner() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF (SELECT owner_id FROM media_folders WHERE id = OLD.folder_id)
				IS DISTINCT FROM (SELECT owner_id FROM media_folders WHERE id = NEW.folder_id) THEN
				RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'media files must stay in their library';
			END IF;
			RETURN NEW;
		END; $$`,
		`CREATE TRIGGER enforce_media_file_owner BEFORE UPDATE OF folder_id ON media_files
			FOR EACH ROW EXECUTE FUNCTION enforce_media_file_owner()`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
