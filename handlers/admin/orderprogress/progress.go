package orderprogress

import (
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/checkout"
)

func Index(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	pickup, err := checkout.Orders.WhereEq("id", id).SelectRaw(checkout.PickupOrder).First[bool](r)
	if err != nil {
		return web.Fail(err)
	}
	history, err := checkout.OrderStatusHistory.Join("shop_order_statuses AS s", "s.id", "=", "shop_order_status_history.status_id").
		Select("shop_order_status_history.*", "s.role").WhereEq("order_id", id).OrderByDesc("shop_order_status_history.revision").
		Paginate[checkout.StatusHistoryEntry](r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Orders/StatusHistory", inertia.Props{"orderID": id, "history": history, "pickup": pickup})
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		checkout.StatusChange
		Quick      bool   `json:"quick"`
		StatusID   int64  `json:"status_id"`
		Commercial *int64 `json:"commercial_revision"`
		Revision   *int64 `json:"status_revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Revision == nil {
		return web.Invalid("status_revision", lang.Get(r, "Reload the order before changing the state."))
	}
	user := models.CurrentUser(r)
	actor := checkout.EventActor{ID: user.ID, Name: user.Name}
	if err := checkout.SetOrderStatus(r, id, input.StatusID, input.Revision, input.Commercial, actor, input.StatusChange); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Status of the order updated."))
	if input.Quick {
		return web.Back()
	}
	return web.RedirectRoute("orders.show", "order", id)
}
