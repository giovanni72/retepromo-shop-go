package popupviews

import (
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
	"app/support/storecontent"
)

func Store(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	if customer == nil {
		return web.Abort(403)
	}
	input, err := r.Bind[struct {
		ID       int64  `json:"id"`
		Revision int64  `json:"revision"`
		Path     string `json:"path"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	messages, err := storecontent.PublicPopups(r, input.Path, "it", customer.ID)
	if err != nil {
		return web.Fail(err)
	}
	for _, p := range messages {
		if p.ID == input.ID && p.Revision == input.Revision && p.Kind != "fixed" {
			_, err = db.Exec(r, `INSERT INTO store_popup_views (popup_id,revision,customer_id) SELECT id,revision,? FROM store_popups WHERE id=? AND revision=? ON CONFLICT DO NOTHING`, customer.ID, p.ID, input.Revision)
			if err != nil {
				return web.Fail(err)
			}
			break
		}
	}
	return web.NoContent()
}
