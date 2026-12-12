package migrations

import (
	"context"

	"go.laravel.com/db"
)

// BEGIN ATOMIC records the function dependency for restores with an empty search_path.
func colorFunctionDependency(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE OR REPLACE FUNCTION public.catalog_color_families(hex_codes jsonb)
         RETURNS text[] LANGUAGE sql IMMUTABLE
         BEGIN ATOMIC
           SELECT COALESCE(array_agg(DISTINCT f ORDER BY f), '{}'::text[])
                  || CASE WHEN count(DISTINCT f) > 1 THEN '{multi}'::text[] ELSE '{}'::text[] END
           FROM (SELECT public.catalog_hex_family(code) AS f
                 FROM jsonb_array_elements_text(hex_codes) AS code) families;
         END`)
	return err
}
