package catalog

import (
	"context"

	"app/support/media"
)

const (
	PublicBrandPageSize     = 100
	navigationCategoryLimit = 1000
	// ProductImageColumn selects a product's main image as a public URL.
	ProductImageColumn = "COALESCE('/catalog-media/' || media_id || '/original', image_key, '') AS image"
)

type StoreNavigation struct {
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
	return StoreNavigation{Categories: categories, CategoryPhotos: photos, Brands: brands, MoreBrands: more}, nil
}

// navigationCategoryPhotos gives each childless second-level category the photo of one of its
// published products, so the menu can show it as a picture tile.
func navigationCategoryPhotos(ctx context.Context) (map[string]NavigationCategory, error) {
	product := PublicProducts.SelectRaw(ProductImageColumn).
		WhereRaw("(catalog_products.media_id IS NOT NULL OR COALESCE(catalog_products.image_key,'') <> '')").
		WhereRaw(`(catalog_products.category_id = catalog_categories.id OR EXISTS (SELECT 1 FROM catalog_product_categories l
			WHERE l.product_id = catalog_products.id AND l.category_id = catalog_categories.id))`).
		OrderBy("catalog_products.id").Limit(1)
	rows, err := ActiveCategories.Select("slug").SelectSub(product, "image").
		WhereRaw("parent_id IN (SELECT r.id FROM catalog_categories r WHERE r.parent_id IS NULL AND r.active)").
		WhereRaw("NOT EXISTS (SELECT 1 FROM catalog_categories child WHERE child.parent_id = catalog_categories.id AND child.active)").
		Get[struct {
		Slug  string
		Image *string
	}](ctx)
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
