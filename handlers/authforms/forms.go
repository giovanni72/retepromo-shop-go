package authforms

import (
	"go.laravel.com/hash"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/support/customerrecords"
)

type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *Login) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f,
		rule.Field(&f.Email,
			rule.Required.Message(lang.Get(r, "Enter your email address.")),
			rule.Email.Message(lang.Get(r, "Enter a valid email address.")),
		),
		rule.Field(&f.Password, rule.Required.Message(lang.Get(r, "Enter your password."))),
	), nil
}

type RequestLink struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *RequestLink) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f, rule.Field(&f.Email,
		rule.Required.Message(lang.Get(r, "Enter your email address.")),
		rule.Email.Message(lang.Get(r, "Enter a valid email address.")),
	)), nil
}

type NewPassword struct {
	Email    string `json:"email" transform:"lowercase"`
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *NewPassword) Rules(r *web.Request) (validation.Rules, error) {
	invalid := lang.Get(r, "The reset link is invalid.")
	return validation.For(f,
		rule.Field(&f.Email, rule.Required.Message(invalid), rule.Email.Message(invalid)),
		rule.Field(&f.Token, rule.Required.Message(invalid)),
		passwordField(r, &f.Password),
	), nil
}

type AssistedPassword struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *AssistedPassword) Rules(r *web.Request) (validation.Rules, error) {
	invalid := lang.Get(r, "The recovery code is invalid or has expired.")
	return validation.For(f,
		rule.Field(&f.Token, rule.Required.Message(invalid), rule.Regex("(?i)^[0-9a-f]{64}$").Message(invalid)),
		passwordField(r, &f.Password),
	), nil
}

type CustomerRecoveryPassword struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *CustomerRecoveryPassword) Rules(r *web.Request) (validation.Rules, error) {
	invalid := lang.Get(r, "The recovery code is invalid or has expired.")
	return validation.For(f,
		rule.Field(&f.Token, rule.Required.Message(invalid), rule.Size(customerrecords.RecoveryCodeLength).Message(invalid)),
		passwordField(r, &f.Password),
	), nil
}

func passwordField(r *web.Request, password *string) validation.FieldRules {
	return rule.Field(password,
		rule.Required.Message(lang.Get(r, "Enter the new password.")),
		rule.Min(12).Message(lang.Get(r, "Use at least 12 characters.")),
		rule.Message(hash.Password, lang.Get(r, "The password cannot exceed :max bytes.")),
		rule.Confirmed.Message(lang.Get(r, "The passwords do not match.")),
	)
}
