package customerfields

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	fields "app/support/customerfields"
	"app/support/customerregistration"
	"app/support/operationlog"
)

func Edit(r *web.Request) *web.Response {
	policy, err := fields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	registration, err := db.Table("customer_registration_settings AS registration").
		Join("shop_checkout_settings AS checkout", "checkout.id", "=", "registration.id").
		Select("registration.mode", "registration.revision", "checkout.guest_enabled").
		First[struct {
		customerregistration.Settings
		GuestEnabled bool `json:"guest_enabled"`
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/CustomerFields", inertia.Props{
		"revision":     policy.Revision,
		"choices":      policy.Choices(fields.All),
		"registration": registration,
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
	updated, err := operationlog.TransactionValue(r, func(ctx context.Context) (bool, error) {
		return fields.Save(ctx, *input.Revision, overrides)
	})
	if err != nil {
		return web.Fail(err)
	}
	if !updated {
		return web.Invalid("revision", "Le impostazioni sono cambiate. Ricarica la pagina prima di riprovare.")
	}
	inertia.Flash(r, "toast", "Impostazioni dei campi cliente salvate.")
	return web.RedirectRoute("settings.customer-fields")
}
