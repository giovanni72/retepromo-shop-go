package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addKoalaTaxonomyImport(ctx context.Context) error {
	for _, statement := range []string{
		`ALTER TABLE catalog_import_jobs ADD COLUMN kind varchar(12) NOT NULL DEFAULT 'products'
			CHECK (kind IN ('products','categories','brands'))`,
		`ALTER TABLE catalog_import_items ADD COLUMN category_id bigint REFERENCES catalog_categories(id) ON DELETE SET NULL,
			ADD COLUMN brand_id bigint REFERENCES catalog_brands(id) ON DELETE SET NULL,
			ADD CHECK (num_nonnulls(product_id,category_id,brand_id) <= 1)`,
		`CREATE TABLE koala_taxonomy_imports (
			job_id bigint PRIMARY KEY REFERENCES catalog_import_jobs(id) ON DELETE CASCADE,
			language_id bigint NOT NULL,
			ftp_key varchar(64),
			lease_token varchar(64),
			lease_until timestamp,
			CHECK ((lease_token IS NULL) = (lease_until IS NULL))
		)`,
		`CREATE TABLE koala_category_receipts (
			source varchar(64) NOT NULL,
			source_id bigint NOT NULL,
			category_id bigint NOT NULL REFERENCES catalog_categories(id) ON DELETE CASCADE,
			PRIMARY KEY (source,source_id)
		)`,
		`CREATE TABLE koala_brand_receipts (
			source varchar(64) NOT NULL,
			source_id bigint NOT NULL,
			brand_id bigint NOT NULL REFERENCES catalog_brands(id) ON DELETE CASCADE,
			PRIMARY KEY (source,source_id)
		)`,
		`CREATE INDEX koala_category_receipts_category ON koala_category_receipts(category_id)`,
		`CREATE INDEX koala_brand_receipts_brand ON koala_brand_receipts(brand_id)`,
		`CREATE TABLE catalog_categories_translations (
			entity_id bigint NOT NULL REFERENCES catalog_categories(id) ON DELETE CASCADE,
			locale varchar(2) NOT NULL CHECK (locale = 'en'),
			name varchar(120) NOT NULL,
			description text NOT NULL DEFAULT '',
			PRIMARY KEY (entity_id,locale)
		)`,
		`CREATE TABLE catalog_brands_translations (
			entity_id bigint NOT NULL REFERENCES catalog_brands(id) ON DELETE CASCADE,
			locale varchar(2) NOT NULL CHECK (locale = 'en'),
			name varchar(120) NOT NULL,
			description text NOT NULL DEFAULT '',
			PRIMARY KEY (entity_id,locale)
		)`,
		`ALTER TABLE catalog_brands ADD COLUMN logo_media_id bigint REFERENCES media_files(id) ON DELETE RESTRICT,
			ADD CHECK (num_nonnulls(logo_key,logo_media_id) <= 1)`,
		`CREATE INDEX catalog_brands_logo_media_id ON catalog_brands(logo_media_id)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
