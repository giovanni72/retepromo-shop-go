package migrations

import (
	"context"
	"go.laravel.com/db"
)

func seoLocales(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE store_seo DROP CONSTRAINT store_seo_locale_check, ADD CHECK(locale ~ '^[a-z]{2}(-[a-z]{2})?$'), ADD COLUMN exclude_missing boolean NOT NULL DEFAULT false, ADD COLUMN local_slug text NOT NULL DEFAULT '';
CREATE TABLE product_local_slugs(slug text PRIMARY KEY,product_id bigint NOT NULL REFERENCES catalog_products ON DELETE CASCADE);
CREATE FUNCTION guard_product_slug() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('slug:'||NEW.slug,0));
 IF TG_TABLE_NAME='catalog_products' THEN
  IF EXISTS(SELECT FROM product_local_slugs WHERE slug=NEW.slug) THEN RAISE unique_violation USING MESSAGE='reserved slug'; END IF;
 ELSE
  IF EXISTS(SELECT FROM catalog_products WHERE slug=NEW.slug) OR EXISTS(SELECT FROM store_slug_history WHERE kind='products' AND slug=NEW.slug) THEN RAISE unique_violation USING MESSAGE='reserved slug'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER reserve_slug BEFORE INSERT OR UPDATE OF slug ON catalog_products FOR EACH ROW EXECUTE FUNCTION guard_product_slug();
CREATE TRIGGER reserve_slug BEFORE INSERT ON product_local_slugs FOR EACH ROW EXECUTE FUNCTION guard_product_slug();`)
	return err
}
