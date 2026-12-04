package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addKoalaMediaImport(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE TABLE koala_ftp_settings (
			id bigint PRIMARY KEY CHECK (id = 1),
			revision bigint NOT NULL,
			host varchar(253) NOT NULL,
			port integer NOT NULL CHECK (port BETWEEN 1 AND 65535),
			username varchar(128) NOT NULL,
			password_ciphertext text NOT NULL,
			root_directory varchar(512) NOT NULL,
			tls_mode varchar(20) NOT NULL CHECK (tls_mode IN ('required','implicit','disabled')),
			passive boolean NOT NULL,
			timeout_seconds integer NOT NULL CHECK (timeout_seconds BETWEEN 1 AND 60)
		)`,
		`ALTER TABLE koala_import_requests ADD COLUMN ftp_key varchar(64)`,
		`ALTER TABLE catalog_import_jobs ADD COLUMN imports_media boolean NOT NULL DEFAULT false`,
		`ALTER TABLE catalog_import_items ADD COLUMN source_images jsonb,
			ADD COLUMN media_lease_token varchar(64),
			ADD COLUMN media_lease_until timestamp,
			ADD CHECK (source_images IS NULL OR state = 'pending'),
			ADD CHECK ((media_lease_token IS NULL) = (media_lease_until IS NULL))`,
		`CREATE INDEX catalog_import_items_media ON catalog_import_items (job_id, id) WHERE source_images IS NOT NULL`,
		`CREATE TABLE koala_media_receipts (
			ftp_key varchar(64) NOT NULL,
			brand_id bigint NOT NULL REFERENCES catalog_brands(id) ON DELETE CASCADE,
			source_path varchar(512) NOT NULL,
			media_id bigint NOT NULL REFERENCES media_files(id) ON DELETE CASCADE,
			PRIMARY KEY (ftp_key, brand_id, source_path)
		)`,
		`CREATE INDEX koala_media_receipts_file ON koala_media_receipts (media_id)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
