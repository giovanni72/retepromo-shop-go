package suppliers

import (
	"app/support/adminaccess"
	"app/support/catalogimport"
	"app/support/offerpricing"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/sharedcatalog"
)

func Index(r *web.Request) *web.Response {
	c := sharedcatalog.Reader(r)
	if c == nil {
		return web.Abort(404)
	}
	f, err := r.Query[sharedcatalog.Filters]()
	if err != nil {
		return web.Fail(err)
	}
	if len(f.Search) > 300 || len(f.Supplier) > 96 || len(f.Category) > 500 || f.Brand < 0 {
		return web.Abort(422)
	}
	results, err := c.Browse(r, &f)
	if err != nil {
		return web.Abort(503)
	}
	ids := make([]int64, 0, len(results.Items))
	for _, item := range results.Items {
		ids = append(ids, item.ID)
	}
	version, err := offerpricing.Version(r)
	if err != nil {
		return web.Fail(err)
	}
	rules, err := offerpricing.Rules(r)
	if err != nil {
		return web.Fail(err)
	}
	supplier, offers, err := catalogimport.Selection(r, f.Supplier, ids)
	if err != nil {
		return web.Fail(err)
	}
	var products []int64
	for _, o := range offers {
		if o.Enabled && o.ProductID != nil {
			products = append(products, *o.ProductID)
		}
	}
	proposals, err := offerpricing.Proposals(r, products)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/Suppliers", inertia.Props{"filters": f, "catalog": results, "supplier": supplier, "offers": offers, "priceVersion": version, "priceRules": rules, "proposals": proposals})
}

type selection struct {
	Field          string                 `json:"field"`
	Original       int64                  `json:"original"`
	Product        int64                  `json:"product"`
	ProductVersion int64                  `json:"product_version"`
	Supplier       string                 `json:"supplier"`
	Revision       int64                  `json:"revision"`
	Version        int64                  `json:"version"`
	Automatic      bool                   `json:"automatic"`
	Confirm        bool                   `json:"confirm"`
	Changes        []catalogimport.Change `json:"changes"`
}

func (f *selection) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Supplier, rule.Required, rule.Max(96)), rule.Field(&f.Confirm, rule.Accepted))
}
func Update(r *web.Request) *web.Response {
	if sharedcatalog.Reader(r) == nil {
		return web.Abort(404)
	}
	input, err := r.Validate[selection]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Field != "" {
		if input.Field == "detach" || input.Field == "image" {
			if err = adminaccess.Require(r, adminaccess.MediaWrite); err != nil {
				return web.Fail(err)
			}
		}
		if err = catalogimport.EditLink(r, input.Supplier, input.Version, input.Original, input.Product, input.ProductVersion, input.Field); err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", "Scheda aggiornata")
		return web.RedirectRoute("catalog.suppliers", "supplier", input.Supplier)
	}
	if err = catalogimport.SelectOffers(r, input.Supplier, input.Revision, input.Version, input.Automatic, input.Changes); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Assortimento salvato")
	return web.RedirectRoute("catalog.suppliers", "supplier", input.Supplier)
}
