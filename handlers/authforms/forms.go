package authforms

import (
	"errors"
	"strings"

	"go.laravel.com/hash"
	"go.laravel.com/rate"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *Login) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f,
		rule.Field(&f.Email,
			rule.Required.Message(text(r, "Inserisci l’indirizzo email.", "Enter your email address.")),
			rule.Email.Message(text(r, "Inserisci un indirizzo email valido.", "Enter a valid email address.")),
		),
		rule.Field(&f.Password, rule.Required.Message(text(r, "Inserisci la password.", "Enter your password."))),
	), nil
}

func (f Login) attemptKey(r *web.Request) string {
	return "login:" + strings.ToLower(str.ASCII(strings.TrimSpace(f.Email))) + "|" + r.IPNetwork()
}

func (f Login) CountAttempt(r *web.Request) error {
	_, err := rate.Attempt(r, f.attemptKey(r), rate.PerMinute(5))
	if blocked, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return blocked.On("email", text(r, "Troppi tentativi di accesso. Riprova tra :seconds secondi.", "Too many login attempts. Try again in :seconds seconds."))
	}
	return err
}

func (f Login) ClearAttempts(r *web.Request) {
	if err := rate.Clear(r, f.attemptKey(r)); err != nil {
		r.Report(err)
	}
}

type RequestLink struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *RequestLink) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f, rule.Field(&f.Email,
		rule.Required.Message(text(r, "Inserisci l’indirizzo email.", "Enter your email address.")),
		rule.Email.Message(text(r, "Inserisci un indirizzo email valido.", "Enter a valid email address.")),
	)), nil
}

type NewPassword struct {
	Email    string `json:"email" transform:"lowercase"`
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *NewPassword) Rules(r *web.Request) (validation.Rules, error) {
	invalid := text(r, "Il link di recupero non è valido.", "The reset link is invalid.")
	return validation.For(f,
		rule.Field(&f.Email, rule.Required.Message(invalid), rule.Email.Message(invalid)),
		rule.Field(&f.Token, rule.Required.Message(invalid)),
		newPasswordField(r, &f.Password),
	), nil
}

type AssistedPassword struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *AssistedPassword) Rules(r *web.Request) (validation.Rules, error) {
	invalid := adminaccess.Text(r, "Il codice di recupero non è valido o è scaduto.", "The recovery code is invalid or has expired.")
	return validation.For(f,
		rule.Field(&f.Token, rule.Required.Message(invalid), rule.Regex("(?i)^[0-9a-f]{64}$").Message(invalid)),
		newPasswordField(r, &f.Password),
	), nil
}

func newPasswordField(r *web.Request, password *string) validation.FieldRules {
	return passwordField(password, func(it, en string) string { return text(r, it, en) })
}

func text(r *web.Request, italian, english string) string {
	if adminaccess.Locale(r) == "en" {
		return english
	}
	return shoplocale.Text(r, italian, english)
}

type CustomerRecoveryPassword struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *CustomerRecoveryPassword) Rules(r *web.Request) (validation.Rules, error) {
	text := func(it, en string) string { return shoplocale.Text(r, it, en) }
	invalid := text("Il codice di recupero non è valido o è scaduto.", "The recovery code is invalid or has expired.")
	return validation.For(f,
		rule.Field(&f.Token, rule.Required.Message(invalid), rule.Size(customerrecords.RecoveryCodeLength).Message(invalid)),
		passwordField(&f.Password, text),
	), nil
}

func passwordField(password *string, text func(string, string) string) validation.FieldRules {
	return rule.Field(password,
		rule.Required.Message(text("Inserisci la nuova password.", "Enter the new password.")),
		rule.Min(12).Message(text("Usa almeno 12 caratteri.", "Use at least 12 characters.")),
		rule.Message(hash.Password, text("La password non può superare :max byte.", "The password cannot exceed :max bytes.")),
		rule.Confirmed.Message(text("Le password non coincidono.", "The passwords do not match.")),
	)
}
