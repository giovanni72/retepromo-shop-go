package documents

import (
	"app/internal/shopdoc"
	texts "app/resources/translations"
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
	d.Labels = map[string]string{}
	labels := texts.Localized(ctx, "storefront", shoplocale.Current(ctx))
	for _, key := range []string{"Description", "Qty", "Gross", "Net", "Total", "Discount already applied", "VAT included", "VAT excluded", "VAT", "Unit incl. VAT", "Unit excl. VAT", "Printing and setup", "Printing", "Setup"} {
		if s := labels[key]; s != "" {
			d.Labels[key] = s
		}
	}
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
		parts = append(parts, fmt.Sprintf("%s %g%%", d.Text("IVA", "VAT"), float64(l.BasisPoints)/100))
		unitLabel := d.Text("Unitario IVA inclusa", "Unit incl. VAT")
		if l.PriceMode == fiscal.Exclusive {
			unitLabel = d.Text("Unitario IVA esclusa", "Unit excl. VAT")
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
				d.Rows = append(d.Rows, shopdoc.Row{Name: d.Text("Stampa e impianto", "Printing and setup"), Detail: detail, Gross: p.Gross})
				continue
			}
			d.Rows = append(d.Rows, shopdoc.Row{Name: d.Text("Stampa", "Printing"), Detail: detail, Gross: p.Gross - *p.SetupGross})
			if *p.SetupGross > 0 {
				d.Rows = append(d.Rows, shopdoc.Row{Name: d.Text("Impianto", "Setup"), Detail: detail, Gross: *p.SetupGross})
			}
		}
	}
	return d
}

func AddCoupon(d *shopdoc.Document, c *coupons.Applied, mode string) {
	if c == nil {
		return
	}
	tax := d.Text("IVA inclusa", "VAT included")
	if mode == fiscal.Exclusive {
		tax = d.Text("IVA esclusa", "VAT excluded")
	}
	title := d.Text("Sconto già applicato", "Discount already applied")
	d.Notes = append(d.Notes, fmt.Sprintf("Coupon %s · %s %s %s (%s)", c.Code, title, d.Currency, d.Amount(c.Discount), tax))
}
