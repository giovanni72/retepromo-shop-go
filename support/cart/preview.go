package cart

import (
	"context"
	"errors"

	"app/support/catalog"
	"app/support/customergroups"
	"app/support/fiscal"
	"app/support/shoplocale"
)

func (o Owner) QuantitySchedule(ctx context.Context) (customergroups.Group, error) {
	if o.CustomerID != 0 {
		return customergroups.Schedule(ctx, &o.CustomerID)
	}
	return customergroups.Schedule(ctx, nil)
}

func (o Owner) PreviewUnit(ctx context.Context, group customergroups.Group, productID int64, addition int, unit, variantID int64, promo catalog.Promotion, tariff fiscal.Tariff) (*fiscal.Totals, error) {
	if len(group.Tiers) == 0 {
		return nil, nil
	}
	existing, err := o.QuantityForPreview(ctx, group, productID)
	tier := group.TierFor(existing + int64(addition))
	if err != nil || tier.BasisPoints == 0 {
		return nil, err
	}
	price, valid := promo.Unit(unit, variantID, tier)
	if _, ok := tariff.CheckedLine(price, addition); !valid || !ok {
		return nil, catalog.Invalid("quantity", shoplocale.Text(ctx, "Il totale della riga supera il limite supportato.", "The line total exceeds the supported limit."))
	}
	if price == promo.Price(unit, variantID) {
		return nil, nil
	}
	totals := tariff.Line(price, 1)
	return &totals, nil
}

// QuantityForPreview includes items that would be merged from the guest cart.
func (o Owner) QuantityForPreview(ctx context.Context, group customergroups.Group, productID int64) (int64, error) {
	if len(group.Tiers) == 0 {
		return 0, nil
	}
	items, err := o.previewItems(ctx)
	if errors.Is(err, ErrMergeLimit) {
		current, err := o.Find(ctx, false)
		if err != nil || current.ID == 0 {
			return 0, err
		}
		return Items.WhereEq("cart_id", current.ID).WhereEq("product_id", productID).Sum[int64](ctx, "quantity")
	}
	var total int64
	for key, item := range items {
		if key.ProductID == productID {
			total += int64(item.Quantity)
		}
	}
	return total, err
}

// ConfigurationCapacity reports the cart as it would be after the guest cart is merged.
func (o Owner) ConfigurationCapacity(ctx context.Context, productID int64) (remaining int, quantities map[int64]int, err error) {
	items, err := o.previewItems(ctx)
	if err != nil {
		return 0, nil, err
	}
	quantities = make(map[int64]int)
	for key, item := range items {
		if key.ProductID == productID {
			quantities[key.VariantID] += item.Quantity
		}
	}
	return ItemLimit - len(items), quantities, nil
}

func (o Owner) previewItems(ctx context.Context) (map[ConfiguredKey]Item, error) {
	current, err := o.Find(ctx, false)
	if err != nil {
		return nil, err
	}
	var source []Item
	if o.CustomerID != 0 && o.GuestToken != "" {
		guest, err := (Owner{GuestToken: o.GuestToken}).Find(ctx, false)
		if err != nil {
			return nil, err
		}
		if guest.ID != 0 {
			source, err = Items.WhereEq("cart_id", guest.ID).Get[Item](ctx)
			if err != nil {
				return nil, err
			}
		}
	}
	if current.ID == 0 && len(source) == 0 {
		return nil, nil
	}
	return projectMergedItems(ctx, current.ID, source)
}
