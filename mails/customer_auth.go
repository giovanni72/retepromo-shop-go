package mails

import "go.laravel.com/mail"

type CustomerVerification struct {
	URL     string
	English bool
}

func (m CustomerVerification) Build() mail.Message {
	subject := "Conferma il tuo indirizzo email"
	if m.English {
		subject = "Verify your email address"
	}
	return mail.Message{
		Subject: subject,
		View:    "mails.customer-verification",
		Data:    m,
	}
}

type CustomerPasswordReset struct {
	URL     string
	English bool
}

func (m CustomerPasswordReset) Build() mail.Message {
	subject := "Reimposta la password del tuo account"
	if m.English {
		subject = "Reset your account password"
	}
	return mail.Message{
		Subject: subject,
		View:    "mails.customer-password-reset",
		Data:    m,
	}
}
