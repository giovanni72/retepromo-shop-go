package cart

import (
	"context"

	"app/support/coupons"
	"app/support/fiscal"
	"app/support/shoplocale"
)

func applyCoupon(ctx context.Context, quote *Quote, coupon coupons.Coupon, rates map[int64]fiscal.Tariff, retained bool) {
	amounts := make([]int64, len(quote.Lines))
	var base int64
	for i, line := range quote.Lines {
		if line.Issue != "" || line.excludeCoupon {
			continue
		}
		amounts[i] = line.UnitCents * int64(line.Quantity)
		base += amounts[i]
	}
	discount := coupon.Discount(base)
	if discount == 0 && !retained {
		quote.CouponError = shoplocale.Text(ctx, "Il coupon non dà diritto a uno sconto su questi articoli.", "This coupon does not apply to these items.")
		return
	}
	shares := coupons.Allocate(amounts, base, discount)
	quote.Totals = Totals{}
	for i := range quote.Lines {
		line := &quote.Lines[i]
		if line.Issue != "" {
			continue
		}
		line.Discount = shares[i]
		totals := Totals(rates[line.TaxClassID].Line(line.UnitCents*int64(line.Quantity)-shares[i], 1))
		line.Totals = &totals
		quote.Totals.Net += totals.Net
		quote.Totals.Tax += totals.Tax
		quote.Totals.Gross += totals.Gross
	}
	quote.Coupon = &coupons.Applied{ID: coupon.ID, Code: coupon.Code, Revision: coupon.Revision, Kind: coupon.Kind, Value: coupon.Value, Discount: discount}
}
