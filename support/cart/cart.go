package cart

import (
	texts "app/resources/translations"
	"app/support/shoplocale"
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/coupons"
	"app/support/customergroups"
	"app/support/fiscal"
)

var Carts = db.Table("shop_carts")
var Items = db.Table("shop_cart_items")
var CheckoutDrafts = db.Table("shop_checkout_drafts")

const ItemLimit = 100

// CombinedQuantity includes the priced variant and uses the largest remaining
// capacities first to minimise the number of per-variant minimums.
func CombinedQuantity(want, first, own int, capacities []int) int {
	if want <= own {
		return want
	}
	total, count := own, 1
	skippedOwn := false
	for _, capacity := range capacities {
		if !skippedOwn && capacity == own {
			skippedOwn = true
			continue
		}
		if capacity < first || count >= ItemLimit {
			break
		}
		total += capacity
		count++
		if total >= want {
			return max(want, first*count)
		}
	}
	return 0
}

var ErrUnavailable = errors.New("merchandise unavailable")

type Owner struct {
	CustomerID int64
	GuestToken string
}

type Cart struct {
	CustomerID *int64     `json:"-"`
	CouponID   *int64     `json:"-"`
	CouponCode *string    `json:"-"`
	GuestToken *string    `json:"-"`
	ExpiresAt  *time.Time `json:"-"`
	ID         int64
	Revision   int64 `json:"revision"`
}

type Item struct {
	ConfigurationID  string                     `json:"configuration_id,omitempty"`
	PrintChoices     *db.JSON[[]PrintChoice]    `json:"-"`
	ID               int64                      `json:"id"`
	ProductID        int64                      `json:"product_id"`
	VariantID        int64                      `json:"variant_id"`
	Quantity         int                        `json:"quantity"`
	Name             string                     `json:"name"`
	Code             string                     `json:"code"`
	PriceObservation *db.JSON[priceObservation] `json:"-"`
}

type ItemKey struct {
	ProductID int64 `json:"product_id"`
	VariantID int64 `json:"variant_id"`
}

func (item Item) Key() ItemKey { return ItemKey{item.ProductID, item.VariantID} }

type ConfiguredKey struct {
	ItemKey
	ConfigurationID string `json:"configuration_id,omitempty"`
}

func (item Item) ConfiguredKey() ConfiguredKey {
	return ConfiguredKey{item.Key(), item.ConfigurationID}
}

type Merchandise struct {
	Promotion       catalog.Promotion `json:"-" db:"-"`
	ProductID       int64             `json:"-"`
	VariantID       int64             `json:"-"`
	VariantRevision int64             `json:"-"`
	ProductCode     string            `json:"-"`
	ProductImage    string            `json:"-"`
	ValueIDs        db.JSON[[]int64]  `json:"-" db:"value_ids"`
	Name            string            `json:"name"`
	BaseName        string            `json:"-" db:"base_name"`
	NameEN          string            `json:"-"`
	Code            string            `json:"code"`
	Slug            string            `json:"slug"`
	Image           string            `json:"image"`
	UnitCents       int64             `json:"unit_cents"`
	Stock           int               `json:"-"`
	ManageStock     bool              `json:"-"`
	TaxClassID      int64             `json:"-"`
	MinimumQuantity int               `json:"minimum_quantity"`
	Packs           int               `json:"packs"`
}

func (m Merchandise) CheckQuantity(ctx context.Context, quantity int) string {
	switch {
	case quantity < catalog.FirstQuantity(m.MinimumQuantity, m.Packs) || quantity%m.Packs != 0 || quantity > catalog.MaxQuantity:
		return texts.Get(ctx, "Enter the minimum quantity or a valid pack multiple.")
	case m.ManageStock && quantity > m.Stock:
		return texts.Get(ctx, "The quantity exceeds the available stock.")
	default:
		return ""
	}
}

func merchandiseQuery(ctx context.Context, variants bool) *db.Query {
	name := "p.name"
	if code := shoplocale.Current(ctx); shoplocale.Known(code) && code != shoplocale.Base(code) {
		name = "COALESCE((SELECT NULLIF(t.name,'') FROM catalog_products_translations t WHERE t.entity_id=p.id AND t.locale='" + code + "'),p.name) AS name"
	}
	query := db.Table("catalog_products AS p").WhereIn("p.id", catalog.PublicProducts.Select("id")).
		SelectRaw("p.id AS product_id,p.model AS product_code, COALESCE('/catalog-media/' || p.media_id || '/original', NULLIF(p.image_key, ''), '') AS product_image").
		SelectRaw(name).SelectRaw("p.name AS base_name").Select("p.slug", "p.manage_stock", "p.tax_class_id", "p.minimum_quantity", "p.packs").
		SelectRaw(`COALESCE((SELECT t.name FROM catalog_products_translations t WHERE t.entity_id=p.id AND t.locale='en'), '') AS name_en`)
	if !variants {
		query = query.WhereNotExists(db.Table("catalog_product_options AS o").WhereColumn("o.product_id", "=", "p.id")).
			SelectRaw("p.model AS code, p.price_cents AS unit_cents, p.stock").
			SelectRaw("COALESCE('/catalog-media/' || p.media_id || '/original', NULLIF(p.image_key, ''), '') AS image")
	} else {
		query = query.Join("catalog_variants AS v", "v.product_id", "=", "p.id").WhereEq("v.active", true).
			Select("v.value_ids").SelectRaw("v.id AS variant_id, v.revision AS variant_revision").
			SelectRaw("v.sku AS code, v.price_cents AS unit_cents, v.stock").
			SelectRaw("COALESCE('/catalog-media/' || v.media_id || '/original', NULLIF(v.image_key, ''), '/catalog-media/' || p.media_id || '/original', NULLIF(p.image_key, ''), '') AS image")
	}
	return query
}

func Lookup(ctx context.Context, productID, variantID int64) (Merchandise, error) {
	query := merchandiseQuery(ctx, variantID != 0).WhereEq("p.id", productID)
	if variantID != 0 {
		query = query.WhereEq("v.id", variantID)
	}
	item, err := query.First[Merchandise](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrUnavailable
	}
	if err == nil {
		promos, loadErr := catalog.ActivePromotions(ctx, []int64{productID})
		if loadErr != nil {
			return item, loadErr
		}
		item.Promotion = promos[productID]
	}
	return item, err
}

func (o Owner) values() (string, any) {
	if o.CustomerID != 0 {
		return "customer_id", o.CustomerID
	}
	return "guest_token", o.GuestToken
}

func (o Owner) Find(ctx context.Context, forUpdate bool) (Cart, error) {
	if o.CustomerID == 0 && o.GuestToken == "" {
		return Cart{}, nil
	}
	query := o.carts(ctx)
	if forUpdate {
		if o.CustomerID != 0 {
			_, err := Carts.InsertOrIgnore(ctx, db.Values{"customer_id": o.CustomerID, "updated_at": date.Now(ctx), "expires_at": nil})
			if err != nil {
				return Cart{}, err
			}
		}
		query = query.LockForUpdate()
	}
	result, err := query.First[Cart](ctx)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && forUpdate && result.expired(ctx)) {
		return Cart{}, nil
	}
	return result, err
}

func (o Owner) Lock(ctx context.Context, id int64) (Cart, error) {
	current, err := o.carts(ctx).LockForUpdate().Find[Cart](ctx, id)
	if err == nil && current.expired(ctx) {
		return Cart{}, sql.ErrNoRows
	}
	return current, err
}

func (c Cart) expired(ctx context.Context) bool {
	return c.CustomerID == nil && (c.ExpiresAt == nil || !date.Now(ctx).Before(*c.ExpiresAt))
}

func (o Owner) carts(ctx context.Context) *db.Query {
	key, value := o.values()
	query := Carts.WhereEq(key, value)
	if o.CustomerID == 0 {
		return query.Where("expires_at", ">", date.Now(ctx))
	}
	return query
}

func (c Cart) Change(ctx context.Context) error {
	_, err := Carts.WhereEq("id", c.ID).Update(ctx, db.Values{"revision": c.Revision + 1, "updated_at": date.Now(ctx)})
	return err
}

type Totals struct {
	Net   int64 `json:"net,string"`
	Tax   int64 `json:"tax,string"`
	Gross int64 `json:"gross,string"`
}

type VariantValue struct {
	BaseName string `json:"-" db:"base_name"`
	BaseAxis string `json:"-" db:"base_axis"`
	Axis     string `json:"axis"`
	AxisEN   string `json:"axis_en,omitempty"`
	ID       int64  `json:"-"`
	Name     string `json:"name"`
	NameEN   string `json:"name_en,omitempty"`
}

type Line struct {
	BaseName            string `json:"-"`
	CouponExcluded      *bool  `json:"coupon_excluded,omitempty"`
	ConfigurationLocked bool   `json:"configuration_locked,omitempty"`
	groupName           string
	Personalized        bool           `json:"personalized,omitempty"`
	ProductCode         string         `json:"product_code,omitempty"`
	ProductImage        string         `json:"product_image,omitempty"`
	VariantValues       []VariantValue `json:"variant_values,omitempty"`
	printFee            Totals
	Prints              []PrintLine `json:"prints,omitempty"`
	NameEN              string      `json:"name_en,omitempty"`
	CatalogueUnitCents  int64       `json:"-"`
	OriginalUnitCents   int64       `json:"original_unit_cents"`
	GroupBasisPoints    int64       `json:"group_basis_points"`
	Discount            int64       `json:"discount,string"`
	Item
	TaxClassID      int64   `json:"tax_class_id"`
	BasisPoints     int64   `json:"basis_points"`
	RateName        string  `json:"rate_name"`
	ZoneName        string  `json:"zone_name,omitempty"`
	PriceMode       string  `json:"price_mode"`
	UnitCents       int64   `json:"unit_cents"`
	StockManaged    bool    `json:"stock_managed"`
	Slug            string  `json:"slug"`
	Image           string  `json:"image,omitempty"`
	ValueIDs        []int64 `json:"value_ids,omitempty"`
	MinimumQuantity int     `json:"minimum_quantity"`
	MaximumQuantity *int    `json:"maximum_quantity,omitempty"`
	FirstQuantity   int     `json:"first_quantity"`
	Packs           int     `json:"packs"`
	Issue           string  `json:"issue"`
	*Totals         `json:"totals"`
}

type Quote struct {
	ChangedPriceIDs []int64          `json:"changed_price_ids,omitempty"`
	GroupName       string           `json:"-"`
	GroupMarkup     int64            `json:"-"`
	GroupDiscount   int64            `json:"group_discount,string"`
	Coupon          *coupons.Applied `json:"coupon"`
	CouponError     string           `json:"coupon_error"`
	CouponCode      *string          `json:"coupon_code"`
	Lines           []Line           `json:"lines"`
	Country         string           `json:"country"`
	Totals          Totals           `json:"totals"`
}

func (c Cart) Quote(ctx context.Context, country string) (Quote, error) {
	return c.quote(ctx, country, nil)
}

func (c Cart) QuotePrepared(ctx context.Context, country string, plan PrintPlan) (Quote, error) {
	return c.quote(ctx, country, &plan)
}

func (c Cart) quote(ctx context.Context, country string, plan *PrintPlan) (Quote, error) {
	if c.ID == 0 {
		return Quote{Lines: []Line{}, Country: country}, nil
	}
	items, err := Items.WhereEq("cart_id", c.ID).OrderBy("id").Get[Item](ctx)
	if err != nil {
		return Quote{}, err
	}
	terms := QuoteTerms{CustomerID: c.CustomerID, CouponID: c.CouponID, CouponCode: c.CouponCode}
	if plan == nil {
		prepared, err := PreparePrints(ctx, items)
		if err != nil {
			return Quote{}, err
		}
		plan = &prepared
	}
	terms.PrintPlan = *plan
	terms.lockConfigurations = !plan.matches(items, nil)
	if terms.lockConfigurations || !slices.ContainsFunc(items, func(i Item) bool { return i.PrintChoices != nil && len(i.PrintChoices.V) > 0 }) {
		return QuoteItems(ctx, items, country, terms)
	}
	rows, err := db.Select[struct {
		ConfigurationID string
		CombinationID   int64
		Filename        string
		Missing         bool
	}](ctx, `
	SELECT DISTINCT i.configuration_id,c.id AS combination_id,COALESCE(f.filename,'') AS filename,
	(s.artwork_required AND p.allows_upload AND f.id IS NULL) AS missing
	FROM shop_cart_items i CROSS JOIN LATERAL jsonb_array_elements(NULLIF(i.print_choices,'null'::jsonb)) choice
	JOIN print_combinations c ON c.id=(choice->>'combination_id')::bigint
	JOIN print_positions p ON p.id=c.position_id CROSS JOIN shop_checkout_settings s
	LEFT JOIN print_artworks f ON f.cart_id=i.cart_id AND f.configuration_id=i.configuration_id AND f.combination_id=c.id
	WHERE i.cart_id=? AND s.id=1`, c.ID)
	if err != nil {
		return Quote{}, err
	}
	type attachmentKey struct {
		group       string
		combination int64
	}
	names := map[attachmentKey]string{}
	terms.MissingArtwork = map[string]bool{}
	for _, r := range rows {
		names[attachmentKey{r.ConfigurationID, r.CombinationID}] = r.Filename
		if r.Missing {
			terms.MissingArtwork[r.ConfigurationID] = true
		}
	}
	q, err := QuoteItems(ctx, items, country, terms)
	for i := range q.Lines {
		line := &q.Lines[i]
		for j := range line.Prints {
			line.Prints[j].Filename = names[attachmentKey{line.ConfigurationID, line.Prints[j].CombinationID}]
		}
	}
	return q, err
}

type LinePrice struct {
	UnitCents, OriginalUnitCents, BasisPoints int64
	GroupName                                 string
	ExcludeCoupon                             bool
}

type QuoteTerms struct {
	PrintPlan           PrintPlan
	lockConfigurations  bool
	MissingArtwork      map[string]bool
	PreviousPrintRuns   map[string][]Line
	CustomerID          *int64
	PreviewGroupID      int64
	CouponID            *int64
	CouponCode          *string
	RetainedCoupon      *coupons.Coupon
	PreviousCouponLines map[ConfiguredKey]Line
	Prices              map[ConfiguredKey]LinePrice
	StockCredits        map[ItemKey]int
}

func QuoteItems(ctx context.Context, items []Item, country string, terms QuoteTerms) (Quote, error) {
	if terms.PreviousPrintRuns != nil && !terms.PrintPlan.matches(items, terms.PreviousPrintRuns) {
		return Quote{}, catalog.Invalid("details.lines", texts.Get(ctx, "Configuration changed. Restore the configurator and recalculate the draft."))
	}
	quote := Quote{Lines: []Line{}, Country: country}
	rates := map[int64]fiscal.Tariff{}
	offers := map[ItemKey]Merchandise{}
	if terms.PrintPlan.added != nil {
		rates[terms.PrintPlan.added.classID] = terms.PrintPlan.added.tariff
		offers = terms.PrintPlan.added.offers
	}
	var group customergroups.Group
	var err error
	if terms.PreviewGroupID != 0 {
		group, err = customergroups.ForGroup(ctx, terms.PreviewGroupID)
	} else {
		group, err = customergroups.Schedule(ctx, terms.CustomerID)
	}
	if err != nil {
		return quote, err
	}
	var variants, simple []int64
	quantityByVariant := map[ItemKey]int{}
	quantityByProduct := map[int64]int64{}
	for _, item := range items {
		if item.VariantID == 0 {
			simple = append(simple, item.ProductID)
		} else if _, loaded := offers[item.Key()]; !loaded && quantityByVariant[item.Key()] == 0 {
			variants = append(variants, item.VariantID)
		}
		quantityByVariant[item.Key()] += item.Quantity
		quantityByProduct[item.ProductID] += int64(item.Quantity)
	}
	if len(variants)+len(simple) > 0 {
		ids := make([]int64, 0, len(quantityByProduct))
		for id := range quantityByProduct {
			ids = append(ids, id)
		}
		promos, err := catalog.ActivePromotions(ctx, ids)
		if err != nil {
			return quote, err
		}
		for _, batch := range []struct {
			ids      []int64
			column   string
			variants bool
		}{{simple, "p.id", false}, {variants, "v.id", true}} {
			if len(batch.ids) == 0 {
				continue
			}
			rows, err := merchandiseQuery(ctx, batch.variants).WhereIn(batch.column, batch.ids).Get[Merchandise](ctx)
			if err != nil {
				return quote, err
			}
			for _, row := range rows {
				row.Promotion = promos[row.ProductID]
				offers[ItemKey{row.ProductID, row.VariantID}] = row
			}
		}
	}
	for _, item := range items {
		line := Line{Item: item, ConfigurationLocked: terms.lockConfigurations && item.ConfigurationID != "", Personalized: item.PrintChoices != nil && len(item.PrintChoices.V) > 0}
		offer, found := offers[item.Key()]
		if !found {
			line.Issue = texts.Get(ctx, "This item is no longer available.")
			quote.Lines = append(quote.Lines, line)
			continue
		}
		line.Name, line.Code, line.Slug = offer.Name, offer.Code, offer.Slug
		line.NameEN = offer.NameEN
		line.BaseName = offer.BaseName
		if item.ConfigurationID != "" {
			line.ProductCode, line.ProductImage = offer.ProductCode, offer.ProductImage
		}
		line.Image, line.ValueIDs = offer.Image, offer.ValueIDs.V
		line.CatalogueUnitCents = offer.UnitCents
		line.FirstQuantity, line.Packs = catalog.FirstQuantity(offer.MinimumQuantity, offer.Packs), offer.Packs
		line.MinimumQuantity = offer.MinimumQuantity
		offer.Stock += terms.StockCredits[item.Key()]
		if offer.ManageStock {
			other := quantityByVariant[item.Key()] - item.Quantity
			line.MaximumQuantity = new(catalog.QuantityLimit(offer.Stock, other, offer.MinimumQuantity, offer.Packs))
		}
		line.Issue = offer.CheckQuantity(ctx, item.Quantity)
		if line.Issue == "" {
			line.Issue = offer.CheckQuantity(ctx, quantityByVariant[item.Key()])
		}
		if line.ConfigurationLocked {
			line.Issue = texts.Get(ctx, "Configurator unavailable. Try again later or remove the configuration.")
		}
		if terms.MissingArtwork[item.ConfigurationID] {
			line.Issue = texts.Get(ctx, "Artwork is required. Remove this configuration and add it again with the file.")
		}
		tariff, ok := rates[offer.TaxClassID]
		if !ok {
			tariff, err = fiscal.Resolve(ctx, offer.TaxClassID, country)
			if err != nil {
				return quote, err
			}
			rates[offer.TaxClassID] = tariff
		}
		tier := group.TierFor(quantityByProduct[item.ProductID])
		price, overridden := terms.Prices[item.ConfiguredKey()]
		unitValid := true
		if !overridden {
			promo := offer.Promotion
			base := offer.UnitCents
			unit, valid := promo.Unit(base, item.VariantID, tier)
			unitValid = valid
			ordinary, ok := tier.Unit(base)
			if !ok || unit < ordinary {
				base = promo.Price(base, item.VariantID)
				if !promo.PromotionStack {
					price.ExcludeCoupon = true
					if tier.BasisPoints > 0 {
						tier.BasisPoints = 0
					}
				}
			}
			price.UnitCents, price.OriginalUnitCents = unit, base
			price.BasisPoints, price.GroupName = tier.BasisPoints, group.NameIT
		}
		line.CouponExcluded = new(price.ExcludeCoupon)
		amount, valid := tariff.CheckedLine(price.UnitCents, item.Quantity)
		if !unitValid || !valid {
			if line.Issue == "" {
				line.Issue = texts.Get(ctx, "The line total exceeds the supported limit.")
			}
			quote.Lines = append(quote.Lines, line)
			continue
		}
		totals := Totals(amount)
		line.Totals = &totals
		line.TaxClassID, line.BasisPoints, line.RateName, line.PriceMode = offer.TaxClassID, tariff.BasisPoints, tariff.RateName, tariff.PriceMode
		line.ZoneName = tariff.ZoneName
		line.UnitCents, line.OriginalUnitCents, line.StockManaged, line.GroupBasisPoints = price.UnitCents, price.OriginalUnitCents, offer.ManageStock, price.BasisPoints
		if item.PriceObservation != nil && !overridden && item.PriceObservation.V.changed(offer, tariff, quantityByProduct[item.ProductID], price.UnitCents) {
			quote.ChangedPriceIDs = append(quote.ChangedPriceIDs, item.ID)
		}
		line.groupName = price.GroupName
		quote.Lines = append(quote.Lines, line)
	}
	if err := pricePrinting(ctx, quote.Lines, rates, terms.PreviousPrintRuns, terms.PrintPlan); err != nil {
		return Quote{}, err
	}
	quote.validateGroups(ctx, rates)
	if terms.RetainedCoupon != nil {
		applyCoupon(ctx, &quote, *terms.RetainedCoupon, rates, terms.PreviousCouponLines)
	} else if terms.CouponID != nil || terms.CouponCode != nil {
		quote.CouponCode = terms.CouponCode
		var coupon coupons.Coupon
		var err error
		if terms.CouponID != nil {
			coupon, err = coupons.AvailableByID(ctx, *terms.CouponID)
		} else {
			coupon, err = coupons.Available(ctx, *terms.CouponCode)
		}
		if coupon.Code != "" {
			quote.CouponCode = &coupon.Code
		}
		if errors.Is(err, coupons.ErrUnavailable) {
			quote.CouponError = texts.Get(ctx, "This coupon is unavailable. Replace it or remove it.")
		} else if err != nil {
			return quote, err
		} else {
			applyCoupon(ctx, &quote, coupon, rates, nil)
		}
	}
	quote.Totals = Totals{}
	for i := range quote.Lines {
		line := &quote.Lines[i]
		if line.Issue != "" {
			continue
		}
		line.Net += line.printFee.Net
		line.Tax += line.printFee.Tax
		line.Gross += line.printFee.Gross
		quote.Totals.Net += line.Net
		quote.Totals.Tax += line.Tax
		quote.Totals.Gross += line.Gross
	}
	if terms.PrintPlan.added != nil {
		return quote, nil
	}
	if err := loadVariantValues(ctx, quote.Lines); err != nil {
		return Quote{}, err
	}
	return quote, nil
}

// A configuration contributes to the coupon base and totals only as a whole.
func (q *Quote) validateGroups(ctx context.Context, rates map[int64]fiscal.Tariff) {
	var groups [][]*Line
	byID := make(map[string]int)
	for i := range q.Lines {
		line := &q.Lines[i]
		index, found := byID[line.ConfigurationID]
		if !found {
			index = len(groups)
			groups = append(groups, nil)
			if line.ConfigurationID != "" {
				byID[line.ConfigurationID] = index
			}
		}
		groups[index] = append(groups[index], line)
	}

	var gross int64
	for _, lines := range groups {
		next, discount, markup, name := gross, q.GroupDiscount, q.GroupMarkup, q.GroupName
		valid := true
		for _, line := range lines {
			if line.Issue != "" {
				valid = false
				break
			}
			available := math.MaxInt64 - next
			if line.Gross > available || line.printFee.Gross > available-line.Gross {
				line.Issue = texts.Get(ctx, "The total exceeds the supported limit.")
				valid = false
				break
			}
			next += line.Gross + line.printFee.Gross
			before := rates[line.TaxClassID].Line(line.OriginalUnitCents, line.Quantity)
			if saving := before.Gross - line.Gross; saving < 0 {
				markup -= saving
				name = line.groupName
			} else if saving > 0 {
				if saving > math.MaxInt64-discount {
					line.Issue = texts.Get(ctx, "The discount exceeds the supported limit.")
					valid = false
					break
				}
				discount += saving
				name = line.groupName
			}
		}
		if valid {
			gross, q.GroupDiscount, q.GroupMarkup, q.GroupName = next, discount, markup, name
			continue
		}
		for _, line := range lines {
			if line.Issue == "" {
				line.Issue = texts.Get(ctx, "Configuration excluded from the total. Check the other variants.")
			}
		}
	}
}

func loadVariantValues(ctx context.Context, lines []Line) error {
	var ids []int64
	for _, line := range lines {
		ids = append(ids, line.ValueIDs...)
	}
	if len(ids) == 0 {
		return nil
	}
	values, err := db.Table("catalog_option_values AS v").Join("catalog_options AS o", "o.id", "=", "v.option_id").
		Select("v.id", "v.name_en", "v.name AS base_name", "o.name AS base_axis").SelectRaw(shoplocale.Column("v", "name", "v.name", shoplocale.Current(ctx))+" AS name,"+shoplocale.Column("o", "name", "o.name", shoplocale.Current(ctx))+" AS axis, o.name_en AS axis_en").WhereIn("v.id", ids).Get[VariantValue](ctx)
	if err != nil {
		return err
	}
	byID := make(map[int64]VariantValue, len(values))
	for _, value := range values {
		byID[value.ID] = value
	}
	for i := range lines {
		line := &lines[i]
		for _, id := range line.ValueIDs {
			if value, ok := byID[id]; ok {
				line.VariantValues = append(line.VariantValues, value)
			}
		}
	}
	return nil
}
