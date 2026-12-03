package customers

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/shop/verification"
	"app/models"
	"app/support/customerfields"
)

type Registration struct {
	ProfileFields
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *Registration) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email,
			rule.Required.Message("Inserisci l’indirizzo email."),
			rule.Email.Message("Inserisci un indirizzo email valido."),
			rule.Max(254).Message("Usa al massimo 254 caratteri."),
			rule.Message(model.Unique[models.Customer](), "Esiste già un account con questo indirizzo email."),
		),
		rule.Field(&f.CustomerType, rule.In(models.PrivateCustomer, models.BusinessCustomer).Message("Seleziona Privato o Azienda.")),
		rule.Field(&f.Password,
			rule.Required.Message("Inserisci la password."),
			rule.Min(12).Message("Usa almeno 12 caratteri."),
			rule.Message(hash.Password, "La password non può superare :max byte."),
			rule.Confirmed.Message("Le password non coincidono."),
		),
	)
}

func Create(r *web.Request) *web.Response {
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Shop/Auth/Register", inertia.Props{
		"fields": customerfields.Fields(customerfields.Account), "choices": policy.Choices(customerfields.Account),
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Registration]()
	if err != nil {
		return web.Fail(err)
	}
	kind := form.CustomerType
	if kind == "" {
		kind = models.PrivateCustomer
	}
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	values, invalid := policy.Values(customerfields.Account, kind, form.profileValues(form.Email))
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	password, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	customer := models.Customer{CustomerType: kind, Email: form.Email, Password: password}
	customer.FirstName, _ = values["first_name"].(string)
	customer.LastName, _ = values["last_name"].(string)
	if phone, _ := values["account_phone"].(string); phone != "" {
		customer.Phone = &phone
	}
	if err := model.Create(r, &customer); err != nil {
		if db.IsUniqueViolation(err) {
			return web.Invalid("email", "Esiste già un account con questo indirizzo email.")
		}
		return web.Fail(err)
	}
	if err := auth.Login(r, &customer, false); err != nil {
		return web.Fail(err)
	}

	response := web.RedirectRoute("verification.notice")
	if err := verification.SendLink(r, &customer); err != nil {
		r.Report(err)
		return response.With("status", "Account creato. Puoi richiedere un nuovo link di verifica da questa pagina.")
	}
	return response.With("status", "Ti abbiamo inviato un link per confermare il tuo indirizzo email.")
}
