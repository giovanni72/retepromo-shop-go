package mails

import "go.laravel.com/mail"

type CustomerVerification struct {
	URL string
}

func (m CustomerVerification) Build() mail.Message {
	return mail.Message{
		Subject: "Conferma il tuo indirizzo email",
		View:    "mails.customer-verification",
		Data:    m,
	}
}

type CustomerPasswordReset struct {
	URL string
}

func (m CustomerPasswordReset) Build() mail.Message {
	return mail.Message{
		Subject: "Reimposta la password del tuo account",
		View:    "mails.customer-password-reset",
		Data:    m,
	}
}
