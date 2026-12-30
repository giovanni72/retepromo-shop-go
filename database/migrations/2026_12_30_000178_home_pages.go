package migrations

import (
	"context"

	"go.laravel.com/db"
)

func homePages(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE store_home_editor (
 id integer PRIMARY KEY CHECK(id=1), revision bigint NOT NULL DEFAULT 0
 );
 INSERT INTO store_home_editor(id) VALUES(1);
 CREATE TABLE store_home_versions (
 revision bigint PRIMARY KEY, name varchar(100) NOT NULL,
 mode text NOT NULL CHECK(mode IN ('draft','published','scheduled','standard','template')),
 starts_at bigint NOT NULL DEFAULT 0, ends_at bigint NOT NULL DEFAULT 0,
 sections jsonb NOT NULL CHECK(jsonb_typeof(sections)='array'),
 created_at timestamptz NOT NULL,
 CHECK (CASE WHEN mode='scheduled' THEN starts_at>0 AND ends_at>starts_at ELSE starts_at=0 AND ends_at=0 END)
 );
 CREATE INDEX home_version_mode ON store_home_versions(mode,revision DESC);
 CREATE TABLE store_home_media (
 revision bigint NOT NULL REFERENCES store_home_versions ON DELETE CASCADE,
 media_id bigint NOT NULL REFERENCES media_files(id),
 position int NOT NULL, visible boolean NOT NULL, starts_at bigint NOT NULL, ends_at bigint NOT NULL,
 PRIMARY KEY (revision,position,media_id)
 );
 CREATE INDEX home_media_usage ON store_home_media(media_id,revision);
 CREATE TRIGGER operation_event AFTER INSERT OR DELETE ON store_home_versions
 FOR EACH ROW EXECUTE FUNCTION record_operation_event('pages','revision');`)
	return err
}
