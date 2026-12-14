package sharedcatalog

import (
	"context"
	"errors"
	"go.laravel.com/db"
)

// Reserve a separate, JavaScript-safe range for shared variants. Supplier IDs
// are unique only within a product and must never be used as cart IDs.
const FirstSharedVariant int64 = 1 << 52

func variantIdentities(ctx context.Context) error {
	for _, stmt := range []string{
		`CREATE TABLE catalog_variant_keys (
 id bigint GENERATED ALWAYS AS IDENTITY (START WITH 4503599627370496 MAXVALUE 9007199254740991) PRIMARY KEY,
 supplier text NOT NULL,product bigint NOT NULL,original bigint NOT NULL CHECK(original>0),
 UNIQUE(supplier,product,original))`,
		`INSERT INTO catalog_variant_keys(supplier,product,original)
 SELECT DISTINCT e.supplier,x.original_id,v.id
 FROM catalog_entries x JOIN catalog_events e USING(revision)
 JOIN catalog_objects o ON o.digest=x.object_digest
 CROSS JOIN LATERAL jsonb_to_recordset(nullif(o.body#>'{Product,variants}','null')) v(id bigint)
 ORDER BY 1,2,3`,
		`CREATE FUNCTION catalog_register_variants() RETURNS trigger LANGUAGE plpgsql
 SECURITY DEFINER SET search_path=pg_catalog,public,pg_temp AS $$
 BEGIN
 INSERT INTO public.catalog_variant_keys(supplier,product,original)
 SELECT e.supplier,x.original_id,v.id FROM inserted_entries x
 JOIN public.catalog_events e USING(revision) JOIN public.catalog_objects o ON o.digest=x.object_digest
 CROSS JOIN LATERAL jsonb_to_recordset(nullif(o.body#>'{Product,variants}','null')) v(id bigint)
 WHERE NOT EXISTS(SELECT FROM public.catalog_variant_keys k WHERE k.supplier=e.supplier AND k.product=x.original_id AND k.original=v.id)
 ON CONFLICT (supplier,product,original) DO NOTHING;
 RETURN NULL;
 END $$`,
		`REVOKE ALL ON FUNCTION catalog_register_variants() FROM PUBLIC`,
		`CREATE TRIGGER catalog_register_variants AFTER INSERT ON catalog_entries REFERENCING NEW TABLE AS inserted_entries FOR EACH STATEMENT EXECUTE FUNCTION catalog_register_variants()`,
	} {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// VariantKeys resolves only the variants visible in the requested immutable
// revision. Old keys stay reserved even when a product disappears.
func (c *Catalog) VariantKeys(ctx context.Context, supplier string, revision int64, products []int64) (map[int64]map[int64]int64, error) {
	if !key.MatchString(supplier) || revision <= 0 || len(products) > 500 {
		return nil, errors.New("richiesta varianti non valida")
	}
	out := make(map[int64]map[int64]int64)
	if len(products) == 0 {
		return out, nil
	}
	rows, err := c.conn.Pool().QueryContext(ctx, `SELECT product,original,id FROM catalog_shared_variants
 WHERE revision=$1 AND supplier=$2 AND product=ANY($3::bigint[])`, revision, supplier, products)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var product, original, id int64
		if err = rows.Scan(&product, &original, &id); err != nil {
			return nil, err
		}
		if out[product] == nil {
			out[product] = map[int64]int64{}
		}
		out[product][original] = id
	}
	return out, rows.Err()
}

// Keep the projection keyed by immutable content, not by shop or publication.
// No purchase prices, credentials, drafts or unapproved image paths leave the catalog.
func variantIndex(ctx context.Context) error {
	for _, stmt := range []string{
		`CREATE TABLE catalog_variant_index(
 digest text REFERENCES catalog_objects(digest),original bigint NOT NULL,sku text NOT NULL,
 color text NOT NULL,size text NOT NULL, active boolean NOT NULL,
 PRIMARY KEY(digest,original))`,
		`CREATE INDEX catalog_variant_sku ON catalog_variant_index(lower(sku))`,
		`CREATE FUNCTION catalog_index_variants() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER
 SET search_path=pg_catalog,public,pg_temp AS $$ BEGIN
 INSERT INTO public.catalog_variant_index
 SELECT o.digest,v.id,v.sku,v.color,v.size,v.active
 FROM inserted_objects o CROSS JOIN LATERAL jsonb_to_recordset(nullif(o.body#>'{Product,variants}','null'))
 v(id bigint,sku text,color text,size text,active boolean)
 WHERE o.body->>'Status' IS DISTINCT FROM 'draft';
 RETURN NULL;
 END $$`,
		`REVOKE ALL ON FUNCTION catalog_index_variants() FROM PUBLIC`,
		`CREATE TRIGGER catalog_index_variants AFTER INSERT ON catalog_objects REFERENCING NEW TABLE AS inserted_objects FOR EACH STATEMENT EXECUTE FUNCTION catalog_index_variants()`,
		`INSERT INTO catalog_variant_index
 SELECT o.digest,v.id,v.sku,v.color,v.size,v.active
 FROM catalog_objects o CROSS JOIN LATERAL jsonb_to_recordset(nullif(o.body#>'{Product,variants}','null'))
 v(id bigint,sku text,color text,size text,active boolean)
 WHERE o.body->>'Status' IS DISTINCT FROM 'draft'`,
		`CREATE VIEW catalog_shared_variants AS
 SELECT e.revision,e.supplier,x.original_id AS product,k.id,v.original,v.sku,v.color,v.size,v.active
 FROM catalog_events e JOIN catalog_entries x USING(revision)
 JOIN catalog_variant_index v ON v.digest=x.object_digest
 JOIN catalog_variant_keys k ON k.supplier=e.supplier AND k.product=x.original_id AND k.original=v.original
 WHERE e.published_at IS NOT NULL`,
	} {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
