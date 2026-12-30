package catalog

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/pagination"

	"app/models"
	"app/support/media"
	"app/support/shoplocale"
)

var PublicProducts = db.Table("catalog_products").WhereEq("status", models.CatalogPublished).
	WhereRaw("(NOT EXISTS (SELECT FROM catalog_product_categories pc WHERE pc.product_id=catalog_products.id) OR EXISTS (SELECT FROM catalog_product_categories pc JOIN catalog_categories c ON c.id=pc.category_id WHERE pc.product_id=catalog_products.id AND c.active))").
	WhereRaw("(brand_id IS NULL OR EXISTS (SELECT 1 FROM catalog_brands b WHERE b.id=catalog_products.brand_id AND b.active))").
	WhereRaw("EXISTS (SELECT 1 FROM catalog_tax_classes c JOIN catalog_tax_rates r ON r.id=c.rate_id WHERE c.id=catalog_products.tax_class_id AND c.active AND r.active)").
	WhereRaw("(EXISTS (SELECT 1 FROM catalog_variants v WHERE v.product_id=catalog_products.id AND v.active) OR NOT EXISTS (SELECT 1 FROM catalog_product_options o WHERE o.product_id=catalog_products.id))")

var (
	ActiveBrands     = db.Table("catalog_brands").WhereEq("active", true)
	ActiveCategories = db.Table("catalog_categories").WhereEq("active", true)
)

type PublicBrand struct {
	Name        string              `json:"name"`
	Slug        string              `json:"slug"`
	Description string              `json:"description"`
	Logo        string              `json:"logo"`
	LogoPhoto   *media.Presentation `json:"logo_photo,omitempty" db:"-"`
}

func ReadPublicBrand(ctx context.Context, query *db.Query, locale string) (*PublicBrand, error) {
	rows, err := publicBrandQuery(ctx, query, locale).Limit(1).Get[PublicBrand](ctx)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	if err := prepareBrandLogos(ctx, rows); err != nil {
		return nil, err
	}
	return &rows[0], nil
}

func ListPublicBrands(ctx context.Context, page pagination.Page, locale string) (*pagination.Paginator[PublicBrand], error) {
	nested := db.From(ctx).InTransaction()
	return db.TransactionValue(ctx, func(ctx context.Context) (*pagination.Paginator[PublicBrand], error) {
		if !nested {
			if _, err := db.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
				return nil, err
			}
		}
		total, err := ActiveBrands.Count(ctx)
		if err != nil {
			return nil, err
		}
		page.Number = min(max(1, page.Number), max(1, (total+page.Size-1)/page.Size))
		rows, err := publicBrandQuery(ctx, ActiveBrands, locale).OrderByRaw("lower(" + BrandName(locale) + ")").
			OrderBy("id").Limit(page.Size).Offset(page.Offset()).Get[PublicBrand](ctx)
		if err != nil {
			return nil, err
		}
		if err := prepareBrandLogos(ctx, rows); err != nil {
			return nil, err
		}
		return pagination.New(rows, total, page), nil
	})
}

func publicBrandQuery(ctx context.Context, query *db.Query, locale string) *db.Query {
	return publicBrandLinks(query, locale).
		SelectRaw(taxonomyDescription("catalog_brands", locale, shoplocale.For(ctx).Primary) + " AS description")
}

func publicBrandLinks(query *db.Query, locale string) *db.Query {
	return query.Select("slug").
		SelectRaw(BrandName(locale) + " AS name").
		SelectRaw("COALESCE('/catalog-media/' || logo_media_id || '/thumbnail', logo_key, '') AS logo")
}

func prepareBrandLogos(ctx context.Context, brands []PublicBrand) error {
	urls := make([]string, len(brands))
	for i := range brands {
		urls[i] = brands[i].Logo
	}
	photos, err := media.Presentations(ctx, urls)
	if err != nil {
		return err
	}
	for i := range brands {
		if photo, ok := photos[brands[i].Logo]; ok {
			brands[i].LogoPhoto = &photo
		}
	}
	return nil
}

type PublicCategory struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
}

func ReadPublicCategory(ctx context.Context, query *db.Query, locale string) (*PublicCategory, error) {
	category, err := query.Select("slug").
		SelectRaw(taxonomyName("catalog_categories", locale) + " AS name, " + taxonomyDescription("catalog_categories", locale, shoplocale.For(ctx).Primary) + " AS description").
		First[PublicCategory](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &category, nil
}

func CategoryName(locale string) string {
	return taxonomyName("catalog_categories", locale)
}

func BrandName(locale string) string {
	return taxonomyName("catalog_brands", locale)
}

func taxonomyName(table, locale string) string {
	if locale == "en" {
		return "COALESCE((SELECT NULLIF(t.name,'') FROM " + table + "_translations t WHERE t.entity_id=" + table + ".id AND t.locale='en'), " + table + ".name)"
	}
	return shoplocale.Column(table, "name", table+".name", locale)
}

func taxonomyDescription(table, locale, primary string) string {
	base := shoplocale.Column(table, "description", table+".description", locale)
	translated := "(SELECT NULLIF(t.description,'') FROM " + table + "_translations t WHERE t.entity_id=" + table + ".id AND t.locale='en')"
	if locale == "en" {
		return "COALESCE(" + translated + ", " + base + ")"
	}
	if primary == "en" {
		return "COALESCE(NULLIF(" + base + ",''), " + translated + ", '')"
	}
	return base
}

const VariantAvailable = `(NOT catalog_products.manage_stock OR v.stock >= ((catalog_products.minimum_quantity + catalog_products.packs - 1) / catalog_products.packs) * catalog_products.packs)`

const AvailabilityExpression = `(
 CASE WHEN EXISTS (SELECT 1 FROM catalog_product_options o WHERE o.product_id=catalog_products.id)
 THEN EXISTS (SELECT 1 FROM catalog_variants v WHERE v.product_id=catalog_products.id AND v.active
   AND ` + VariantAvailable + `)
 ELSE NOT manage_stock OR stock >= ((minimum_quantity + packs - 1) / packs) * packs END
)`

type TaxonomyChoice struct {
	ID         int64  `json:"-"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	Depth      int    `json:"depth"`
	ParentSlug string `json:"parent_slug,omitempty"`
}

func NavigationCategories(ctx context.Context, locale, selected string, relevant []int64) ([]TaxonomyChoice, error) {
	return navigationCategories(ctx, locale, selected, relevant, 0)
}

func navigationCategories(ctx context.Context, locale, selected string, relevant []int64, limit int) ([]TaxonomyChoice, error) {
	return db.Select[TaxonomyChoice](ctx, `
 WITH RECURSIVE relevant_ancestors AS (
   SELECT id,parent_id FROM catalog_categories WHERE id=ANY(?::bigint[])
   UNION
   SELECT c.id,c.parent_id FROM catalog_categories c JOIN relevant_ancestors a ON a.parent_id=c.id
 ), localized AS (
   SELECT c.id, COALESCE(NULLIF(t.name,''),`+shoplocale.Column("c", "name", "c.name", locale)+`) AS name, c.slug,c.parent_id,c.sort_order
   FROM catalog_categories c LEFT JOIN catalog_categories_translations t ON t.entity_id=c.id AND t.locale=?
   WHERE c.active AND (? OR c.id IN (SELECT id FROM relevant_ancestors))
 ), ranked AS (
   SELECT id,name,slug,parent_id, row_number() OVER (PARTITION BY parent_id ORDER BY sort_order,lower(name),id) AS rank FROM localized
 ), branches AS (
   SELECT id,name,slug,''::text AS parent_slug,0 AS depth, ARRAY[rank] AS ordering FROM ranked WHERE parent_id IS NULL
   UNION ALL
   SELECT child.id,child.name,child.slug,parent.slug::text,parent.depth+1,parent.ordering || child.rank
   FROM ranked child JOIN branches parent ON parent.id=child.parent_id
 ), choices AS (
   SELECT id,name,slug,parent_slug,depth,ordering FROM branches
   UNION ALL
   SELECT id,name,slug,'',0,NULL FROM localized c
   WHERE (? OR c.slug=?) AND NOT EXISTS (SELECT 1 FROM branches b WHERE b.id=c.id)
 )
 SELECT id,name,slug,parent_slug,depth FROM choices ORDER BY ordering NULLS LAST,lower(name),slug LIMIT NULLIF(?,0)`, relevant, locale, relevant == nil, relevant != nil, selected, limit)
}

func CategoryBranch(ctx context.Context, slug string) ([]int64, error) {
	return db.Select[int64](ctx, `
 WITH RECURSIVE branch AS (
   SELECT id FROM catalog_categories WHERE slug = ? AND active
   UNION
   SELECT c.id FROM catalog_categories c JOIN branch b ON c.parent_id=b.id
 )
 SELECT c.id FROM catalog_categories c JOIN branch b ON c.id=b.id WHERE c.active`, slug)
}
