package ordernotes

import (
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
	"app/support/checkout"
)

type NoteInput struct {
	Body       string `json:"body"`
	RequestKey string `json:"request_key"`
}

func (input *NoteInput) Rules() validation.Rules {
	return validation.For(input, rule.Field(&input.RequestKey, rule.Required, rule.Regex("^[0-9a-f]{32}$")))
}

func Store(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[NoteInput]()
	if err != nil {
		return web.Fail(err)
	}
	body := strings.TrimSpace(input.Body)
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "body", body, 2000, true, true)
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}
	user := models.CurrentUser(r)
	actor := checkout.EventActor{ID: user.ID, Name: user.Name}
	if err := checkout.AddOrderNote(r, id, actor, input.RequestKey, body); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Internal note saved."))
	return web.RedirectRoute("orders.show", "order", id)
}
