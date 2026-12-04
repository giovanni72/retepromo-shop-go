package cart

import (
	"context"
	"errors"

	"app/support/customergroups"
	"app/support/fiscal"
)

func (o Owner) QuantitySchedule(ctx context.Context) (customergroups.Group, error) {
	if o.CustomerID != 0 {
		return customergroups.Schedule(ctx, &o.CustomerID)
	}
	return customergroups.Schedule(ctx, nil)
}

func (o Owner) PreviewUnit(ctx context.Context, group customergroups.Group, productID int64, addition int, unit int64, tariff fiscal.Tariff) (*fiscal.Totals, error) {
	if len(group.Tiers) == 0 {
		return nil, nil
	}
	tier, err := o.previewTier(ctx, group, productID, addition)
	if err != nil || tier.BasisPoints == 0 {
		return nil, err
	}
	totals := tariff.Line(tier.Unit(unit), 1)
	return &totals, nil
}

func (o Owner) previewTier(ctx context.Context, group customergroups.Group, productID int64, addition int) (customergroups.Tier, error) {
	current, err := o.Find(ctx, false)
	if err != nil {
		return customergroups.Tier{}, err
	}
	if o.CustomerID != 0 && o.GuestToken != "" {
		guest, err := (Owner{GuestToken: o.GuestToken}).Find(ctx, false)
		if err != nil {
			return customergroups.Tier{}, err
		}
		if guest.ID != 0 {
			source, err := Items.WhereEq("cart_id", guest.ID).Get[Item](ctx)
			if err != nil {
				return customergroups.Tier{}, err
			}
			combined, err := projectMergedItems(ctx, current.ID, source)
			if err != nil && !errors.Is(err, ErrMergeLimit) {
				return customergroups.Tier{}, err
			}
			if err == nil {
				quantity := int64(addition)
				for key, item := range combined {
					if key.ProductID == productID {
						quantity += int64(item.Quantity)
					}
				}
				return group.TierFor(quantity), nil
			}
		}
	}
	if current.ID == 0 {
		return group.TierFor(int64(addition)), nil
	}
	existing, err := Items.WhereEq("cart_id", current.ID).WhereEq("product_id", productID).Sum[int64](ctx, "quantity")
	return group.TierFor(int64(addition) + existing), err
}
