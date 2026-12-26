package cart

import (
	"context"

	texts "app/resources/translations"
	"app/support/coupons"
	"app/support/fiscal"
)

func applyCoupon(ctx context.Context, quote *Quote, coupon coupons.Coupon, rates map[int64]fiscal.Tariff, previous map[ConfiguredKey]Line) {
	discount, shares := couponShares(quote.Lines, coupon, previous)
	if discount == 0 && previous == nil {
		quote.CouponError = texts.Get(ctx, "This coupon does not apply to these items.")
		return
	}
	for i := range quote.Lines {
		line := &quote.Lines[i]
		if line.Issue != "" {
			continue
		}
		line.Discount = shares[i]
		totals := Totals(rates[line.TaxClassID].Line(line.UnitCents*int64(line.Quantity)-shares[i], 1))
		line.Totals = &totals
	}
	quote.Coupon = &coupons.Applied{ID: coupon.ID, Code: coupon.Code, Revision: coupon.Revision, Kind: coupon.Kind, Value: coupon.Value, Discount: discount}
}

func couponShares(lines []Line, coupon coupons.Coupon, previous map[ConfiguredKey]Line) (int64, []int64) {
	// Preserve the original cents even when rounding gave an eligible line a zero share.
	if discount, shares := originalShares(lines, previous); shares != nil {
		return discount, shares
	}
	amounts := make([]int64, len(lines))
	var base int64
	for i, line := range lines {
		if line.Issue != "" || (line.CouponExcluded != nil && *line.CouponExcluded) {
			continue
		}
		amounts[i] = line.UnitCents * int64(line.Quantity)
		base += amounts[i]
	}
	discount := coupon.Discount(base)
	return discount, coupons.Allocate(amounts, base, discount)
}

func originalShares(lines []Line, previous map[ConfiguredKey]Line) (int64, []int64) {
	if len(previous) == 0 || len(previous) != len(lines) {
		return 0, nil
	}
	shares := make([]int64, len(lines))
	var discount int64
	for i, line := range lines {
		old, ok := previous[line.ConfiguredKey()]
		if !ok || line.Issue != "" || old.UnitCents != line.UnitCents || old.Quantity != line.Quantity || old.PriceMode != line.PriceMode {
			return 0, nil
		}
		if old.CouponExcluded != nil && line.CouponExcluded != nil && *old.CouponExcluded != *line.CouponExcluded {
			return 0, nil
		}
		shares[i] = old.Discount
		discount += old.Discount
	}
	return discount, shares
}
