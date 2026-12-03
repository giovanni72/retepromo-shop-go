package customerfields

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	fields "app/support/customerfields"
)

func Edit(r *web.Request) *web.Response {
	policy, err := fields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/CustomerFields", inertia.Props{
		"revision": policy.Revision,
		"choices":  policy.Choices(fields.All),
		"sections": []map[string]any{
			{"title": "Cliente", "fields": fields.Fields(fields.Account)},
			{"title": "Spedizione", "fields": fields.Fields(fields.Shipping)},
			{"title": "Fatturazione", "fields": fields.Fields(fields.Billing)},
		},
	})
}

func Update(r *web.Request) *web.Response {
	var input struct {
		Revision *int64         `json:"revision"`
		Choices  fields.Choices `json:"choices"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	overrides, valid := fields.Overrides(input.Choices)
	if !valid || input.Revision == nil || *input.Revision < 0 {
		return web.Invalid("choices", "Controlla le impostazioni e riprova.")
	}
	updated, err := fields.Save(r, *input.Revision, overrides)
	if err != nil {
		return web.Fail(err)
	}
	if !updated {
		return web.Invalid("revision", "Le impostazioni sono cambiate. Ricarica la pagina prima di riprovare.")
	}
	inertia.Flash(r, "toast", "Impostazioni dei campi cliente salvate.")
	return web.RedirectRoute("settings.customer-fields")
}
