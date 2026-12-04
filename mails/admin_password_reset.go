package mails

import "go.laravel.com/mail"

type AdminPasswordReset struct {
	URL     string
	English bool
}

func (m AdminPasswordReset) Build() mail.Message {
	subject := "Reimposta la password di amministrazione"
	if m.English {
		subject = "Reset your administrator password"
	}
	return mail.Message{
		Subject: subject,
		View:    "mails.admin-password-reset",
		Data:    m,
	}
}
