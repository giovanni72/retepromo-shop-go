package migrations

import (
	"context"

	"go.laravel.com/db"
)

func draftArtwork(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE draft_artworks (
 draft_id bigint NOT NULL REFERENCES shop_order_drafts ON DELETE CASCADE,
 configuration_id varchar(64) NOT NULL, combination_id bigint NOT NULL,
 label text NOT NULL, filename text NOT NULL, content bytea NOT NULL,
 PRIMARY KEY(draft_id, configuration_id, combination_id))`)
	return err
}
