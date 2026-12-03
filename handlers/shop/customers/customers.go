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
)

type Registration struct {
	FirstName string  `json:"first_name"`
	LastName  string  `json:"last_name"`
	Email     string  `json:"email" transform:"lowercase"`
	Phone     *string `json:"phone"`
	Password  string  `json:"password"`
}

func (f *Registration) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FirstName, rule.Required.Message("Inserisci il nome."), rule.Max(100).Message("Usa al massimo 100 caratteri.")),
		rule.Field(&f.LastName, rule.Required.Message("Inserisci il cognome."), rule.Max(100).Message("Usa al massimo 100 caratteri.")),
		rule.Field(&f.Email,
			rule.Required.Message("Inserisci l’indirizzo email."),
			rule.Email.Message("Inserisci un indirizzo email valido."),
			rule.Max(254).Message("Usa al massimo 254 caratteri."),
			rule.Message(model.Unique[models.Customer](), "Esiste già un account con questo indirizzo email."),
		),
		rule.Field(&f.Phone, rule.Max(32).Message("Usa al massimo 32 caratteri.")),
		rule.Field(&f.Password,
			rule.Required.Message("Inserisci la password."),
			rule.Min(12).Message("Usa almeno 12 caratteri."),
			rule.Message(hash.Password, "La password non può superare :max byte."),
			rule.Confirmed.Message("Le password non coincidono."),
		),
	)
}

func Create(*web.Request) *web.Response {
	return inertia.Render("Shop/Auth/Register")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Registration]()
	if err != nil {
		return web.Fail(err)
	}
	password, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	customer := models.Customer{
		FirstName: form.FirstName,
		LastName:  form.LastName,
		Email:     form.Email,
		Phone:     form.Phone,
		Password:  password,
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

func Show(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	return inertia.Render("Shop/Account", inertia.Props{
		"profile": map[string]any{
			"firstName": customer.FirstName,
			"lastName":  customer.LastName,
			"email":     customer.Email,
			"phone":     customer.Phone,
		},
	})
}
