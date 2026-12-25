package catalog

import (
	"context"

	"go.laravel.com/db"

	"app/support/media"
)

const (
	PublicBrandPageSize     = 100
	navigationCategoryLimit = 1000
	// ProductImageColumn selects a product's main image as a public URL.
	ProductImageColumn = "COALESCE('/catalog-media/' || media_id || '/original', image_key, '') AS image"
)

type StoreNavigation struct {
	Menu           []MenuItem                    `json:"menu"`
	Categories     []TaxonomyChoice              `json:"categories"`
	CategoryPhotos map[string]NavigationCategory `json:"category_photos"`
	Brands         []PublicBrand                 `json:"brands"`
	MoreBrands     bool                          `json:"more_brands"`
}

type NavigationCategory struct {
	Image string              `json:"image"`
	Photo *media.Presentation `json:"photo,omitempty"`
}

func LoadNavigation(ctx context.Context, locale string) (StoreNavigation, error) {
	categories, err := navigationCategories(ctx, locale, "", nil, navigationCategoryLimit)
	if err != nil {
		return StoreNavigation{}, err
	}
	photos, err := navigationCategoryPhotos(ctx)
	if err != nil {
		return StoreNavigation{}, err
	}
	brands, err := publicBrandLinks(ActiveBrands, locale).OrderByRaw("lower(" + BrandName(locale) + ")").
		OrderBy("id").Limit(PublicBrandPageSize + 1).Get[PublicBrand](ctx)
	if err != nil {
		return StoreNavigation{}, err
	}
	more := len(brands) > PublicBrandPageSize
	if more {
		brands = brands[:PublicBrandPageSize]
	}
	if err := prepareBrandLogos(ctx, brands); err != nil {
		return StoreNavigation{}, err
	}
	menu, err := MenuTemplate(ctx)
	if err != nil {
		return StoreNavigation{}, err
	}
	return StoreNavigation{Menu: menu, Categories: categories, CategoryPhotos: photos, Brands: brands, MoreBrands: more}, nil
}

// navigationCategoryPhotos gives each childless second-level category the photo of one of its
// published products, so the menu can show it as a picture tile.
func navigationCategoryPhotos(ctx context.Context) (map[string]NavigationCategory, error) {
	visible, args, err := PublicProducts.Select("id").SelectRaw(ProductImageColumn).
		WhereRaw("(catalog_products.media_id IS NOT NULL OR COALESCE(catalog_products.image_key,'') <> '')").ToSQL(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[struct {
		Slug  string
		Image *string
	}](ctx, `WITH leaves AS (
        SELECT c.id,c.slug FROM catalog_categories c
        JOIN catalog_categories root ON root.id=c.parent_id AND root.active AND root.parent_id IS NULL
        WHERE c.active AND NOT EXISTS (SELECT FROM catalog_categories child WHERE child.parent_id=c.id AND child.active)
    ), visible AS NOT MATERIALIZED (`+visible+`)
    SELECT c.slug,photo.image FROM leaves c
    CROSS JOIN LATERAL (
        SELECT p.id,p.image FROM catalog_product_categories l
        JOIN visible p ON p.id=l.product_id WHERE l.category_id=c.id ORDER BY p.id LIMIT 1
    ) photo`, args...)
	if err != nil {
		return nil, err
	}
	urls := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Image != nil {
			urls = append(urls, *row.Image)
		}
	}
	presentations, err := media.Presentations(ctx, urls)
	if err != nil {
		return nil, err
	}
	photos := make(map[string]NavigationCategory, len(rows))
	for _, row := range rows {
		if row.Image == nil || *row.Image == "" {
			continue
		}
		item := NavigationCategory{Image: *row.Image}
		if photo, ok := presentations[item.Image]; ok {
			item.Photo = &photo
		}
		photos[row.Slug] = item
	}
	return photos, nil
}
