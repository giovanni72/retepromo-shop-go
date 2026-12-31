package storefront

import (
	"context"

	"go.laravel.com/db"

	"app/support/cart"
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

	ID          int64               `json:"-"`
	Name        string              `json:"name"`
	Model       string              `json:"model"`
	Summary     string              `json:"summary"`
	BrandName   string              `json:"brand_name" db:"brand_name"`
	BrandLogo   string              `json:"brand_logo" db:"brand_logo"`
	LogoPhoto   *media.Presentation `json:"brand_logo_photo,omitempty" db:"-"`
	Slug        string              `json:"slug"`
	Image       string              `json:"image"`
	Photo       *media.Presentation `json:"photo,omitempty" db:"-"`
	Configured  bool                `json:"configured"`
	Available   bool                `json:"available"`
	NetCents    int64               `json:"net_cents" db:"-"`
	PriceCents  int64               `json:"price_cents"`
	TaxClassID  int64               `json:"-" db:"tax_class_id"`
	Minimum     int                 `json:"-" db:"minimum_quantity"`
	Packs       int                 `json:"-"`
	Stock       int                 `json:"-"`
	ManageStock bool                `json:"-"`
	Colors      []CardColor         `json:"colors" db:"-"`
	ColorCount  int                 `json:"color_count" db:"-"`
	Sizes       *CardSizes          `json:"sizes" db:"-"`
	Tiers       []CardTier          `json:"tiers" db:"-"`
}

// CardTier is the gross unit price from a quantity on, for the shopper's customer group.
type CardTier struct {
	Quantity   int64 `json:"quantity"`
	NetCents   int64 `json:"net_cents" db:"-"`
	PriceCents int64 `json:"price_cents"`
}

const ImageColumn = catalog.ProductImageColumn
const cardBasePrice = "COALESCE((SELECT COALESCE(min(v.price_cents) FILTER (WHERE " + catalog.VariantAvailable + "), min(v.price_cents)) FROM catalog_variants v WHERE v.product_id=catalog_products.id AND v.active), catalog_products.price_cents)"

func Cards(ctx context.Context, query *db.Query) *db.Query {
	locale := shoplocale.Current(ctx)
	summary := ProductDescription(locale, shoplocale.For(ctx).Primary)
	return query.Select("best_seller", "promo", "slug", "tax_class_id", "model", "minimum_quantity", "packs", "stock", "manage_stock").SelectRaw("catalog_products.id").
		SelectRaw(ProductName(locale) + " AS name").SelectRaw(ImageColumn).
		SelectRaw("left(regexp_replace(btrim(COALESCE(" + summary + ", '')), '\\s+', ' ', 'g'), 240) AS summary").
		SelectRaw(`COALESCE((SELECT b.name FROM catalog_brands b WHERE b.id=catalog_products.brand_id AND b.active), '') AS brand_name`).
		SelectRaw(`COALESCE((SELECT COALESCE('/catalog-media/' || b.logo_media_id || '/thumbnail', b.logo_key) FROM catalog_brands b
			WHERE b.id=catalog_products.brand_id AND b.active), '') AS brand_logo`).
		SelectRaw("EXISTS (SELECT 1 FROM catalog_product_options o WHERE o.product_id=catalog_products.id) AS configured").
		SelectRaw("CASE WHEN promotion_enabled AND promotion_mode='fixed' THEN COALESCE((SELECT max(v.price_cents) FROM catalog_variants v WHERE v.product_id=catalog_products.id AND v.active AND " + catalog.VariantAvailable + "), price_cents) ELSE 0 END AS maximum_price").
		SelectRaw(cardBasePrice + " AS price_cents").
		SelectRaw(catalog.AvailabilityExpression + " AS available")
}

func productText(field, locale string) string {
	// Column names are internal constants. Locale comes exclusively from the registry.
	if !shoplocale.Known(locale) {
		locale = "it"
	}
	return "(SELECT NULLIF(t." + field + ",'') FROM catalog_products_translations t WHERE t.entity_id=catalog_products.id AND t.locale='" + locale + "')"
}
func ProductName(locale string) string {
	if locale != "it" && shoplocale.Known(locale) {
		return "COALESCE(" + productText("name", locale) + ", catalog_products.name)"
	}
	return "catalog_products.name"
}

func ProductDescription(locale, primary string) string {
	const base = "catalog_products.description"
	if locale != "it" && shoplocale.Known(locale) {
		return "COALESCE(" + productText("description", locale) + ", " + base + ")"
	}
	if primary != "it" && shoplocale.Known(primary) {
		return "COALESCE(NULLIF(" + base + ",''), " + productText("description", primary) + ", '')"
	}
	return base
}

// PrepareCards fills swatches, sizes and photos and turns net prices into gross ones;
// tiers, when given, add the quantity prices of the shopper's customer group.
func PrepareCards(ctx context.Context, cards []Card, country string, tiers []customergroups.Tier) error {
	return prepareCards(ctx, cards, country, tiers, CatalogFilters{})
}

func prepareCards(ctx context.Context, cards []Card, country string, tiers []customergroups.Tier, filters CatalogFilters) error {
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
	colors, err := cardColors(ctx, ids, filters)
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
	stocks, err := cardVariantStocks(ctx, cards, tiers)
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
		row.prepareTiers(customergroups.Group{Tiers: tiers}, promo, tariff, special, stocks[row.ID])
	}
	return nil
}

func cardVariantStocks(ctx context.Context, cards []Card, tiers []customergroups.Tier) (map[int64][]int, error) {
	if len(tiers) == 0 {
		return nil, nil
	}
	var ids []int64
	for _, row := range cards {
		if row.Configured && row.ManageStock && row.Available {
			ids = append(ids, row.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := db.Select[struct {
		ProductID int64
		Stock     int
	}](ctx, `
		SELECT p.id AS product_id, v.stock
		FROM unnest(?::bigint[]) AS p(id)
		CROSS JOIN LATERAL (
			SELECT stock FROM catalog_variants WHERE product_id=p.id AND active
			ORDER BY stock DESC LIMIT ?
		) v
		ORDER BY p.id, v.stock DESC`, ids, cart.ItemLimit)
	if err != nil {
		return nil, err
	}
	stocks := make(map[int64][]int, len(ids))
	for _, row := range rows {
		stocks[row.ProductID] = append(stocks[row.ProductID], row.Stock)
	}
	return stocks, nil
}

func (row *Card) prepareTiers(group customergroups.Group, promo catalog.Promotion, tariff fiscal.Tariff, special int64, stocks []int) {
	base := row.PriceCents
	unit := tariff.Line(special, 1)
	row.NetCents, row.PriceCents = unit.Net, unit.Gross
	row.Tiers = make([]CardTier, 0, len(group.Tiers))
	if len(group.Tiers) == 0 {
		return
	}
	first := catalog.FirstQuantity(row.Minimum, row.Packs)
	// Sold-out cards still display the retail price, without a quantity offer.
	if tier := group.TierFor(int64(first)); tier.BasisPoints < 0 {
		cost, valid := tier.Unit(special)
		if unit, ok := tariff.CheckedLine(cost, 1); valid && ok {
			row.NetCents, row.PriceCents = unit.Net, unit.Gross
			row.Original = 0
		}
	}
	if !row.Available {
		return
	}
	limit := catalog.MaxQuantity
	if row.ManageStock {
		if row.Configured {
			for i, stock := range stocks {
				stocks[i] = catalog.QuantityLimit(stock, 0, row.Minimum, row.Packs)
			}
			limit = 0
			if len(stocks) > 0 {
				limit = stocks[0]
			}
		} else {
			limit = catalog.QuantityLimit(row.Stock, 0, row.Minimum, row.Packs)
		}
	}

	last := 0
	for i := len(group.Tiers) - 1; i >= 0; i-- {
		threshold := max(row.Minimum, int(group.Tiers[i].MinimumQuantity))
		quantity := cart.CombinedQuantity(catalog.FirstQuantity(threshold, row.Packs), first, limit, stocks)
		if quantity <= last || quantity > catalog.MaxQuantity {
			continue
		}
		last = quantity
		// Different thresholds can lead to the same purchasable quantity.
		tier := group.TierFor(int64(quantity))
		source := base
		if promo.PromotionStack || tier.BasisPoints < 0 {
			source = special
		}
		cost, valid := tier.Unit(source)
		if !valid {
			continue
		}
		if tier.BasisPoints > 0 {
			cost = min(special, cost)
		}
		if _, ok := tariff.CheckedLine(cost, quantity); !ok || cost == special {
			continue
		}
		unit := tariff.Line(cost, 1)
		row.Tiers = append(row.Tiers, CardTier{Quantity: int64(quantity), NetCents: unit.Net, PriceCents: unit.Gross})
	}
}

func Featured(ctx context.Context, locale string, tiers []customergroups.Tier) ([]Card, error) {
	rows, err := Cards(ctx, catalog.PublicProducts).OrderBy("sort_order").OrderByRaw("lower(" + ProductName(locale) + ")").OrderBy("id").Limit(8).Get[Card](ctx)
	if err != nil {
		return nil, err
	}
	return rows, PrepareCards(ctx, rows, "", tiers)
}
