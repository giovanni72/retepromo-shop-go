package migrations

import (
	"context"

	"go.laravel.com/db"
)

func trackKoalaMediaWork(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE TABLE koala_import_media (
			item_id bigint PRIMARY KEY REFERENCES catalog_import_items(id) ON DELETE CASCADE,
			job_id bigint NOT NULL REFERENCES catalog_import_jobs(id) ON DELETE CASCADE,
			paths jsonb NOT NULL,
			state varchar(12) NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','completed','warning','failed')),
			problem text NOT NULL DEFAULT '',
			attempts integer NOT NULL DEFAULT 0,
			available_at timestamp NOT NULL,
			lease_token varchar(64),
			lease_until timestamp,
			CHECK ((lease_token IS NULL) = (lease_until IS NULL))
		)`,
		`CREATE INDEX koala_import_media_job ON koala_import_media (job_id, item_id)`,
		`CREATE INDEX koala_import_media_ready ON koala_import_media (available_at, item_id) WHERE state = 'pending'`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
