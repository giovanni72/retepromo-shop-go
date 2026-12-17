package storefront

import (
	"context"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/customergroups"
	"app/support/fiscal"
	"app/support/media"
	"app/support/shoplocale"
)

type Card struct {
	MaximumPrice int64 `json:"-"`
	OriginalNet  int64 `json:"original_net" db:"-"`
	Original     int64 `json:"original" db:"-"`
	SaleBP       int64 `json:"sale_bp" db:"-"`
	SaleRange    bool  `json:"sale_range" db:"-"`
	BestSeller   bool  `json:"best_seller" db:"best_seller"`
	Promo        bool  `json:"promo"`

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
	NetCents   int64               `json:"net_cents" db:"-"`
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
	NetCents   int64 `json:"net_cents" db:"-"`
	PriceCents int64 `json:"price_cents"`
}

const ImageColumn = catalog.ProductImageColumn

func Cards(ctx context.Context, query *db.Query) *db.Query {
	locale := shoplocale.Current(ctx)
	summary := ProductDescription(locale, shoplocale.For(ctx).Primary)
	return query.Select("best_seller", "promo", "slug", "tax_class_id", "model").SelectRaw("catalog_products.id").
		SelectRaw(ProductName(locale) + " AS name").SelectRaw(ImageColumn).
		SelectRaw("left(regexp_replace(btrim(COALESCE(" + summary + ", '')), '\\s+', ' ', 'g'), 240) AS summary").
		SelectRaw(`COALESCE((SELECT b.name FROM catalog_brands b WHERE b.id=catalog_products.brand_id AND b.active), '') AS brand_name`).
		SelectRaw(`COALESCE((SELECT COALESCE('/catalog-media/' || b.logo_media_id || '/thumbnail', b.logo_key) FROM catalog_brands b
			WHERE b.id=catalog_products.brand_id AND b.active), '') AS brand_logo`).
		SelectRaw("EXISTS (SELECT 1 FROM catalog_product_options o WHERE o.product_id=catalog_products.id) AS configured").
		SelectRaw("CASE WHEN promotion_enabled AND promotion_mode='fixed' THEN COALESCE((SELECT max(v.price_cents) FROM catalog_variants v WHERE v.product_id=catalog_products.id AND v.active), price_cents) ELSE 0 END AS maximum_price").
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
	promos, err := catalog.ActivePromotions(ctx, ids)
	if err != nil {
		return err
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
		promo := promos[row.ID]
		base := row.PriceCents
		special := promo.Price(base, 0)
		row.SaleBP = promo.Badge(base, special)
		if row.MaximumPrice > base {
			row.SaleBP = promo.Badge(row.MaximumPrice, promo.Price(row.MaximumPrice, 0))
		}
		row.SaleRange = promo.PromotionMode == "variant" || row.MaximumPrice > base
		if promo.PromotionMode == "variant" {
			row.SaleBP = promo.MaxBadge
			if promo.Cheapest > 0 && promo.Cheapest < base {
				special = promo.Cheapest
				base = promo.CheapestBase
			}
		}
		if special < base {
			row.OriginalNet = tariff.Line(base, 1).Net
			row.Original = tariff.Line(base, 1).Gross
		}
		row.Tiers = make([]CardTier, 0, len(tiers))
		for j := len(tiers) - 1; j >= 0; j-- {
			if tiers[j].BasisPoints != 0 {
				source := row.PriceCents
				if promo.PromotionStack || tiers[j].BasisPoints < 0 {
					source = special
				}
				cost, valid := tiers[j].Unit(source)
				if !valid {
					continue
				}
				if tiers[j].BasisPoints > 0 {
					cost = min(special, cost)
				}
				if _, ok := tariff.CheckedLine(cost, int(tiers[j].MinimumQuantity)); ok && cost != special {
					row.Tiers = append(row.Tiers, CardTier{Quantity: tiers[j].MinimumQuantity, NetCents: tariff.Line(cost, 1).Net, PriceCents: tariff.Line(cost, 1).Gross})
				}
			}
		}
		row.NetCents = tariff.Line(special, 1).Net
		row.PriceCents = tariff.Line(special, 1).Gross
		if len(tiers) > 0 && tiers[len(tiers)-1].MinimumQuantity == 1 && tiers[len(tiers)-1].BasisPoints < 0 && len(row.Tiers) > 0 && row.Tiers[0].Quantity == 1 {
			row.NetCents = row.Tiers[0].NetCents
			row.PriceCents = row.Tiers[0].PriceCents
			row.Original = 0
		}
	}
	return nil
}

func Featured(ctx context.Context, locale string, tiers []customergroups.Tier) ([]Card, error) {
	rows, err := Cards(ctx, catalog.PublicProducts).OrderBy("sort_order").OrderByRaw("lower(" + ProductName(locale) + ")").OrderBy("id").Limit(8).Get[Card](ctx)
	if err != nil {
		return nil, err
	}
	return rows, PrepareCards(ctx, rows, "", tiers)
}
