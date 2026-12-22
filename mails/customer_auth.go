package mails

import (
	"context"

	"go.laravel.com/mail"
)

type CustomerVerification struct {
	Layout  Layout `json:"-"`
	URL     string
	English bool
}

func (m CustomerVerification) Build(ctx context.Context) mail.Message {
	subject := "Conferma il tuo indirizzo email"
	if m.English {
		subject = "Verify your email address"
	}
	locale := "it"
	if m.English {
		locale = "en"
	}
	return m.Layout.Action(locale, subject, localized(locale, "Conferma il tuo indirizzo email per completare la registrazione.", "Verify your email address to finish creating your account."), localized(locale, "Conferma email", "Verify email"), m.URL,
		localized(locale, "Il link è valido per 60 minuti.\nSe non hai richiesto la registrazione, puoi ignorare questa email.", "This link expires in 60 minutes.\nIf you didn’t create an account, you can ignore this email."))
}

type CustomerPasswordReset struct {
	Layout  Layout `json:"-"`
	URL     string
	English bool
}

func (m CustomerPasswordReset) Build(ctx context.Context) mail.Message {
	subject := "Reimposta la password del tuo account"
	if m.English {
		subject = "Reset your account password"
	}
	locale := "it"
	if m.English {
		locale = "en"
	}
	return m.Layout.Action(locale, subject, localized(locale, "Abbiamo ricevuto una richiesta per reimpostare la password del tuo account.", "We received a request to reset the password for your account."), localized(locale, "Reimposta la password", "Reset password"), m.URL,
		localized(locale, "Il link è valido per 60 minuti e può essere usato una sola volta.\nSe non hai richiesto il recupero, puoi ignorare questa email.", "This link expires in 60 minutes and can be used once.\nIf you didn’t request a reset, you can ignore this email."))
}
