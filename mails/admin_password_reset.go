package mails

import (
	"context"

	"go.laravel.com/mail"
)

type AdminPasswordReset struct {
	Layout  Layout `json:"-"`
	URL     string
	English bool
}

func (m AdminPasswordReset) Build(ctx context.Context) mail.Message {
	subject := "Reimposta la password di amministrazione"
	if m.English {
		subject = "Reset your administrator password"
	}
	locale := "it"
	if m.English {
		locale = "en"
	}
	return m.Layout.Action(locale, subject, localized(locale, "Abbiamo ricevuto una richiesta per reimpostare la password del tuo account amministratore.", "We received a request to reset the password for your administrator account."), localized(locale, "Reimposta la password", "Reset password"), m.URL,
		localized(locale, "Il link è valido per 60 minuti e può essere usato una sola volta.\nSe non hai richiesto il recupero, puoi ignorare questa email.", "The link is valid for 60 minutes and can be used once.\nYou can ignore this email if you did not request a reset."))
}
