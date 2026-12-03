package authforms

import (
	"go.laravel.com/hash"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email,
			rule.Required.Message("Inserisci l’indirizzo email."),
			rule.Email.Message("Inserisci un indirizzo email valido."),
		),
		rule.Field(&f.Password, rule.Required.Message("Inserisci la password.")),
	)
}

type RequestLink struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *RequestLink) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email,
		rule.Required.Message("Inserisci l’indirizzo email."),
		rule.Email.Message("Inserisci un indirizzo email valido."),
	))
}

type NewPassword struct {
	Email    string `json:"email" transform:"lowercase"`
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *NewPassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email,
			rule.Required.Message("Il link di recupero non è valido."),
			rule.Email.Message("Il link di recupero non è valido."),
		),
		rule.Field(&f.Token, rule.Required.Message("Il link di recupero non è valido.")),
		rule.Field(&f.Password,
			rule.Required.Message("Inserisci la nuova password."),
			rule.Min(12).Message("Usa almeno 12 caratteri."),
			rule.Message(hash.Password, "La password non può superare :max byte."),
			rule.Confirmed.Message("Le password non coincidono."),
		),
	)
}
