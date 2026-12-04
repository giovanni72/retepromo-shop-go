package products

import (
	"strings"

	"go.laravel.com/web"

	"app/support/catalog"
)

func Related(r *web.Request) *web.Response {
	var filter struct {
		Search    string `json:"q"`
		ProductID int64  `json:"product_id"`
	}
	if err := r.QueryInto(&filter); err != nil {
		return web.Fail(err)
	}
	filter.Search = strings.TrimSpace(filter.Search)
	if len([]rune(filter.Search)) > 120 {
		return web.Abort(400)
	}
	candidates, err := catalog.RelatedCandidates(r, filter.ProductID, filter.Search)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(candidates).WithHeader("Cache-Control", "no-store")
}
