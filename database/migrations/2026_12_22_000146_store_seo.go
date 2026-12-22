package migrations

import (
	"context"
	"go.laravel.com/db"
)

func storeSEO(ctx context.Context) error {
	_, err := db.Exec(ctx, `
CREATE TABLE store_seo (
 kind text NOT NULL CHECK(kind IN ('products','catalog','brands')),
 locale text NOT NULL CHECK(locale IN ('it','en')),
 target bigint NOT NULL DEFAULT 0,
 title varchar(120) NOT NULL DEFAULT '',
 description varchar(320) NOT NULL DEFAULT '',
 revision bigint NOT NULL DEFAULT 1,
 PRIMARY KEY(kind,locale,target)
);
CREATE TABLE store_slug_history (
 kind text NOT NULL, slug text NOT NULL, target bigint NOT NULL,
 PRIMARY KEY(kind,slug)
);
CREATE INDEX store_slug_target ON store_slug_history(kind,target);
CREATE FUNCTION track_store_slug() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
   DELETE FROM store_slug_history WHERE kind=TG_ARGV[0] AND target=OLD.id;
   DELETE FROM store_seo WHERE kind=TG_ARGV[0] AND target=OLD.id;
   RETURN OLD;
 END IF;
 IF TG_OP='UPDATE' AND NEW.slug=OLD.slug THEN RETURN NEW; END IF;
 DELETE FROM store_slug_history WHERE kind=TG_ARGV[0] AND slug=NEW.slug;
 IF TG_OP='UPDATE' THEN
   INSERT INTO store_slug_history(kind,slug,target) VALUES(TG_ARGV[0],OLD.slug,OLD.id)
   ON CONFLICT(kind,slug) DO UPDATE SET target=excluded.target;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER product_slug AFTER INSERT OR UPDATE OF slug OR DELETE ON catalog_products FOR EACH ROW EXECUTE FUNCTION track_store_slug('products');
CREATE TRIGGER category_slug AFTER INSERT OR UPDATE OF slug OR DELETE ON catalog_categories FOR EACH ROW EXECUTE FUNCTION track_store_slug('catalog');
CREATE TRIGGER brand_slug AFTER INSERT OR UPDATE OF slug OR DELETE ON catalog_brands FOR EACH ROW EXECUTE FUNCTION track_store_slug('brands');`)
	return err
}
