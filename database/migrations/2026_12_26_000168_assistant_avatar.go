package migrations

import (
	"context"

	"go.laravel.com/db"
)

func assistantAvatar(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE store_identity ADD COLUMN assistant_avatar text NOT NULL DEFAULT 'remo'
 CHECK (assistant_avatar IN ('remo','mia','zeta','lumo')),
 ADD COLUMN assistant_name varchar(24) NOT NULL DEFAULT ''`)
	return err
}
