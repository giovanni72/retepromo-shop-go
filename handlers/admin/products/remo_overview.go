package products

import (
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
)

type RemoOverview struct{ CountOnly bool }
type RemoReferences struct{}

type productCounts struct {
	Total         int64  `json:"total"`
	Uncategorized int64  `json:"uncategorized"`
	Unpictured    int64  `json:"unpictured"`
	Depleted      int64  `json:"depleted"`
	Drafts        int64  `json:"drafts"`
	Unprinted     *int64 `json:"unprinted,omitempty"`
}

func overview(r *web.Request, f filters, printing bool) (productCounts, error) {
	query, err := filteredProducts(r, f)
	if err != nil {
		return productCounts{}, err
	}
	query = query.SelectRaw("count(*) AS total").
		SelectRaw("count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM catalog_product_categories c WHERE c.product_id=p.id)) AS uncategorized").
		SelectRaw("count(*) FILTER (WHERE " + missingImage + ") AS unpictured").
		SelectRaw("count(*) FILTER (WHERE " + depleted + ") AS depleted").
		SelectRaw("count(*) FILTER (WHERE p.status='draft') AS drafts")
	if printing {
		query = query.SelectRaw("count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM product_print_codes pc WHERE pc.product_id=p.id)) AS unprinted")
	} else {
		query = query.SelectRaw("NULL::bigint AS unprinted")
	}
	return query.First[productCounts](r)
}

func (o RemoOverview) Index(r *web.Request) *web.Response {
	settings, err := preferences(r)
	if err != nil {
		return web.Fail(err)
	}
	if !settings.Enabled {
		return web.Abort(403)
	}
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	printing := services.From(r).ConfiguratorReady(r)
	if f.applyPlan(r, shopmodules.ProductPlan{}) != nil || !f.parseComparisons() || !printing && f.PrintCodeID != 0 {
		return web.Abort(422)
	}
	if o.CountOnly {
		query, err := filteredProducts(r, f)
		if err != nil {
			return web.Fail(err)
		}
		total, err := query.Count(r)
		if err != nil {
			return web.Fail(err)
		}
		return web.JSON(map[string]int{"total": total})
	}
	counts, err := overview(r, f, printing)
	if err != nil {
		return web.Fail(err)
	}
	var matchCategories, matchPrint bool
	access := adminaccess.Current(r)
	if access.Has(adminaccess.ProductsBulk) {
		if counts.Uncategorized > 0 {
			leaves, err := catalog.ActiveCategoryLeaves(r)
			if err != nil {
				return web.Fail(err)
			}
			matchCategories = len(leaves) > 0
		}
		if counts.Unprinted != nil && *counts.Unprinted > 0 && access.Has(adminaccess.ProductsWrite) {
			codes, err := printCodes(r)
			if err != nil {
				return web.Fail(err)
			}
			if len(codes) > 0 {
				f.PrintCodeID = -1
				eligible, err := filteredProducts(r, f)
				if err != nil {
					return web.Fail(err)
				}
				matchPrint, err = eligible.WhereRaw(printable).Exists(r)
				if err != nil {
					return web.Fail(err)
				}
			}
		}
	}
	return web.JSON(map[string]any{"counts": counts, "match_categories": matchCategories, "match_print": matchPrint})
}

func (RemoReferences) Index(r *web.Request) *web.Response {
	settings, err := preferences(r)
	if err != nil {
		return web.Fail(err)
	}
	if !settings.Enabled {
		return web.Abort(403)
	}
	choices, err := productReferences(r, services.From(r).ConfiguratorReady(r))
	if err != nil {
		return web.Fail(err)
	}
	delete(choices, "taxClasses")
	return web.JSON(choices)
}
