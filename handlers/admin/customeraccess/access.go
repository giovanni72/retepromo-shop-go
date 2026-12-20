package customeraccess

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
)

func Store(r *web.Request) *web.Response {
	id, err := r.PathInt("customer")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	customer, err := model.Query[models.Customer]().WhereEq("active", true).Find(db.Writer(r), id)
	if err != nil {
		return web.Fail(err)
	}
	grant := adminaccess.IssueCustomerAccess(r, &customer)
	return web.Redirect("/customer-access/"+grant).WithStatus(303).WithHeader("Cache-Control", "no-store")
}
