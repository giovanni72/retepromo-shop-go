package feature_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"app/tests"
	"go.laravel.com/db"
)

func BenchmarkPublicCatalog(b *testing.B) {
	for _, size := range []int{1000, 10000, 50000, 100000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			shop := tests.New(b)
			ctx := shop.Context()
			for _, sql := range []string{
				"INSERT INTO catalog_options(id,name) VALUES (1,'Taglia')",
				"INSERT INTO catalog_option_values(id,option_id,name,sort_order) SELECT n,1,'Taglia '||n,n FROM generate_series(1,10)n",
				"INSERT INTO catalog_categories(id,name,slug) SELECT n, 'Categoria '||n,'cat-'||n FROM generate_series(1,20)n",
				fmt.Sprintf(`INSERT INTO catalog_products(id,name,model,slug,tax_class_id,price_cents,stock,status,created_at,updated_at)
 SELECT n,'Prodotto '||lpad(n::text,6,'0'),'SKU-'||n,'prodotto-'||n,1,1000,100,'published',now(),now() FROM generate_series(1,%d)n`, size),
				"INSERT INTO catalog_product_categories(product_id,category_id) SELECT id,1+id%20 FROM catalog_products",
				"INSERT INTO catalog_product_options(product_id,option_id,position) SELECT id,1,1 FROM catalog_products",
				`INSERT INTO catalog_variants(product_id,sku,value_ids,price_cents,stock,active,created_at,updated_at)
 SELECT id,'ART-'||id||'-'||v,jsonb_build_array(v),1000+v,100,true,now(),now() FROM catalog_products CROSS JOIN generate_series(1,10)v`,
				"INSERT INTO catalog_variant_values(variant_id,value_id) SELECT id,(value_ids->>0)::int FROM catalog_variants",
				"ANALYZE catalog_products", "ANALYZE catalog_variants", "ANALYZE catalog_product_options",
			} {
				if _, err := db.Exec(ctx, sql); err != nil {
					b.Fatal(err)
				}
			}
			get := func() {
				shop.Get("/products").AssertOK().AssertProp("products.total", size).AssertProp("products.data.0.slug", "prodotto-1").AssertProp("products.data.20.slug", "prodotto-21")
			}
			get()
			var samples []int64
			for b.Loop() {
				start := time.Now()
				get()
				samples = append(samples, time.Since(start).Microseconds())
			}
			slices.Sort(samples)
			for _, p := range []int{50, 95, 99} {
				b.ReportMetric(float64(samples[(len(samples)*p+99)/100-1])/1000, fmt.Sprintf("p%d-ms", p))
			}
		})
	}
}
