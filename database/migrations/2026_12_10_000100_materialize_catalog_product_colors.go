package migrations

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
)

// catalog_product_colors keeps, per product, the colour values its active variants use with the
// swatch that wins (brand first, else general) and its families, so listings read one indexed table
// instead of resolving a swatch for every variant. Statement triggers keep it current.
// Colours edited in admin get edited_at, and the Koala import leaves them alone.
func materializeCatalogProductColors(ctx context.Context) error {
	statements := []string{
		// A default of true marks the existing rows as imported without an UPDATE, which would log
		// thousands of operation events; new rows default to false.
		`ALTER TABLE catalog_brand_colors ADD COLUMN imported boolean NOT NULL DEFAULT true`,
		`ALTER TABLE catalog_brand_colors ALTER COLUMN imported SET DEFAULT false`,
		`ALTER TABLE catalog_brand_colors ADD COLUMN edited_at timestamp(0) with time zone`,
		`DROP FUNCTION catalog_swatch_family(bigint, bigint)`,
		`ALTER TABLE catalog_brand_colors DROP COLUMN family`,
		`DROP FUNCTION catalog_color_family(jsonb)`,
		// A bicolour belongs to each of its hues and to "multi", so navy/grey is found under both.
		`CREATE FUNCTION catalog_color_families(hex_codes jsonb) RETURNS text[] LANGUAGE sql IMMUTABLE AS $$
			SELECT COALESCE(array_agg(DISTINCT f ORDER BY f), '{}') || CASE WHEN count(DISTINCT f) > 1 THEN '{multi}'::text[] ELSE '{}' END
			FROM (SELECT catalog_hex_family(code) AS f FROM jsonb_array_elements_text(hex_codes) AS code) families
		$$`,
		`ALTER TABLE catalog_brand_colors ADD COLUMN families text[] NOT NULL
			GENERATED ALWAYS AS (catalog_color_families(hex_codes)) STORED`,
		`CREATE TABLE catalog_product_colors (
			product_id bigint NOT NULL REFERENCES catalog_products (id) ON DELETE CASCADE,
			value_id bigint NOT NULL REFERENCES catalog_option_values (id) ON DELETE CASCADE,
			position smallint NOT NULL,
			image varchar(2048) NOT NULL DEFAULT '',
			color_id bigint REFERENCES catalog_brand_colors (id) ON DELETE SET NULL,
			families text[] NOT NULL DEFAULT '{}',
			PRIMARY KEY (product_id, value_id)
		)`,
		`CREATE INDEX catalog_product_colors_value ON catalog_product_colors (value_id)`,
		`CREATE INDEX catalog_product_colors_families ON catalog_product_colors USING gin (families)`,
		`CREATE FUNCTION refresh_catalog_product_colors(products bigint[]) RETURNS void LANGUAGE sql AS $$
			DELETE FROM catalog_product_colors WHERE product_id = ANY(products);
			INSERT INTO catalog_product_colors (product_id, value_id, position, image, color_id, families)
			SELECT u.product_id, u.value_id, u.position, u.image, s.id, COALESCE(s.families, '{}')
			FROM (
				SELECT DISTINCT ON (cv.product_id, value_id) cv.product_id, po.position,
					(cv.value_ids ->> (po.position - 1))::bigint AS value_id,
					COALESCE('/catalog-media/' || cv.media_id || '/original', cv.image_key, '') AS image
				FROM catalog_variants cv
				JOIN catalog_product_options po ON po.product_id = cv.product_id
				JOIN catalog_options o ON o.id = po.option_id AND o.kind = 'color'
				WHERE cv.active AND cv.product_id = ANY(products) AND cv.value_ids ->> (po.position - 1) IS NOT NULL
				ORDER BY cv.product_id, value_id, po.position, cv.media_id IS NULL AND cv.image_key IS NULL, cv.sku
			) u
			JOIN catalog_products p ON p.id = u.product_id
			JOIN catalog_option_values v ON v.id = u.value_id
			LEFT JOIN LATERAL (SELECT c.id, c.families FROM catalog_brand_colors c
				WHERE c.active AND c.value_id = u.value_id AND (c.brand_id IS NULL OR c.brand_id = p.brand_id)
				ORDER BY c.brand_id NULLS LAST LIMIT 1) s ON true
		$$`,
	}
	// Each source table gets a statement trigger per event: a trigger with transition tables fires on one event only.
	sources := map[string]string{
		"catalog_variants": `SELECT array_agg(DISTINCT product_id) FROM (
				SELECT n.product_id FROM changed_new n LEFT JOIN changed_old o ON o.id = n.id
				WHERE o.id IS NULL OR (n.product_id, n.value_ids, n.active, n.image_key, n.media_id, n.sku)
					IS DISTINCT FROM (o.product_id, o.value_ids, o.active, o.image_key, o.media_id, o.sku)
				UNION ALL SELECT o.product_id FROM changed_old o LEFT JOIN changed_new n ON n.id = o.id
				WHERE n.id IS NULL OR (n.product_id, n.value_ids, n.active, n.image_key, n.media_id, n.sku)
					IS DISTINCT FROM (o.product_id, o.value_ids, o.active, o.image_key, o.media_id, o.sku)) ids`,
		"catalog_product_options": `SELECT array_agg(DISTINCT product_id) FROM (
				SELECT product_id FROM changed_new UNION ALL SELECT product_id FROM changed_old) ids`,
		"catalog_products": `SELECT array_agg(n.id) FROM changed_new n JOIN changed_old o ON o.id = n.id
				WHERE n.brand_id IS DISTINCT FROM o.brand_id`,
		"catalog_options": `SELECT array_agg(DISTINCT po.product_id) FROM changed_new n JOIN changed_old o ON o.id = n.id
				JOIN catalog_product_options po ON po.option_id = n.id WHERE n.kind IS DISTINCT FROM o.kind`,
		"catalog_brand_colors": `SELECT array_agg(DISTINCT pc.product_id) FROM catalog_product_colors pc
				WHERE pc.value_id IN (SELECT value_id FROM changed_new UNION SELECT value_id FROM changed_old)
				OR pc.color_id IN (SELECT id FROM changed_old)`,
	}
	events := map[string][]string{
		"catalog_variants":        {"INSERT", "UPDATE", "DELETE"},
		"catalog_product_options": {"INSERT", "UPDATE", "DELETE"},
		"catalog_products":        {"UPDATE"},
		"catalog_options":         {"UPDATE"},
		"catalog_brand_colors":    {"INSERT", "UPDATE", "DELETE"},
	}
	for _, table := range []string{"catalog_variants", "catalog_product_options", "catalog_products", "catalog_options", "catalog_brand_colors"} {
		for _, event := range events[table] {
			// Each trigger sees only the transition tables of its event; the other one is an empty
			// stand-in of the same shape so one query covers all three events.
			oldRows, newRows := "old_rows", "new_rows"
			referencing := map[string]string{
				"INSERT": "REFERENCING NEW TABLE AS new_rows",
				"UPDATE": "REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows",
				"DELETE": "REFERENCING OLD TABLE AS old_rows",
			}[event]
			query := sources[table]
			switch event {
			case "INSERT":
				oldRows = fmt.Sprintf("(SELECT * FROM %s WHERE false)", table)
			case "DELETE":
				newRows = fmt.Sprintf("(SELECT * FROM %s WHERE false)", table)
			}
			function := fmt.Sprintf("refresh_product_colors_%s_%s", table, strings.ToLower(event))
			statements = append(statements,
				fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$
				DECLARE products bigint[];
				BEGIN
					products := (WITH changed_old AS (SELECT * FROM %s), changed_new AS (SELECT * FROM %s) %s);
					IF products IS NOT NULL THEN PERFORM refresh_catalog_product_colors(products); END IF;
					RETURN NULL;
				END $$`, function, oldRows, newRows, query),
				fmt.Sprintf(`CREATE TRIGGER product_colors_%s AFTER %s ON %s %s FOR EACH STATEMENT EXECUTE FUNCTION %s()`,
					strings.ToLower(event), event, table, referencing, function))
		}
	}
	statements = append(statements, `SELECT refresh_catalog_product_colors(array_agg(id)) FROM catalog_products`)
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
