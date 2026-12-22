package orderdraftconfigurations

import (
	"encoding/json"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/checkout"
)

func Store(r *web.Request) *web.Response {
	id, err := r.PathInt("draft")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[struct {
		Payload string        `json:"payload"`
		Files   []*web.Upload `json:"files"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		Revision      *int64                      `json:"revision"`
		Details       checkout.DraftDetails       `json:"details"`
		Configuration checkout.DraftConfiguration `json:"configuration"`
		Positions     []int64                     `json:"positions"`
	}
	if json.Unmarshal([]byte(form.Payload), &input) != nil || input.Revision == nil {
		return web.Invalid("configuration", lang.Get(r, "Check the draft data."))
	}
	input.Configuration.Files, err = checkout.ReadArtwork(r, input.Positions, form.Files)
	if err != nil {
		return web.Fail(err)
	}
	if err := checkout.SaveConfiguredDraft(r, id, *input.Revision, models.CurrentUser(r).ID, input.Details, input.Configuration); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Added configuration and saved draft."))
	return web.RedirectRoute("orders.drafts.edit", "draft", id, "section", "items")
}
