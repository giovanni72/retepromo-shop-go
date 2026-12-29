-- Use psql -XAtq with a private output file. Never export orders, addresses,
-- accounts, API credentials or the full checkout settings.
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SELECT format(
    'SELECT json_build_object(''table'', %L, ''rows'', COALESCE(json_agg(r), ''[]'')) FROM public.%I AS r',
    name, name
)
FROM unnest(ARRAY[
    'catalog_tax_classes', 'catalog_tax_rates', 'catalog_tax_rules', 'catalog_tax_settings',
    'catalog_tax_zone_countries', 'catalog_tax_zone_rules', 'catalog_tax_zones',
    'catalog_brands', 'catalog_categories', 'catalog_option_values', 'catalog_options',
    'catalog_product_categories', 'catalog_product_colors', 'catalog_product_options',
    'catalog_products', 'catalog_variants', 'catalog_variant_values', 'print_codes',
    'print_types', 'print_positions', 'print_combinations', 'print_prices', 'print_tiers',
    'product_print_codes', 'product_print_exclusions', 'customer_groups', 'customer_group_quantity_tiers'
]) AS relations(name)
\gexec
SELECT json_build_object('table', 'shop_checkout_settings', 'rows', COALESCE(json_agg(r), '[]'))
FROM (
    SELECT id, guest_group_id, base_customer_group_id, default_customer_group_id, artwork_required
    FROM public.shop_checkout_settings
) AS r;
COMMIT;
