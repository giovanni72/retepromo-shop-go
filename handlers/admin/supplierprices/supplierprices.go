package supplierprices

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/sharedcatalog"
	"app/support/catalog"
	"app/support/offerpricing"
)

type settings struct {
	Supplier  string              `json:"supplier"`
	Version   int64               `json:"version"`
	Automatic bool                `json:"automatic"`
	Confirm   bool                `json:"confirm"`
	Prices    []offerpricing.Rule `json:"prices"`
}

func (f *settings) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Supplier, rule.Required, rule.Max(96)), rule.Field(&f.Confirm, rule.Accepted))
}
func Update(r *web.Request) *web.Response {
	c := sharedcatalog.Reader(r)
	if c == nil {
		return web.Abort(404)
	}
	f, err := r.Validate[settings]()
	if err != nil {
		return web.Fail(err)
	}
	rev, err := c.Latest(r, f.Supplier)
	if err != nil {
		return web.Abort(503)
	}
	if rev == 0 || f.Prices == nil {
		return web.Abort(422)
	}
	err = offerpricing.Save(r, f.Version, f.Supplier, f.Automatic, f.Prices)
	if errors.Is(err, offerpricing.ErrRule) {
		return web.Fail(catalog.Invalid("prices", "Controlla ambiti, importi e soglie. Ogni regola deve iniziare da una unità."))
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Regole salvate. Ricalcolo alla prossima sincronizzazione.")
	return web.RedirectRoute("catalog.suppliers", "supplier", f.Supplier)
}

type approval struct {
	Supplier  string `json:"supplier"`
	Product   int64  `json:"product"`
	Variant   int64  `json:"variant"`
	Signature string `json:"signature"`
	Below     bool   `json:"below"`
	Confirm   bool   `json:"confirm"`
}

func (f *approval) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Supplier, rule.Required, rule.Max(96)), rule.Field(&f.Signature, rule.Required, rule.Max(64)), rule.Field(&f.Confirm, rule.Accepted))
}
func Store(r *web.Request) *web.Response {
	if sharedcatalog.Reader(r) == nil {
		return web.Abort(404)
	}
	f, err := r.Validate[approval]()
	if err != nil {
		return web.Fail(err)
	}
	if f.Product <= 0 || f.Variant < 0 {
		return web.Abort(422)
	}
	err = offerpricing.Approve(r, offerpricing.Key{ProductID: f.Product, VariantID: f.Variant}, f.Signature, f.Below)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Prezzo approvato")
	return web.RedirectRoute("catalog.suppliers", "supplier", f.Supplier)
}
