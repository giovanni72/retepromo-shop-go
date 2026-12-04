package catalog

import "context"

const (
	PublicBrandPageSize     = 100
	navigationCategoryLimit = 1000
)

type StoreNavigation struct {
	Categories []TaxonomyChoice `json:"categories"`
	Brands     []PublicBrand    `json:"brands"`
	MoreBrands bool             `json:"more_brands"`
}

func LoadNavigation(ctx context.Context, locale string) (StoreNavigation, error) {
	categories, err := navigationCategories(ctx, locale, "", nil, navigationCategoryLimit)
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
	return StoreNavigation{Categories: categories, Brands: brands, MoreBrands: more}, nil
}
