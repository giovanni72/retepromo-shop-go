package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addResponsiveMedia(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE media_files ADD COLUMN responsive_format varchar(4) NOT NULL DEFAULT ''
		CHECK (responsive_format IN ('', 'jpeg', 'png'))`)
	return err
}
