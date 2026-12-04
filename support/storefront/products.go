package storefront

import (
	"context"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/fiscal"
	"app/support/media"
)

type Card struct {
	Name       string              `json:"name"`
	Slug       string              `json:"slug"`
	Image      string              `json:"image"`
	Photo      *media.Presentation `json:"photo,omitempty" db:"-"`
	Configured bool                `json:"configured"`
	Available  bool                `json:"available"`
	PriceCents int64               `json:"price_cents"`
	TaxClassID int64               `json:"-" db:"tax_class_id"`
}

const ImageColumn = "COALESCE('/catalog-media/' || media_id || '/original', image_key, '') AS image"

func Cards(query *db.Query, locale string) *db.Query {
	return query.Select("slug", "tax_class_id").SelectRaw(ProductName(locale) + " AS name").SelectRaw(ImageColumn).
		SelectRaw("EXISTS (SELECT 1 FROM catalog_product_options o WHERE o.product_id=catalog_products.id) AS configured").
		SelectRaw("COALESCE((SELECT min(v.price_cents) FROM catalog_variants v WHERE v.product_id=catalog_products.id AND v.active), price_cents) AS price_cents").
		SelectRaw(catalog.AvailabilityExpression + " AS available")
}

func ProductName(locale string) string {
	if locale == "en" {
		return `COALESCE((SELECT NULLIF(t.name,'') FROM catalog_products_translations t
			WHERE t.entity_id=catalog_products.id AND t.locale='en'), catalog_products.name)`
	}
	return "catalog_products.name"
}

func ProductDescription(locale, primary string) string {
	const base = "catalog_products.description"
	const translated = "(SELECT NULLIF(t.description,'') FROM catalog_products_translations t WHERE t.entity_id=catalog_products.id AND t.locale='en')"
	if locale == "en" {
		return "COALESCE(" + translated + ", " + base + ")"
	}
	if primary == "en" {
		return "COALESCE(NULLIF(" + base + ",''), " + translated + ", '')"
	}
	return base
}

func PrepareCards(ctx context.Context, cards []Card, country string) error {
	urls := make([]string, len(cards))
	for i := range cards {
		urls[i] = cards[i].Image
	}
	presentations, err := media.Presentations(ctx, urls)
	if err != nil {
		return err
	}
	rates := map[int64]fiscal.Tariff{}
	for i := range cards {
		row := &cards[i]
		if photo, ok := presentations[row.Image]; ok {
			row.Photo = &photo
		}
		tariff, ok := rates[row.TaxClassID]
		if !ok {
			var err error
			tariff, err = fiscal.Resolve(ctx, row.TaxClassID, country)
			if err != nil {
				return err
			}
			rates[row.TaxClassID] = tariff
		}
		row.PriceCents = tariff.Line(row.PriceCents, 1).Gross
	}
	return nil
}

func Featured(ctx context.Context, locale string) ([]Card, error) {
	rows, err := Cards(catalog.PublicProducts, locale).OrderByRaw("lower(" + ProductName(locale) + ")").OrderBy("id").Limit(8).Get[Card](ctx)
	if err != nil {
		return nil, err
	}
	return rows, PrepareCards(ctx, rows, "")
}
