package catalogreferences

import (
	"context"
	"net/http"

	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
)

type CategoryTemplate struct{}

func (CategoryTemplate) Store(r *web.Request) *web.Response {
	if !services.From(r).Managed {
		return web.Abort(http.StatusNotFound)
	}
	nodes, err := services.From(r).Central.Categories(r)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	result, err := operationlog.TransactionValue(r, func(ctx context.Context) (catalog.CopyResult, error) {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.CategoriesWrite); err != nil {
			return catalog.CopyResult{}, err
		}
		return catalog.CopyCategories(ctx, nodes)
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(Categories.path()).With("category_copy", map[string]any{"added": result.Added, "existing": result.Existing, "skipped": result.Skipped})
}
