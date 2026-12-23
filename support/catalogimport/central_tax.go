package catalogimport

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/lang"
)

var activeTaxClasses = db.Table("catalog_tax_classes AS c").
	Join("catalog_tax_rates AS r", "r.id", "=", "c.rate_id").
	WhereEq("c.active", true).WhereEq("r.active", true)

var ErrTaxClassMatch = errors.New("nessuna corrispondenza fiscale univoca")

// The central and shop databases allocate class and rate IDs independently.
type CentralTaxClass struct {
	Name        string `json:"name"`
	BasisPoints int64  `json:"basis_points"`
}

func (tax CentralTaxClass) localID(ctx context.Context) (*int64, error) {
	ids, err := activeTaxClasses.WhereRaw("lower(btrim(c.name)) = lower(btrim(?))", tax.Name).
		WhereEq("r.basis_points", tax.BasisPoints).SharedLock().Limit(2).Pluck[int64](ctx, "c.id")
	if err != nil {
		return nil, err
	}
	if len(ids) != 1 {
		return nil, ErrTaxClassMatch
	}
	return &ids[0], nil
}

func (tax CentralTaxClass) ImportWarning(ctx context.Context) string {
	return fmt.Sprintf(lang.Get(ctx, "Product not imported. In Settings → Taxes, check that there is only one active class “%s” with an active rate of %d.%02d%%. Set it up and try again."), tax.Name, tax.BasisPoints/100, tax.BasisPoints%100)
}
