package shops

import (
	"errors"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
)

type Plans struct{}
type PlanHistory struct{}

func (Plans) Index(r *web.Request) *web.Response {
	n := services.From(r).Network
	plans, err := n.Plans(r)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := n.PlanSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	available := map[string]bool{}
	for _, d := range shopmodules.ShopModules() {
		available[d.ID] = canAssignModule(r, d.ID)
	}
	return inertia.Render("Admin/Plans", inertia.Props{"plans": plans, "settings": settings, "templates": shops.InitialPlanDrafts(), "labels": shopmodules.ShopLabels(), "available": available, "floor": shops.BundleMinimumCents})
}

func (PlanHistory) Index(r *web.Request) *web.Response {
	q, err := r.Query[struct {
		ID int64 `json:"id"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if q.ID < 1 {
		return web.Abort(422)
	}
	revisions, err := services.From(r).Network.PlanHistory(r, q.ID)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(revisions).WithHeader("Cache-Control", "no-store")
}

type planInput struct {
	Action   string             `json:"action"`
	Password string             `json:"password"`
	Code     string             `json:"code"`
	ID       int64              `json:"id"`
	Version  *int64             `json:"version"`
	Draft    shops.PlanDraft    `json:"draft"`
	Settings shops.PlanSettings `json:"settings"`
}

func (Plans) Store(r *web.Request) *web.Response {
	in, err := r.Bind[planInput]()
	if err != nil {
		return web.Fail(err)
	}
	actor := models.CurrentUser(r)
	n := services.From(r).Network
	if in.Version == nil || *in.Version < 0 || len(in.Password) > 1024 {
		return web.Abort(422)
	}
	if in.Action != "draft" {
		if err = adminaccess.ConfirmOwner(r, actor, in.Password); err != nil {
			return web.Fail(err)
		}
	}
	switch in.Action {
	case "draft":
		in.ID, err = n.SavePlanDraft(r, in.Code, *in.Version, in.Draft, actor.ID)
	case "publish":
		err = n.PublishPlan(r, in.ID, *in.Version, actor.ID)
	case "archive":
		err = n.ArchivePlan(r, in.ID, *in.Version, actor.ID)
	case "settings":
		in.Settings.Version = *in.Version
		err = n.SavePlanSettings(r, in.Settings, actor.ID)
	default:
		return web.Abort(422)
	}
	if errors.Is(err, shops.ErrPlanConflict) || errors.Is(err, shops.ErrPlanMinimum) || errors.Is(err, shops.ErrPlan) {
		return web.Invalid("plan", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"id": in.ID, "publicPending": n.PublicPlansPending()}).WithHeader("Cache-Control", "no-store")
}
