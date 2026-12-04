package mails

import (
	"fmt"

	"go.laravel.com/mail"
)

type CustomerActivation struct {
	URL    string
	Locale string
}

func (m CustomerActivation) Build() mail.Message {
	title := localized(m.Locale, "Attiva il tuo account", "Activate your account")
	intro := localized(m.Locale, "Conferma il tuo indirizzo email per attivare l’account.", "Confirm your email address to activate your account.")
	expires := localized(m.Locale, "Il link è valido per 24 ore.", "The link is valid for 24 hours.")
	ignore := localized(m.Locale, "Se non hai richiesto la registrazione, puoi ignorare questa email.", "If you did not sign up, you can ignore this email.")
	return mail.Message{
		Subject: title, View: "mails.customer-activation",
		Text: fmt.Sprintf("%s\n\n%s\n\n%s\n%s\n", intro, m.URL, expires, ignore),
		Data: map[string]string{"Title": title, "Intro": intro, "URL": m.URL, "Expires": expires, "Ignore": ignore},
	}
}
