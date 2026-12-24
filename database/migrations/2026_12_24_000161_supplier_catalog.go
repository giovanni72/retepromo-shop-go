package migrations

import (
	"context"
	"go.laravel.com/db"
)

func supplierCatalog(ctx context.Context) error {
	_, err := db.Exec(ctx, `
 CREATE TABLE suppliers (
 id text PRIMARY KEY, name text NOT NULL, active boolean NOT NULL DEFAULT true,
 settings jsonb NOT NULL DEFAULT '{}', catalog_secret text NOT NULL DEFAULT '',stock_secret text NOT NULL DEFAULT '',
 updated_at timestamptz NOT NULL DEFAULT now()
 );
 CREATE TABLE supplier_brands (
 supplier text NOT NULL REFERENCES suppliers(id), code text NOT NULL, name text NOT NULL,
 brand_id bigint REFERENCES catalog_brands(id) ON DELETE SET NULL, category_id bigint REFERENCES catalog_categories(id) ON DELETE SET NULL,
 excluded boolean NOT NULL DEFAULT false, rules jsonb NOT NULL DEFAULT '[]', PRIMARY KEY(supplier,code)
 );
 CREATE TABLE supplier_runs (
 id bigserial PRIMARY KEY, supplier text NOT NULL REFERENCES suppliers(id),
 operation text NOT NULL, actor bigint NOT NULL, state text NOT NULL,
 options jsonb NOT NULL DEFAULT '{}',cursor integer NOT NULL DEFAULT 0,total integer NOT NULL DEFAULT 0,
 message text NOT NULL DEFAULT '',automatic boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
 );
 CREATE INDEX supplier_run_state ON supplier_runs(state,id);
 CREATE TABLE supplier_snapshots (
 run_id bigint REFERENCES supplier_runs(id) ON DELETE CASCADE,
 part text NOT NULL, content bytea NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(run_id,part)
 );
 CREATE TABLE supplier_products (
 id bigserial PRIMARY KEY,supplier text NOT NULL,brand text NOT NULL,model text NOT NULL,name text NOT NULL,
 data jsonb NOT NULL,run_id bigint NOT NULL REFERENCES supplier_runs(id),excluded boolean NOT NULL DEFAULT false,
 missing boolean NOT NULL DEFAULT false,problem text NOT NULL DEFAULT '',updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(supplier,model),FOREIGN KEY(supplier,brand) REFERENCES supplier_brands(supplier,code)
 );
 CREATE INDEX supplier_by_brand ON supplier_products(supplier,brand,id);
 CREATE TABLE supplier_links (
 item_id bigint PRIMARY KEY REFERENCES supplier_products(id) ON DELETE CASCADE,
 product_id bigint NOT NULL REFERENCES catalog_products(id) ON DELETE CASCADE,
 baseline jsonb NOT NULL,protected jsonb NOT NULL DEFAULT '[]',variant_ids jsonb NOT NULL DEFAULT '{}',
 primary_source boolean NOT NULL DEFAULT true
 );
 CREATE UNIQUE INDEX supplier_primary ON supplier_links(product_id) WHERE primary_source;
 CREATE TABLE supplier_values (
 supplier text NOT NULL REFERENCES suppliers(id),sku text NOT NULL,net bigint CHECK(net>0),stock integer CHECK(stock>=0),
 stock_run bigint REFERENCES supplier_runs(id),price_run bigint REFERENCES supplier_runs(id),PRIMARY KEY(supplier,sku)
 );
 CREATE TABLE supplier_changes (
 run_id bigint NOT NULL REFERENCES supplier_runs(id),item_id bigint NOT NULL REFERENCES supplier_products(id),
 state text NOT NULL,message text NOT NULL DEFAULT '',before_data jsonb,after_data jsonb,applied jsonb,
 PRIMARY KEY(run_id,item_id)
 );
 CREATE INDEX supplier_history ON supplier_changes(item_id,run_id);
 CREATE TABLE supplier_profiles (
 id bigserial PRIMARY KEY,supplier text NOT NULL REFERENCES suppliers(id),name text NOT NULL,
 options jsonb NOT NULL,operation text NOT NULL,actor bigint NOT NULL,
 frequency integer NOT NULL DEFAULT 0 CHECK(frequency>=0), automatic boolean NOT NULL DEFAULT false,
 next_at timestamptz,UNIQUE(supplier,name)
 );
 CREATE TABLE supplier_images (
 supplier text NOT NULL REFERENCES suppliers(id),path text NOT NULL,media_id bigint NOT NULL REFERENCES media_files(id) ON DELETE CASCADE,
 PRIMARY KEY(supplier,path)
 );
 `)
	return err
}
