package migrations

import (
	"context"

	"go.laravel.com/db"
)

func essentialPages(ctx context.Context) error {
	_, err := db.Exec(ctx, `
ALTER TABLE store_identity
 ADD COLUMN vat_number varchar(32) NOT NULL DEFAULT '',
 ADD COLUMN require_information boolean NOT NULL DEFAULT false;
CREATE TABLE information_templates (
 kind text NOT NULL CHECK (kind IN ('terms','privacy','cookies','shipping','returns')),
 version bigint NOT NULL CHECK (version > 1),
 body text NOT NULL,
 body_en text NOT NULL,
 actor bigint NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(kind,version)
);
ALTER TABLE store_pages
 ADD COLUMN template_kind text NOT NULL DEFAULT '',
 ADD COLUMN template_version bigint NOT NULL DEFAULT 0;
CREATE TABLE store_page_roles (
 kind text PRIMARY KEY CHECK (kind IN ('terms','privacy','cookies','shipping','returns')),
 page_id bigint NOT NULL REFERENCES store_pages(id) ON DELETE RESTRICT,
 revision bigint NOT NULL DEFAULT 1
);
CREATE INDEX store_page_roles_page ON store_page_roles(page_id);
CREATE TRIGGER operation_event AFTER INSERT OR UPDATE OR DELETE ON store_page_roles
 FOR EACH ROW EXECUTE FUNCTION record_operation_event('pages','kind');
CREATE TRIGGER operation_event AFTER INSERT ON information_templates
 FOR EACH ROW EXECUTE FUNCTION record_operation_event('pages','kind');
CREATE TABLE shop_order_terms (
 order_id bigint PRIMARY KEY REFERENCES shop_orders(id) ON DELETE CASCADE,
 page_id bigint NOT NULL,
 revision bigint NOT NULL,
 locale text NOT NULL,
 title text NOT NULL,
 body text NOT NULL,
 rich boolean NOT NULL,
 digest text NOT NULL,
 accepted_at timestamptz NOT NULL
);`)
	return err
}
