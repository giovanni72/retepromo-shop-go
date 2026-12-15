package services

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"

	"app/internal/shopmodules"
	"app/support/catalog"
	"app/support/catalogimport"
)

type CentralCatalog struct {
	Client  *shopmodules.CentralClient
	Source  catalogimport.CentralSource
	Context func(context.Context) context.Context
}

func (s *Services) CentralEnabled() bool {
	return s.Managed && s.ModuleCentral != nil && s.Central != nil && (s.CatalogAssigned == nil || s.CatalogAssigned())
}

type CentralRow struct {
	ID         int64  `json:"id"`
	Model      string `json:"model"`
	Name       string `json:"name"`
	PriceCents int64  `json:"price_cents"`
	LocalID    int64  `json:"local_id"`
}

const CentralPage = 25

// Start from the central application scope without inheriting a tenant transaction or identity.
func (c *CentralCatalog) read(parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	stop := context.AfterFunc(parent, cancel)
	return c.Context(ctx), func() { stop(); cancel() }
}

func (s *Services) Offers(ctx context.Context, search string, after int64) ([]CentralRow, bool, error) {
	if !s.CentralEnabled() {
		return nil, false, shopmodules.ErrCentral
	}
	central, done := s.Central.read(ctx)
	defer done()
	q := catalog.PublicProducts.Where("id", ">", after)
	if search != "" {
		pattern := catalog.ContainsPattern(search)
		q = q.WhereRaw("(name ILIKE ? OR model ILIKE ?)", pattern, pattern)
	}
	rows, err := q.Select("id", "name", "model", "price_cents").OrderBy("id").Limit(CentralPage + 1).Get[CentralRow](central)
	if err != nil {
		return nil, false, err
	}
	more := len(rows) > CentralPage
	if more {
		rows = rows[:CentralPage]
	}
	if len(rows) == 0 {
		return []CentralRow{}, false, nil
	}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	links, err := db.Table("catalog_central_links").WhereIn("central_id", ids).SelectRaw("central_id AS id, product_id AS local_id").Get[CentralRow](ctx)
	if err != nil {
		return nil, false, err
	}
	for _, link := range links {
		for i, r := range rows {
			if r.ID == link.ID {
				rows[i].LocalID = link.LocalID
			}
		}
	}
	return rows, more, nil
}

func (s *Services) Offer(ctx context.Context, id int64, markup int) (catalogimport.CentralProduct, error) {
	if !s.CentralEnabled() {
		return catalogimport.CentralProduct{}, shopmodules.ErrCentral
	}
	central, done := s.Central.read(ctx)
	defer done()
	p, err := s.Central.Source.Export(central, id)
	if err != nil {
		return p, err
	}
	fields := []*string{&p.Item.Price}
	for i := range p.Item.Variants {
		fields = append(fields, &p.Item.Variants[i].Price)
	}
	input := shopmodules.Pricing{Markup: markup}
	for _, field := range fields {
		cents, ok := catalog.PriceCents(*field)
		if !ok {
			return p, shopmodules.ErrCentral
		}
		input.Cents = append(input.Cents, cents)
	}
	amounts, err := s.ModuleCentral.Prices(ctx, input)
	if err != nil {
		return p, err
	}
	for i, v := range amounts {
		*fields[i] = fmt.Sprintf("%d.%02d", v/100, v%100)
	}
	return p, nil
}
