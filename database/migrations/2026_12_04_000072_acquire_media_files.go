package migrations

import (
	"context"

	"go.laravel.com/db"
)

func acquireMediaFiles(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE media_files ALTER COLUMN content_type TYPE varchar(100)`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `CREATE TABLE media_acquired_sources (
		receipt_key varchar(64) PRIMARY KEY,
		source_path text NOT NULL,
		sha256 varchar(64) NOT NULL,
		media_id bigint REFERENCES media_files(id) ON DELETE SET NULL
	)`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE INDEX media_acquired_sources_media_id ON media_acquired_sources (media_id) WHERE media_id IS NOT NULL`)
	return err
}
