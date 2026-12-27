package migrations

import (
	"context"

	"go.laravel.com/db"
)

func remoVision(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE admin_remo_vision (
 product_id bigint NOT NULL REFERENCES catalog_products(id) ON DELETE CASCADE,
 feature text NOT NULL,
 fingerprint text NOT NULL,
 verdict text NOT NULL CHECK(verdict IN ('yes','no')),
 evidence text NOT NULL,
 observed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(product_id,feature)
 )`)
	return err
}
