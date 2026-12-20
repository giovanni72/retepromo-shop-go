package customeraccess

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/customerrecords"
	"app/support/operationlog"
)

func Show(r *web.Request) *web.Response {
	if r.Method != http.MethodGet {
		return web.Abort(405)
	}
	grant := r.PathValue("grant")
	access, ok := customerrecords.CheckAssistance(r, grant, true)
	if !ok {
		return web.Abort(403)
	}
	customer, err := model.Query[models.Customer]().WhereEq("active", true).WhereEq("access_version", access.Version).Find(db.Writer(r), access.CustomerID)
	if err != nil {
		return web.Fail(err)
	}
	r = r.WithContext(adminaccess.WithAssistance(r.Context(), access, services.From(r).ManagedShopID))
	if err := operationlog.CustomerAssistance(r, "customer_assistance_start", customer.ID); err != nil {
		return web.Fail(err)
	}
	if err := auth.LogoutCurrentDevice(r); err != nil {
		return web.Fail(err)
	}
	if err := customerrecords.Login(r, &customer); err != nil {
		return web.Fail(err)
	}
	r.Session().Put(customerrecords.AssistanceKey, grant)
	inertia.ClearHistory(r)
	return web.Redirect("/")
}
