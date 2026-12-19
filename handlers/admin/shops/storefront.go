package shops

import (
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"go.laravel.com/web"
)

type Storefront struct{}

func (Storefront) Update(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Domain    string  `json:"domain"`
		Reference string  `json:"reference"`
		Password  string  `json:"password"`
		Previous  *string `json:"previous"`
		Next      *string `json:"next"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Next == nil || input.Previous == nil || len(input.Domain) > 253 || len(input.Reference) != 32 || len(input.Password) > 1024 {
		return web.Abort(422)
	}
	user := models.CurrentUser(r)
	if err = adminaccess.ConfirmOwner(r, user, input.Password); err != nil {
		return web.Fail(err)
	}
	if *input.Next == "online" {
		*input.Next = ""
	}
	if *input.Previous == "online" {
		*input.Previous = ""
	}
	if err = services.From(r).Network.SetStorefront(r, input.Domain, input.Reference, *input.Previous, *input.Next, user.ID); err != nil {
		return web.Invalid("domain", "Stato non aggiornato. Ricarica l’elenco.")
	}
	return web.JSON(map[string]string{"storefront": *input.Next}).WithHeader("Cache-Control", "no-store")
}
