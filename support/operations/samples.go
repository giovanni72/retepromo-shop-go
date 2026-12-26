package operations

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/db"

	"app/support/cart"
	"app/support/catalog"
	"app/support/checkout"
)

type ProductChoice struct {
	ProductID int64  `json:"product_id"`
	VariantID int64  `json:"variant_id"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	Minimum   int    `json:"minimum"`
	Packs     int    `json:"packs"`
	Stock     *int   `json:"stock"`
}

func choices() *db.Query {
	return db.Table("catalog_products AS p").LeftJoin("catalog_variants AS v", "p.id", "=", "v.product_id").
		WhereIn("p.id", catalog.PublicProducts.Select("id")).WhereRaw("(v.active OR v.id IS NULL)").
		SelectRaw(`p.id AS product_id, COALESCE(v.id,0) AS variant_id,p.name, COALESCE(v.sku,p.model) AS code,
 ((p.minimum_quantity+p.packs-1)/p.packs)*p.packs AS minimum, p.packs,
 CASE WHEN p.manage_stock THEN COALESCE(v.stock,p.stock) END AS stock`)
}

func SearchChoices(ctx context.Context, query string) ([]ProductChoice, error) {
	q := choices()
	if query != "" {
		term := catalog.ContainsPattern(query)
		q = q.WhereRaw("(p.name ILIKE ? ESCAPE '!' OR p.model ILIKE ? ESCAPE '!' OR v.sku ILIKE ? ESCAPE '!')", term, term, term)
	}
	return q.OrderByDesc("p.id").OrderBy("v.id").Limit(25).Get[ProductChoice](ctx)
}

func representatives(ctx context.Context) ([]ProductChoice, error) {
	q := choices().WhereRaw("(NOT p.manage_stock OR COALESCE(v.stock,p.stock)>=((p.minimum_quantity+p.packs-1)/p.packs)*p.packs)")
	promo := catalog.CurrentPromotions(ctx, db.Table("catalog_products")).Select("id")
	queries := []*db.Query{
		q.WhereNull("v.id"), q.WhereNotNull("v.id"),
		q.WhereRaw("(p.minimum_quantity>1 OR p.packs>1)"),
		q.WhereIn("p.id", promo).WhereRaw("(p.promotion_mode<>'variant' OR v.special_cents<v.price_cents)"),
		q.WhereRaw("COALESCE(v.price_cents,p.price_cents)=0"),
	}
	var products []ProductChoice
	seen := map[cart.ItemKey]bool{}
	for _, query := range queries {
		rows, err := query.OrderByDesc("p.id").OrderBy("v.id").Limit(2).Get[ProductChoice](ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			key := cart.ItemKey{ProductID: row.ProductID, VariantID: row.VariantID}
			if !seen[key] {
				products = append(products, row)
				seen[key] = true
			}
		}
	}
	return products, nil
}

type Sample struct {
	Failure   string       `json:"failure,omitempty"`
	Code      string       `json:"code"`
	Country   string       `json:"country"`
	Quantity  int          `json:"quantity"`
	Variant   bool         `json:"variant"`
	Promotion bool         `json:"promotion"`
	Goods     int64        `json:"goods,string"`
	Shipping  string       `json:"shipping"`
	Fee       int64        `json:"fee,string"`
	Payments  []string     `json:"payments"`
	Total     *cart.Totals `json:"total,omitempty"`
}

func (r *PurchaseReport) sampleCarts(ctx context.Context, sim *checkout.Simulation) error {
	products, err := representatives(ctx)
	if err != nil {
		return err
	}
	passed := 0
	countries := slices.Clone(sim.Coverage.Countries)
	if i := slices.Index(countries, sim.Settings.Country); i > 0 {
		countries[0], countries[i] = countries[i], countries[0]
	}
	// Bound work independently of the size of the shop's catalogue and country list.
	const maxSamples, maxProbes = 120, 180
	for i, country := range countries {
		if i >= 40 {
			r.Stale = true
			break
		}
		for _, m := range sim.MethodsFor(country) {
			probes, err := sim.Boundaries(ctx, country, m)
			if err != nil {
				return err
			}
			if len(r.Details.Probes)+len(probes) > maxProbes {
				r.Stale = true
				break
			}
			r.Details.Probes = append(r.Details.Probes, probes...)
		}
		for _, p := range products {
			if len(r.Details.Samples) >= maxSamples {
				r.Stale = true
				break
			}
			item := cart.Item{ID: 1, ProductID: p.ProductID, VariantID: p.VariantID, Quantity: p.Minimum}
			goods, err := cart.QuoteItems(ctx, []cart.Item{item}, country, cart.QuoteTerms{})
			if err != nil {
				return err
			}
			line := goods.Lines[0]
			row := Sample{Country: country, Code: p.Code, Quantity: p.Minimum, Variant: p.VariantID != 0, Promotion: line.CatalogueUnitCents > line.OriginalUnitCents, Goods: goods.Totals.Gross}

			if line.Issue != "" {
				row.Failure = "item"
				r.Details.Samples = append(r.Details.Samples, row)
				continue
			}
			first, err := sim.Price(ctx, goods, checkout.Selection{})
			if err != nil {
				return err
			}
			if len(first.Shipping) == 0 {
				row.Failure = "shipping"
				r.Details.Samples = append(r.Details.Samples, row)
				continue
			}

			for j, ship := range first.Shipping {
				if len(r.Details.Samples) >= maxSamples {
					r.Stale = true
					break
				}
				q := first
				if j > 0 {
					q, err = sim.Price(ctx, goods, checkout.Selection{ShippingID: ship.ID})
					if err != nil {
						return err
					}
				}
				row.Shipping, row.Fee, row.Total, row.Payments = ship.Name, ship.Fee.Gross, q.Totals, nil
				for _, pay := range q.Payment {
					row.Payments = append(row.Payments, pay.Name)
				}
				if q.Totals != nil {
					passed++
					row.Failure = ""
				} else {
					row.Failure = "payment"
				}
				r.Details.Samples = append(r.Details.Samples, row)
			}

		}
		// Exercise the real zero-merchandise path, including any shipping due.
		empty := cart.Quote{Country: country}
		zero, err := sim.Price(ctx, empty, checkout.Selection{})
		if err != nil {
			return err
		}
		for _, ship := range zero.Shipping {
			if len(r.Details.Probes) >= maxProbes {
				r.Stale = true
				break
			}
			q, err := sim.Price(ctx, empty, checkout.Selection{ShippingID: ship.ID})
			if err != nil {
				return err
			}
			r.Details.Probes = append(r.Details.Probes, checkout.Probe{Country: country, Method: ship.Name, Kind: "zero", Fee: ship.Fee.Gross, Allowed: q.Totals != nil})
		}
	}
	if attempted := len(r.Details.Samples); attempted > 0 {
		r.check("samples", passed == attempted, fmt.Sprintf("%d / %d", passed, attempted))
	}
	if r.Stale {
		r.add("partial", "info", "")
	}
	return nil
}
