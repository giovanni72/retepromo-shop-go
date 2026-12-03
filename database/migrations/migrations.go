package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_02_000000_add_is_admin_to_users_table", Run: addIsAdminToUsersTable},
	{Name: "2026_12_03_000000_create_customers_table", Run: createCustomersTable},
	{Name: "2026_12_03_000001_create_separate_auth_stores", Run: createSeparateAuthStores},
	{Name: "2026_12_03_000002_create_customer_groups", Run: createCustomerGroups},
	{Name: "2026_12_03_000003_expand_customers", Run: expandCustomers},
	{Name: "2026_12_03_000004_create_customer_field_policy", Run: createCustomerFieldPolicy},
	{Name: "2026_12_03_000005_create_customer_addresses", Run: createCustomerAddresses},
	{Name: "2026_12_03_000006_create_customer_billing", Run: createCustomerBilling},
	{Name: "2026_12_03_000007_create_catalog_categories", Run: createCatalogCategories},
	{Name: "2026_12_03_000008_create_catalog_brands", Run: createCatalogBrands},
	{Name: "2026_12_03_000009_create_catalog_tax_classes", Run: createCatalogTaxClasses},
	{Name: "2026_12_03_000010_create_catalog_products", Run: createCatalogProducts},
	{Name: "2026_12_03_000011_create_catalog_options", Run: createCatalogOptions},
	{Name: "2026_12_03_000012_create_catalog_variants", Run: createCatalogVariants},
	{Name: "2026_12_03_000013_create_media_library", Run: createMediaLibrary},
	{Name: "2026_12_03_000014_link_catalog_media", Run: linkCatalogMedia},
}
