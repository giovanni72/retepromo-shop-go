package shops

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/shops"
	"app/models"
	"app/services"
)

type Landing struct{}
type landingInput struct {
	Action   string               `json:"action"`
	Revision *int64               `json:"revision"`
	Content  shops.LandingContent `json:"content"`
}

func (Landing) Edit(r *web.Request) *web.Response {
	state, err := services.From(r).Network.Landing(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Landing", inertia.Props{"landing": state, "original": shops.LandingDefaults()})
}

func (Landing) Update(r *web.Request) *web.Response {
	in, err := r.Bind[landingInput]()
	if err != nil {
		return web.Fail(err)
	}
	n := services.From(r).Network
	if in.Action == "preview" {
		html, err := n.PreviewLanding(in.Content)
		if err != nil {
			return web.JSON(map[string]string{"message": err.Error()}).WithStatus(422)
		}
		return web.JSON(map[string]string{"html": html})
	}
	if in.Revision == nil || (in.Action != "draft" && in.Action != "publish") {
		return web.Abort(422)
	}
	if err = n.SaveLanding(r, in.Content, *in.Revision, models.CurrentUser(r).ID, in.Action == "publish"); err != nil {
		if errors.Is(err, shops.ErrLandingConflict) {
			return web.JSON(map[string]string{"message": err.Error()}).WithStatus(409)
		}
		var invalid shops.LandingInputError
		if errors.As(err, &invalid) {
			return web.JSON(map[string]string{"message": invalid.Error()}).WithStatus(422)
		}
		return web.Fail(err)
	}
	return web.JSON(map[string]int64{"revision": *in.Revision + 1})
}
