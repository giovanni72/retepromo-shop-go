package migrations

import (
	"context"

	"go.laravel.com/db"
)

// Families group the many supplier colour names into a few shopper-facing hues for the catalogue
// filter. Postgres derives them from hex_codes, so every writer keeps them current.
func addCatalogColorFamilies(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE FUNCTION catalog_hex_family(code text) RETURNS text LANGUAGE plpgsql IMMUTABLE STRICT AS $$
		DECLARE
			r float := ('x' || substr(code, 2, 2))::bit(8)::int / 255.0;
			g float := ('x' || substr(code, 4, 2))::bit(8)::int / 255.0;
			b float := ('x' || substr(code, 6, 2))::bit(8)::int / 255.0;
			high float := greatest(r, g, b);
			low float := least(r, g, b);
			l float := (high + low) / 2;
			d float := high - low;
			s float := CASE WHEN d = 0 THEN 0 ELSE d / (1 - abs(2 * l - 1)) END;
			h float;
		BEGIN
			IF l < 0.12 OR (l < 0.22 AND s < 0.25) THEN RETURN 'black'; END IF;
			IF l > 0.95 OR (l > 0.9 AND s < 0.3) THEN RETURN 'white'; END IF;
			IF s < 0.12 OR (s < 0.18 AND l < 0.75) THEN RETURN 'grey'; END IF;
			h := CASE
				WHEN high = r THEN 60 * (((g - b) / d)::numeric % 6)
				WHEN high = g THEN 60 * ((b - r) / d + 2)
				ELSE 60 * ((r - g) / d + 4) END;
			IF h < 0 THEN h := h + 360; END IF;
			IF h < 15 OR h >= 345 THEN RETURN CASE WHEN l > 0.7 THEN 'pink' ELSE 'red' END; END IF;
			IF h < 45 THEN RETURN CASE WHEN l < 0.4 OR (s < 0.45 AND l < 0.6) THEN 'brown'
				WHEN l > 0.75 OR s < 0.5 THEN 'beige' ELSE 'orange' END; END IF;
			IF h < 70 THEN RETURN CASE WHEN l > 0.8 AND s < 0.7 THEN 'beige' WHEN l < 0.35 THEN 'green' ELSE 'yellow' END; END IF;
			IF h < 170 THEN RETURN 'green'; END IF;
			IF h < 200 THEN RETURN CASE WHEN l < 0.4 THEN 'green' WHEN l > 0.55 THEN 'light-blue' ELSE 'blue' END; END IF;
			IF h < 255 THEN RETURN CASE WHEN l > 0.65 THEN 'light-blue' ELSE 'blue' END; END IF;
			IF h < 290 THEN RETURN 'purple'; END IF;
			IF h >= 320 AND l < 0.35 THEN RETURN 'red'; END IF;
			RETURN CASE WHEN l > 0.55 OR s > 0.6 THEN 'pink' ELSE 'purple' END;
		END $$`,
		`CREATE FUNCTION catalog_color_family(hex_codes jsonb) RETURNS text LANGUAGE sql IMMUTABLE AS $$
			SELECT CASE WHEN count(DISTINCT f) = 1 THEN min(f) WHEN count(f) > 1 THEN 'multi' END
			FROM (SELECT catalog_hex_family(code) AS f FROM jsonb_array_elements_text(hex_codes) AS code) families
		$$`,
		`ALTER TABLE catalog_brand_colors ADD COLUMN family varchar(20)
			GENERATED ALWAYS AS (catalog_color_family(hex_codes)) STORED`,
		`CREATE INDEX catalog_brand_colors_family ON catalog_brand_colors (family, value_id) WHERE active`,
		`CREATE FUNCTION catalog_swatch_family(value bigint, brand bigint) RETURNS text LANGUAGE sql STABLE AS $$
			SELECT family FROM catalog_brand_colors WHERE active AND value_id = value AND (brand_id IS NULL OR brand_id = brand)
			ORDER BY brand_id NULLS LAST LIMIT 1
		$$`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
