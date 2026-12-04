package customeremails

import (
	"errors"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/handlers/shop/verification"
	"app/models"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func Create(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	return authforms.Page(r, "Shop/Customer/Email", inertia.Props{
		"email": customer.Email, "oldEmail": authforms.OldText(r, "email"), "revision": customer.Revision,
	})
}

func Store(r *web.Request) *web.Response {
	var form struct {
		Email           string `json:"email" transform:"lowercase"`
		CurrentPassword string `json:"current_password"`
		Revision        *int64 `json:"revision"`
	}
	if err := r.ValidateInto(&form,
		rule.Field(&form.Email,
			rule.Required.Message(shoplocale.Text(r, "Inserisci il nuovo indirizzo email.", "Enter your new email address.")),
			rule.Email.Message(shoplocale.Text(r, "Inserisci un indirizzo email valido.", "Enter a valid email address.")),
			rule.Max(254),
		),
		rule.Field(&form.CurrentPassword,
			rule.Required.Message(shoplocale.Text(r, "Inserisci la password attuale.", "Enter your current password.")),
			rule.Max(1024),
			auth.CurrentPassword.Message(shoplocale.Text(r, "La password attuale non è corretta.", "Your current password is incorrect.")),
		),
		rule.Field(&form.Revision, rule.Required, rule.Min(0)),
	); err != nil {
		return web.Fail(err)
	}

	customer := *models.CurrentCustomer(r)
	stale := shoplocale.Text(r, "I dati dell’account sono cambiati. Ricarica la pagina e riprova.", "Your account details have changed. Reload the page and try again.")
	if *form.Revision != customer.Revision {
		return web.Invalid("revision", stale)
	}
	if customer.Email == form.Email {
		if !customer.CanUseAccount() {
			return shoplocale.Redirect(r, "verification.notice")
		}
		return shoplocale.Redirect(r, "dashboard")
	}
	err := customerrecords.ChangeEmail(r, &customer, form.Email)
	switch {
	case errors.Is(err, models.ErrCustomerAccessChanged):
		return web.Invalid("revision", stale)
	case db.IsUniqueViolation(err):
		return web.Invalid("email", shoplocale.Text(r, "Esiste già un account con questo indirizzo email.", "An account already uses this email address."))
	case err != nil:
		return web.Fail(err)
	}
	r.Session().DestroyOtherSessions(strconv.FormatInt(customer.ID, 10))
	if err := verification.SendLink(r, &customer); err != nil {
		r.Report(err)
		return customerrecords.Logout(r).With("status", shoplocale.Text(r,
			"Indirizzo aggiornato. Accedi con il nuovo indirizzo per richiedere un link di verifica.",
			"Email address updated. Sign in with the new address to request a verification link."))
	}
	return customerrecords.Logout(r).With("status", shoplocale.Text(r,
		"Indirizzo aggiornato. Accedi con il nuovo indirizzo e confermalo tramite il link inviato.",
		"Email address updated. Sign in with the new address and use the link we sent to verify it."))
}
