package storefront

import (
	"context"
	"slices"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/customergroups"
	"app/support/fiscal"
	"app/support/media"
	"app/support/offerpricing"
	"app/support/shoplocale"
)

type Card struct {
	ID         int64               `json:"-"`
	Name       string              `json:"name"`
	Model      string              `json:"model"`
	Summary    string              `json:"summary"`
	BrandName  string              `json:"brand_name" db:"brand_name"`
	BrandLogo  string              `json:"brand_logo" db:"brand_logo"`
	LogoPhoto  *media.Presentation `json:"brand_logo_photo,omitempty" db:"-"`
	Slug       string              `json:"slug"`
	Image      string              `json:"image"`
	Photo      *media.Presentation `json:"photo,omitempty" db:"-"`
	Configured bool                `json:"configured"`
	Available  bool                `json:"available"`
	PriceCents int64               `json:"price_cents"`
	TaxClassID int64               `json:"-" db:"tax_class_id"`
	Colors     []CardColor         `json:"colors" db:"-"`
	ColorCount int                 `json:"color_count" db:"-"`
	Sizes      *CardSizes          `json:"sizes" db:"-"`
	Tiers      []CardTier          `json:"tiers" db:"-"`
}

// CardTier is the gross unit price from a quantity on, for the shopper's customer group.
type CardTier struct {
	Quantity   int64 `json:"quantity"`
	PriceCents int64 `json:"price_cents"`
}

const ImageColumn = catalog.ProductImageColumn

func Cards(ctx context.Context, query *db.Query) *db.Query {
	locale := shoplocale.Current(ctx)
	summary := ProductDescription(locale, shoplocale.For(ctx).Primary)
	return query.Select("slug", "tax_class_id", "model").SelectRaw("catalog_products.id").
		SelectRaw(ProductName(locale) + " AS name").SelectRaw(ImageColumn).
		SelectRaw("left(regexp_replace(btrim(COALESCE(" + summary + ", '')), '\\s+', ' ', 'g'), 240) AS summary").
		SelectRaw(`COALESCE((SELECT b.name FROM catalog_brands b WHERE b.id=catalog_products.brand_id AND b.active), '') AS brand_name`).
		SelectRaw(`COALESCE((SELECT COALESCE('/catalog-media/' || b.logo_media_id || '/thumbnail', b.logo_key) FROM catalog_brands b
			WHERE b.id=catalog_products.brand_id AND b.active), '') AS brand_logo`).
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

// PrepareCards fills swatches, sizes and photos and turns net prices into gross ones;
// tiers, when given, add the quantity prices of the shopper's customer group.
func PrepareCards(ctx context.Context, cards []Card, country string, tiers []customergroups.Tier) error {
	if len(cards) == 0 {
		return nil
	}
	ids := make([]int64, len(cards))
	for i := range cards {
		ids[i] = cards[i].ID
	}
	shared, err := SharedProducts(ctx, ids, shoplocale.Current(ctx))
	if err != nil {
		return err
	}
	for i := range cards {
		if source, ok := shared[cards[i].ID]; ok {
			if cards[i].Image == "" {
				cards[i].Image = source.Thumbnail
			}
			if cards[i].Name == source.InheritedName {
				cards[i].Name = source.Name
			}
		}
	}
	schedules, err := offerpricing.Load(ctx, ids)
	if err != nil {
		return err
	}
	type activeVariant struct{ ID, ProductID, PriceCents int64 }
	byProduct := map[int64][]activeVariant{}
	if len(schedules) > 0 {
		variants, err := db.Table("catalog_variants").WhereIn("product_id", ids).WhereEq("active", true).Select("id", "product_id", "price_cents").Get[activeVariant](ctx)
		if err != nil {
			return err
		}
		for _, v := range variants {
			byProduct[v.ProductID] = append(byProduct[v.ProductID], v)
		}
	}
	colors, err := cardColors(ctx, ids)
	if err != nil {
		return err
	}
	sizes, err := cardSizes(ctx, ids)
	if err != nil {
		return err
	}
	urls := make([]string, 0, len(cards)*2)
	for i := range cards {
		urls = append(urls, cards[i].Image, cards[i].BrandLogo)
		shown := colors[cards[i].ID]
		cards[i].ColorCount = len(shown)
		shown = shown[:min(len(shown), CardColorLimit)]
		for _, color := range shown {
			urls = append(urls, color.Image)
		}
		cards[i].Colors = shown
		cards[i].Sizes = sizes[cards[i].ID]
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
		if photo, ok := presentations[row.BrandLogo]; ok {
			row.LogoPhoto = &photo
		}
		for j := range row.Colors {
			if photo, ok := presentations[row.Colors[j].Image]; ok {
				row.Colors[j].Photo = &photo
			}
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
		breaks := schedules.Breaks(row.ID)
		for _, tier := range tiers {
			if tier.BasisPoints > 0 {
				breaks = append(breaks, tier.MinimumQuantity)
			}
		}
		slices.Sort(breaks)
		row.Tiers = make([]CardTier, 0, len(breaks))
		for _, quantity := range slices.Compact(breaks) {
			retail := schedules.Price(row.ID, 0, quantity, row.PriceCents)
			for i, v := range byProduct[row.ID] {
				price := schedules.Price(row.ID, v.ID, quantity, v.PriceCents)
				if i == 0 || price < retail {
					retail = price
				}
			}
			tier := (customergroups.Group{Tiers: tiers}).TierFor(quantity)
			row.Tiers = append(row.Tiers, CardTier{Quantity: quantity, PriceCents: tariff.Line(tier.Unit(retail), 1).Gross})
		}
		row.PriceCents = tariff.Line(row.PriceCents, 1).Gross
	}
	return nil
}

func Featured(ctx context.Context, locale string) ([]Card, error) {
	rows, err := Cards(ctx, catalog.PublicProducts).OrderByRaw("lower(" + ProductName(locale) + ")").OrderBy("id").Limit(8).Get[Card](ctx)
	if err != nil {
		return nil, err
	}
	return rows, PrepareCards(ctx, rows, "", nil)
}
