package cart

import (
	"context"

	"go.laravel.com/db"

	protocol "app/internal/configprotocol"
	"app/support/catalog"
	"app/support/customergroups"
	"app/support/customization"
	"app/support/fiscal"
)

// These observations live only for the comparison inside the cart write transaction.
type addition struct {
	product  int64
	verified bool
	offers   map[ItemKey]Merchandise
	classID  int64
	tariff   fiscal.Tariff
}

// InsertConfiguration requires the caller's cart, product and fiscal locks.
// Keep the request order for insertion but lock variants in a stable order.
func (c Cart) InsertConfiguration(ctx context.Context, country string, lines []Item, plan PrintPlan) (Quote, string, error) {
	if len(lines) == 0 {
		return Quote{}, "", ErrUnavailable
	}
	product := lines[0].ProductID
	ids := make([]int64, 0, len(lines))
	quantities := make(map[int64]int, len(lines))
	for _, line := range lines {
		if line.ProductID != product || line.ConfigurationID != lines[0].ConfigurationID {
			return Quote{}, "", ErrUnavailable
		}
		ids = append(ids, line.VariantID)
		quantities[line.VariantID] = line.Quantity
	}
	variants, err := merchandiseQuery(ctx, true).WhereEq("p.id", product).WhereIn("v.id", ids).OrderBy("v.id").SharedLock().Get[Merchandise](ctx)
	if err != nil {
		return Quote{}, "", err
	}
	if len(variants) != len(lines) {
		return Quote{}, "", ErrUnavailable
	}
	added := addition{product: product, offers: make(map[ItemKey]Merchandise, len(lines)), classID: variants[0].TaxClassID}
	added.tariff, err = fiscal.Resolve(ctx, added.classID, country)
	if err != nil {
		return Quote{}, "", err
	}
	revisions := make([]protocol.Variant, 0, len(lines))
	promos, err := catalog.ActivePromotions(ctx, []int64{product})
	if err != nil {
		return Quote{}, "", err
	}
	for _, v := range variants {
		v.Promotion = promos[product]
		added.offers[ItemKey{product, v.VariantID}] = v
		revisions = append(revisions, protocol.Variant{ID: v.VariantID, Revision: v.VariantRevision})
	}
	group, err := customergroups.Schedule(ctx, c.CustomerID)
	if err != nil {
		return Quote{}, "", err
	}
	rows := make([]db.Values, 0, len(lines))
	for _, line := range lines {
		offer := added.offers[line.Key()]
		if issue := offer.CheckQuantity(ctx, line.Quantity); issue != "" {
			return Quote{}, "", catalog.Invalid("quantity", issue)
		}
		values := offer.itemValues(line.Quantity, added.tariff, group)
		values["cart_id"], values["product_id"], values["variant_id"] = c.ID, product, line.VariantID
		values["configuration_id"], values["print_choices"] = line.ConfigurationID, line.PrintChoices
		rows = append(rows, values)
	}
	if err := Items.Insert(ctx, rows...); err != nil {
		return Quote{}, "", err
	}
	// Compare before cart-wide coupons, including existing quantities for discounts.
	c.CouponCode, c.CouponID = nil, nil
	plan.added = &added
	quote, err := c.QuotePrepared(ctx, country, plan)
	if err != nil {
		return Quote{}, "", err
	}
	// Printed runs have already compared this catalog under the transaction
	// locks. A neutral supply may not have required a print calculation.
	snapshot := plan.catalogs[product]
	if !added.verified {
		snapshot, err = customization.Snapshot(ctx, product)
		if err != nil {
			return Quote{}, "", err
		}
	}
	return quote, customization.Revision(snapshot, quantities, revisions), nil
}
