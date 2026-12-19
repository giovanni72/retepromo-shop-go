package documents

import (
	"app/internal/shopdoc"
	"app/support/cart"
	"app/support/coupons"
	"app/support/fiscal"
	"app/support/shoplocale"
	"context"
	"fmt"
	"strconv"
	"strings"
)

func Lines(ctx context.Context, title, currency string, lines []cart.Line, totals cart.Totals) shopdoc.Document {
	d := shopdoc.Document{Title: title, Currency: currency, English: shoplocale.Current(ctx) == "en", Net: totals.Net, Tax: totals.Tax, Gross: totals.Gross}
	images := map[string][]byte{}
	for _, l := range lines {
		name := l.Name
		if d.English && l.NameEN != "" {
			name = l.NameEN
		}
		parts := []string{l.Code}
		for _, v := range l.VariantValues {
			value := v.Name
			if d.English && v.NameEN != "" {
				value = v.NameEN
			}
			parts = append(parts, value)
		}
		parts = append(parts, fmt.Sprintf("%s %g%%", shoplocale.Text(ctx, "IVA", "VAT"), float64(l.BasisPoints)/100))
		unitLabel := shoplocale.Text(ctx, "Unitario IVA inclusa", "Unit incl. VAT")
		if l.PriceMode == fiscal.Exclusive {
			unitLabel = shoplocale.Text(ctx, "Unitario IVA esclusa", "Unit excl. VAT")
		}
		parts = append(parts, unitLabel+" "+d.Amount(l.UnitCents))
		if l.Discount > 0 {
			parts = append(parts, "Coupon -"+d.Amount(l.Discount))
		}
		gross := l.Gross
		for _, p := range l.Prints {
			gross -= p.Gross
		}
		if _, ok := images[l.Image]; !ok && len(images) < 100 {
			images[l.Image] = ProductImage(ctx, l.Image)
		}
		d.Rows = append(d.Rows, shopdoc.Row{Name: name, Detail: strings.Join(parts, " · "), Quantity: strconv.Itoa(l.Quantity), Gross: gross, JPEG: images[l.Image]})
		for _, p := range l.Prints {
			detail := strings.TrimSpace(p.Position + " · " + p.Technique + " " + p.Format)
			if p.SetupGross == nil {
				d.Rows = append(d.Rows, shopdoc.Row{Name: shoplocale.Text(ctx, "Stampa e impianto", "Printing and setup"), Detail: detail, Gross: p.Gross})
				continue
			}
			d.Rows = append(d.Rows, shopdoc.Row{Name: shoplocale.Text(ctx, "Stampa", "Printing"), Detail: detail, Gross: p.Gross - *p.SetupGross})
			if *p.SetupGross > 0 {
				d.Rows = append(d.Rows, shopdoc.Row{Name: shoplocale.Text(ctx, "Impianto", "Setup"), Detail: detail, Gross: *p.SetupGross})
			}
		}
	}
	return d
}

func AddCoupon(d *shopdoc.Document, c *coupons.Applied, mode string) {
	if c == nil {
		return
	}
	tax := "IVA inclusa"
	if mode == fiscal.Exclusive {
		tax = "IVA esclusa"
	}
	title := "Sconto già applicato"
	if d.English {
		title = "Discount already applied"
		tax = "VAT included"
		if mode == fiscal.Exclusive {
			tax = "VAT excluded"
		}
	}
	d.Notes = append(d.Notes, fmt.Sprintf("Coupon %s · %s %s %s (%s)", c.Code, title, d.Currency, d.Amount(c.Discount), tax))
}
