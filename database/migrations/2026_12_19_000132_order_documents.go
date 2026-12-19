package migrations

import (
	"context"
	"go.laravel.com/db"
)

func orderDocuments(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE shop_order_documents(
 id bigserial PRIMARY KEY,
 order_id bigint NOT NULL REFERENCES shop_orders ON DELETE CASCADE,
 revision bigint NOT NULL,
 kind text NOT NULL CHECK(kind IN ('invoice','delivery','other')),
 filename text NOT NULL,
 shared boolean NOT NULL DEFAULT false,
 author text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
 content bytea NOT NULL CHECK(octet_length(content) BETWEEN 1 AND 10485760)
 )`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "CREATE INDEX order_documents_revision ON shop_order_documents(order_id,revision)")
	return err
}
