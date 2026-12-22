package productcolumns

import (
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
)

func Update(r *web.Request) *web.Response {
	var input struct {
		Hidden *[]string `json:"hidden"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Hidden == nil {
		return web.Invalid("hidden", lang.Get(r, "Indicates the columns to hide."))
	}
	if err := adminaccess.SaveProductColumns(r, models.CurrentUser(r), *input.Hidden, services.From(r).ConfiguratorReady(r)); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
