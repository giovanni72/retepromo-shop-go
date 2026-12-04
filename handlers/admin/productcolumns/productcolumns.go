package productcolumns

import (
	"go.laravel.com/web"

	"app/models"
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
		return web.Invalid("hidden", "Indica le colonne da nascondere.")
	}
	if err := adminaccess.SaveProductColumns(r, models.CurrentUser(r), *input.Hidden); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
