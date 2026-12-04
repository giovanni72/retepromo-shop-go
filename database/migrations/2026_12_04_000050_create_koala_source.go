package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createKoalaSource(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE koala_source_settings (
			id bigint PRIMARY KEY CHECK (id = 1),
			revision bigint NOT NULL DEFAULT 0,
			host varchar(253) NOT NULL,
			port integer NOT NULL CHECK (port BETWEEN 1 AND 65535),
			database varchar(64) NOT NULL,
			username varchar(128) NOT NULL,
			password_ciphertext text NOT NULL,
			tls_mode varchar(20) NOT NULL CHECK (tls_mode IN ('verify_identity','required','disabled')),
			language_id bigint NOT NULL CHECK (language_id > 0),
			currency varchar(3) NOT NULL
		)`,
		`ALTER TABLE catalog_import_jobs ADD COLUMN source_pending boolean NOT NULL DEFAULT false,
			ADD COLUMN source_label text NOT NULL DEFAULT '',
			ADD COLUMN tax_class_id bigint,
			ADD COLUMN tax_basis_points integer CHECK (tax_basis_points BETWEEN 0 AND 10000),
			ADD CHECK ((tax_class_id IS NULL) = (tax_basis_points IS NULL))`,
		`CREATE TABLE koala_import_requests (
			job_id bigint PRIMARY KEY REFERENCES catalog_import_jobs(id) ON DELETE CASCADE,
			brand_id bigint NOT NULL CHECK (brand_id > 0),
			target_brand_id bigint NOT NULL CHECK (target_brand_id > 0),
			category_id bigint,
			source_price_mode varchar(20) NOT NULL CHECK (source_price_mode IN ('inclusive','exclusive')),
			language_id bigint NOT NULL CHECK (language_id > 0),
			cursor bigint NOT NULL DEFAULT 0,
			lease_token varchar(64),
			lease_until timestamp
		)`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
