package shops

import (
	"app/internal/vps"
	"app/models"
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
	return web.JSON(vps.Call(r, in.Request)).WithHeader("Cache-Control", "no-store")
}

func (Installations) Index(r *web.Request) *web.Response {
	return web.JSON(vps.Call(r, vps.Request{Action: "status"})).WithHeader("Cache-Control", "no-store")
}
