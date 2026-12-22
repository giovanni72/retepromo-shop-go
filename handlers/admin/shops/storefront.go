package shops

import (
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"go.laravel.com/lang"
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
		return web.Invalid("domain", lang.Get(r, "Not updated. Reload the list."))
	}
	return web.JSON(map[string]string{"storefront": *input.Next}).WithHeader("Cache-Control", "no-store")
}

type Rendering struct{}

func (Rendering) Update(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Domain    string `json:"domain"`
		Reference string `json:"reference"`
		Password  string `json:"password"`
		Previous  string `json:"previous"`
		Next      string `json:"next"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if len(input.Domain) > 253 || len(input.Reference) != 32 || len(input.Password) > 1024 || input.Next == "" || input.Previous == "" {
		return web.Abort(422)
	}
	user := models.CurrentUser(r)
	if err = adminaccess.ConfirmOwner(r, user, input.Password); err != nil {
		return web.Fail(err)
	}
	if input.Next == "inherit" {
		input.Next = ""
	}
	if input.Previous == "inherit" {
		input.Previous = ""
	}
	n := services.From(r).Network
	if err = n.SetSSR(r, input.Domain, input.Reference, input.Previous, input.Next, user.ID); err != nil {
		return web.Invalid("domain", lang.Get(r, "Unconfirmed SSR application. Reload and verify the status of the store."))
	}
	for _, s := range n.Panel() {
		if s.Reference == input.Reference {
			return web.JSON(map[string]any{"ssrMode": s.SSRMode, "rendering": s.Rendering}).WithHeader("Cache-Control", "no-store")
		}
	}
	return web.Abort(404)
}
