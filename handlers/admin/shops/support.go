package shops

import (
	"log/slog"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

type Support struct{}

type supportInput struct {
	Domain    string `json:"domain"`
	Reference string `json:"reference"`
}

func (f *supportInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Domain, rule.Required, rule.Max(253)), rule.Field(&f.Reference, rule.Required, rule.Max(32)))
}

func (Support) Store(r *web.Request) *web.Response {
	input, err := r.Validate[supportInput]()
	if err != nil {
		return web.Fail(err)
	}
	actor := models.CurrentUser(r).ID
	target, err := services.From(r).Network.Support(r, input.Domain, input.Reference, actor)
	if err != nil {
		return web.Invalid("domain", "Assistenza non disponibile. Aggiorna la lista e verifica che il proprietario sia attivo.")
	}
	slog.InfoContext(r, "assistenza richiesta", "central_admin", actor, "shop", input.Domain)
	return web.JSON(map[string]string{"target": target}).
		WithHeader("Cache-Control", "no-store")
}
