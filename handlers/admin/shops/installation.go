package shops

import (
	"app/internal/vps"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"go.laravel.com/web"
)

type Installations struct{}

func (Installations) Store(r *web.Request) *web.Response {
	in, err := r.Bind[struct {
		Password string      `json:"password"`
		Request  vps.Request `json:"request"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), in.Password); err != nil {
		return web.Fail(err)
	}
	n := services.From(r).Network
	if in.Request.Action == "retire" && !n.Detached(r, in.Request.Confirm) {
		return web.JSON(vps.Result{Error: "attached"}).WithHeader("Cache-Control", "no-store")
	}
	result := vps.Call(r, in.Request)
	if result.Error == "" && (in.Request.Action == "install" || in.Request.Action == "retire") {
		n.Record(result.Info, models.CurrentUser(r).ID, "VPS", in.Request.Action)
	}
	return web.JSON(result).WithHeader("Cache-Control", "no-store")
}

func (Installations) Index(r *web.Request) *web.Response {
	return web.JSON(vps.Call(r, vps.Request{Action: "status"})).WithHeader("Cache-Control", "no-store")
}
