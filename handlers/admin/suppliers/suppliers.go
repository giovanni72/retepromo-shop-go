package suppliers

import (
	"app/support/adminaccess"
	"app/support/catalogimport"
	"app/support/offerpricing"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"io"
	"strconv"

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
	Brand          int64                  `json:"brand"`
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
	if input.Field == "categories" || input.Field == "brands" || input.Field == "colors" {
		permission := adminaccess.BrandsWrite
		if input.Field == "categories" {
			permission = adminaccess.CategoriesWrite
		}
		if err = adminaccess.Require(r, permission); err != nil {
			return web.Fail(err)
		}
		if err = catalogimport.ImportTerms(r, input.Supplier, input.Field, input.Brand); err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", "Importazione dal catalogo centrale completata")
		return web.RedirectRoute("catalog.suppliers", "supplier", input.Supplier, "brand", input.Brand)
	}
	for _, change := range input.Changes {
		if change.Hidden != nil {
			if err = adminaccess.Require(r, adminaccess.MediaWrite); err != nil {
				return web.Fail(err)
			}
			break
		}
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

func Thumbnail(r *web.Request) *web.Response {
	c := sharedcatalog.Reader(r)
	rev, e1 := strconv.ParseInt(r.PathValue("revision"), 10, 64)
	id, e2 := strconv.ParseInt(r.PathValue("original"), 10, 64)
	digest := r.PathValue("digest")
	if c == nil || e1 != nil || e2 != nil || rev <= 0 || id <= 0 || len(digest) != 64 {
		return web.Abort(404)
	}
	items, err := c.Batch(r, rev, []int64{id})
	if err != nil || !items[id].ShowsThumbnail(digest) {
		return web.Abort(404)
	}
	data, mime, err := c.Image(r, rev, id, digest)
	if err != nil {
		return web.Abort(404)
	}
	return web.Stream(func(w io.Writer) error { _, err := w.Write(data); return err }).WithHeader("Content-Type", mime).WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Cache-Control", "private, max-age=300")
}
