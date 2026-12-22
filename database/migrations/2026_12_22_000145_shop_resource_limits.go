package migrations

import (
	"context"

	"go.laravel.com/db"
)

func shopResourceLimits(ctx context.Context) error {
	_, err := db.Exec(ctx, `
CREATE TABLE shop_resource_limits (
 resource text PRIMARY KEY CHECK(resource IN ('products','admins')),
 version bigint NOT NULL,
 used bigint NOT NULL CHECK(used>=0),
 capacity bigint CHECK(capacity>0),
 blocking boolean NOT NULL,
 warning_percent integer NOT NULL CHECK(warning_percent BETWEEN 0 AND 100)
);

CREATE FUNCTION track_shop_resource() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 delta integer := 0;
 quota shop_resource_limits%ROWTYPE;
BEGIN
 IF TG_OP='TRUNCATE' THEN
   UPDATE shop_resource_limits SET used=0 WHERE resource=TG_ARGV[0];
   RETURN NULL;
 END IF;
 IF TG_OP<>'INSERT' THEN
   IF TG_ARGV[0]='products' THEN delta:=-1;
   ELSIF OLD.is_admin AND OLD.admin_active THEN delta:=-1;
   END IF;
 END IF;
 IF TG_OP<>'DELETE' THEN
   IF TG_ARGV[0]='products' THEN delta:=delta+1;
   ELSIF NEW.is_admin AND NEW.admin_active THEN delta:=delta+1;
   END IF;
 END IF;
 IF delta=0 THEN RETURN NULL; END IF;
 UPDATE shop_resource_limits SET used=used+delta WHERE resource=TG_ARGV[0] RETURNING * INTO quota;
 IF FOUND AND delta>0 AND quota.blocking AND quota.used>quota.capacity THEN
   RAISE EXCEPTION 'Limite del piano raggiunto' USING ERRCODE='23514',CONSTRAINT='shop_limit_'||TG_ARGV[0];
 END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER quota_products AFTER INSERT OR DELETE ON catalog_products
 FOR EACH ROW EXECUTE FUNCTION track_shop_resource('products');
CREATE TRIGGER quota_admins AFTER INSERT OR DELETE OR UPDATE OF is_admin,admin_active ON users
 FOR EACH ROW EXECUTE FUNCTION track_shop_resource('admins');
CREATE TRIGGER reset_quota_products AFTER TRUNCATE ON catalog_products
 FOR EACH STATEMENT EXECUTE FUNCTION track_shop_resource('products');
CREATE TRIGGER reset_quota_admins AFTER TRUNCATE ON users
 FOR EACH STATEMENT EXECUTE FUNCTION track_shop_resource('admins');`)
	return err
}
